package enquiry

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type Weighted struct {
	Repository Repository `json:"-" yaml:"-"`
	Weight     int        `json:"weight" yaml:"weight"`
}

type route struct {
	repository Repository
	weight     int
	current    int
}

type Router struct {
	mu      sync.Mutex
	routes  []route
	total   int
	timeout time.Duration
}

func NewRouter(timeout time.Duration, weighted ...Weighted) (*Router, error) {
	if timeout <= 0 {
		return nil, errors.New("enquiry: router timeout must be positive")
	}
	if len(weighted) == 0 {
		return nil, errors.New("enquiry: router needs at least one store")
	}
	router := &Router{timeout: timeout}
	names := map[string]bool{}
	for _, entry := range weighted {
		if entry.Repository == nil {
			return nil, errors.New("enquiry: router store is nil")
		}
		if entry.Weight < 0 {
			return nil, fmt.Errorf("enquiry: %s weight must not be negative", entry.Repository.Name())
		}
		if names[entry.Repository.Name()] {
			return nil, fmt.Errorf("enquiry: store %s listed twice", entry.Repository.Name())
		}
		names[entry.Repository.Name()] = true
		router.routes = append(router.routes, route{repository: entry.Repository, weight: entry.Weight})
		router.total += entry.Weight
	}
	if router.total <= 0 {
		return nil, errors.New("enquiry: at least one store needs a weight above zero")
	}
	return router, nil
}

func (r *Router) order() []Repository {
	r.mu.Lock()
	defer r.mu.Unlock()

	best := -1
	for i := range r.routes {
		if r.routes[i].weight == 0 {
			continue
		}
		r.routes[i].current += r.routes[i].weight
		if best < 0 || r.routes[i].current > r.routes[best].current {
			best = i
		}
	}
	r.routes[best].current -= r.total

	fallbacks := make([]route, 0, len(r.routes)-1)
	for i, candidate := range r.routes {
		if i != best {
			fallbacks = append(fallbacks, candidate)
		}
	}
	sort.SliceStable(fallbacks, func(a, b int) bool { return fallbacks[a].weight > fallbacks[b].weight })

	ordered := make([]Repository, 0, len(r.routes))
	ordered = append(ordered, r.routes[best].repository)
	for _, fallback := range fallbacks {
		ordered = append(ordered, fallback.repository)
	}
	return ordered
}

func (r *Router) Save(ctx context.Context, enquiry Enquiry) (string, error) {
	var errs []error
	for _, repository := range r.order() {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		attemptCtx, cancel := context.WithTimeout(ctx, r.timeout)
		err := repository.Save(attemptCtx, enquiry)
		cancel()
		if err == nil {
			return repository.Name(), nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", repository.Name(), err))
	}
	return "", fmt.Errorf("enquiry: could not save in any store: %w", errors.Join(errs...))
}
