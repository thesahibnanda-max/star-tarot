package ratelimit

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/samber/lo"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"golang.org/x/time/rate"
)

const unknownGroupRetry = time.Minute

type Rule struct {
	Requests int           `json:"requests" yaml:"requests" validate:"gte=1"`
	Per      time.Duration `json:"per" yaml:"per" validate:"gte=1000000000"`
	Burst    int           `json:"burst" yaml:"burst" validate:"gte=1"`
}

type Config struct {
	CacheSize int             `json:"cache_size" yaml:"cache_size" validate:"gte=1,lte=10000000"`
	TTL       time.Duration   `json:"ttl" yaml:"ttl" validate:"gte=1000000000"`
	Rules     map[string]Rule `json:"rules" yaml:"rules" validate:"required,min=1,dive"`
}

type Check struct {
	Group string `json:"group" yaml:"group"`
	Key   string `json:"key" yaml:"key"`
}

type Limiter struct {
	rules map[string]Rule
	cache *expirable.LRU[string, *rate.Limiter]
	mu    sync.Mutex
	now   func() time.Time
}

func New(config Config) (*Limiter, error) {
	if err := validation.Struct(config); err != nil {
		return nil, fmt.Errorf("ratelimit: %w", err)
	}

	return &Limiter{
		rules: config.Rules,
		cache: expirable.NewLRU[string, *rate.Limiter](config.CacheSize, nil, config.TTL),
		now:   time.Now,
	}, nil
}

func (l *Limiter) Require(groups ...string) error {
	missing := lo.Filter(groups, func(group string, _ int) bool {
		_, ok := l.rules[group]
		return !ok
	})
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return fmt.Errorf("ratelimit: missing rules: %s", strings.Join(missing, ", "))
}

func (l *Limiter) Allow(group, key string) (bool, time.Duration) {
	ok, retryAfter, _ := l.AllowAll(Check{Group: group, Key: key})
	return ok, retryAfter
}

func (l *Limiter) AllowAll(checks ...Check) (bool, time.Duration, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	reservations := make([]*rate.Reservation, 0, len(checks))
	var retryAfter time.Duration
	var denied []string

	for _, check := range checks {
		limiter, ok := l.limiterFor(check)
		if !ok {
			retryAfter = max(retryAfter, unknownGroupRetry)
			denied = append(denied, check.Group)
			continue
		}

		reservation := limiter.ReserveN(now, 1)
		reservations = append(reservations, reservation)
		if delay := reservation.DelayFrom(now); delay > 0 {
			retryAfter = max(retryAfter, delay)
			denied = append(denied, check.Group)
		}
	}

	if len(denied) == 0 {
		return true, 0, nil
	}

	for _, reservation := range reservations {
		reservation.CancelAt(now)
	}
	return false, roundUpToSecond(retryAfter), denied
}

func (l *Limiter) Len() int {
	return l.cache.Len()
}

func (l *Limiter) limiterFor(check Check) (*rate.Limiter, bool) {
	rule, ok := l.rules[check.Group]
	if !ok {
		return nil, false
	}

	cacheKey := check.Group + "\x00" + check.Key
	if limiter, found := l.cache.Get(cacheKey); found {
		return limiter, true
	}

	limiter := rate.NewLimiter(rate.Limit(float64(rule.Requests)/rule.Per.Seconds()), rule.Burst)
	l.cache.Add(cacheKey, limiter)
	return limiter, true
}

func roundUpToSecond(d time.Duration) time.Duration {
	rounded := d.Truncate(time.Second)
	if rounded < d {
		rounded += time.Second
	}
	return max(rounded, time.Second)
}
