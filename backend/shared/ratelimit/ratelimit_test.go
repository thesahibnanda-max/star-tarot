package ratelimit

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func testConfig() Config {
	return Config{
		CacheSize: 100,
		TTL:       time.Hour,
		Rules: map[string]Rule{
			"sends":  {Requests: 3, Per: time.Hour, Burst: 3},
			"email":  {Requests: 2, Per: 24 * time.Hour, Burst: 2},
			"static": {Requests: 600, Per: time.Minute, Burst: 200},
		},
	}
}

func newTestLimiter(t *testing.T, config Config) (*Limiter, *fakeClock) {
	t.Helper()
	limiter, err := New(config)
	require.NoError(t, err)
	clock := &fakeClock{now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	limiter.now = clock.Now
	return limiter, clock
}

func TestNew_ValidatesConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{"zero cache size", func(c *Config) { c.CacheSize = 0 }},
		{"sub-second ttl", func(c *Config) { c.TTL = time.Millisecond }},
		{"no rules", func(c *Config) { c.Rules = nil }},
		{"zero requests", func(c *Config) { c.Rules["sends"] = Rule{Requests: 0, Per: time.Hour, Burst: 1} }},
		{"zero burst", func(c *Config) { c.Rules["sends"] = Rule{Requests: 1, Per: time.Hour, Burst: 0} }},
		{"sub-second period", func(c *Config) { c.Rules["sends"] = Rule{Requests: 1, Per: time.Millisecond, Burst: 1} }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			config := testConfig()
			tc.mutate(&config)
			limiter, err := New(config)
			assert.ErrorContains(t, err, "ratelimit:")
			assert.Nil(t, limiter)
		})
	}
}

func TestRequire(t *testing.T) {
	t.Parallel()

	limiter, _ := newTestLimiter(t, testConfig())
	assert.NoError(t, limiter.Require("sends", "email"))
	assert.EqualError(t, limiter.Require("sends", "zeta", "alpha"), "ratelimit: missing rules: alpha, zeta")
}

func TestAllow_BurstThenRefill(t *testing.T) {
	t.Parallel()

	limiter, clock := newTestLimiter(t, testConfig())

	for i := 0; i < 3; i++ {
		ok, retry := limiter.Allow("sends", "1.2.3.4")
		require.True(t, ok, "request %d", i)
		assert.Zero(t, retry)
	}

	ok, retry := limiter.Allow("sends", "1.2.3.4")
	assert.False(t, ok)
	assert.Equal(t, 20*time.Minute, retry)

	clock.Advance(19 * time.Minute)
	ok, retry = limiter.Allow("sends", "1.2.3.4")
	assert.False(t, ok)
	assert.Equal(t, time.Minute, retry)

	clock.Advance(time.Minute)
	ok, _ = limiter.Allow("sends", "1.2.3.4")
	assert.True(t, ok)
}

func TestAllow_DeniedRequestsDoNotSpendTokens(t *testing.T) {
	t.Parallel()

	limiter, clock := newTestLimiter(t, testConfig())
	for i := 0; i < 3; i++ {
		ok, _ := limiter.Allow("sends", "ip")
		require.True(t, ok)
	}
	for i := 0; i < 50; i++ {
		ok, _ := limiter.Allow("sends", "ip")
		require.False(t, ok)
	}

	clock.Advance(20 * time.Minute)
	ok, _ := limiter.Allow("sends", "ip")
	assert.True(t, ok, "hammering while blocked must not push the refill further away")
}

func TestAllow_KeysAndGroupsAreIndependent(t *testing.T) {
	t.Parallel()

	limiter, _ := newTestLimiter(t, testConfig())
	for i := 0; i < 3; i++ {
		ok, _ := limiter.Allow("sends", "a")
		require.True(t, ok)
	}
	ok, _ := limiter.Allow("sends", "a")
	require.False(t, ok)

	ok, _ = limiter.Allow("sends", "b")
	assert.True(t, ok)
	ok, _ = limiter.Allow("email", "a")
	assert.True(t, ok)
}

func TestAllow_UnknownGroupFailsClosed(t *testing.T) {
	t.Parallel()

	limiter, _ := newTestLimiter(t, testConfig())
	ok, retry := limiter.Allow("missing", "ip")
	assert.False(t, ok)
	assert.Equal(t, time.Minute, retry)
}

func TestAllowAll_IsAllOrNothing(t *testing.T) {
	t.Parallel()

	limiter, _ := newTestLimiter(t, testConfig())

	for i := 0; i < 2; i++ {
		ok, _, denied := limiter.AllowAll(Check{Group: "sends", Key: "ip"}, Check{Group: "email", Key: "a@b.co"})
		require.True(t, ok)
		require.Empty(t, denied)
	}

	ok, retry, denied := limiter.AllowAll(Check{Group: "sends", Key: "ip"}, Check{Group: "email", Key: "a@b.co"})
	assert.False(t, ok)
	assert.Equal(t, 12*time.Hour, retry, "the longest wait wins")
	assert.Equal(t, []string{"email"}, denied)

	ok, _ = limiter.Allow("sends", "ip")
	assert.True(t, ok, "the ip token must have been refunded when the email check failed")
	ok, _ = limiter.Allow("sends", "ip")
	assert.False(t, ok)
}

func TestAllowAll_UnknownGroupRefundsOthers(t *testing.T) {
	t.Parallel()

	limiter, _ := newTestLimiter(t, testConfig())
	ok, _, denied := limiter.AllowAll(Check{Group: "sends", Key: "ip"}, Check{Group: "missing", Key: "x"})
	require.False(t, ok)
	assert.Equal(t, []string{"missing"}, denied)

	for i := 0; i < 3; i++ {
		ok, _ := limiter.Allow("sends", "ip")
		assert.True(t, ok, "request %d", i)
	}
}

func TestAllow_CacheStaysBounded(t *testing.T) {
	t.Parallel()

	config := testConfig()
	config.CacheSize = 10
	limiter, _ := newTestLimiter(t, config)

	for i := 0; i < 1000; i++ {
		limiter.Allow("static", "10.0.0."+strconv.Itoa(i))
	}
	assert.Equal(t, 10, limiter.Len())
}

func TestAllow_Concurrent(t *testing.T) {
	t.Parallel()

	limiter, _ := newTestLimiter(t, testConfig())

	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := limiter.Allow("sends", "same-ip"); ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, 3, allowed)
}

func TestRoundUpToSecond(t *testing.T) {
	t.Parallel()

	assert.Equal(t, time.Second, roundUpToSecond(time.Millisecond))
	assert.Equal(t, time.Second, roundUpToSecond(time.Second))
	assert.Equal(t, 2*time.Second, roundUpToSecond(1001*time.Millisecond))
}
