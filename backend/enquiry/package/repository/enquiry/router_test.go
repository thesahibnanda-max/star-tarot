package enquiry

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestRouter(t *testing.T, mongoWeight, redisWeight int) (*Router, *fakeRepo, *fakeRepo) {
	t.Helper()
	mongo := &fakeRepo{name: MongoStore}
	redis := &fakeRepo{name: RedisStore}
	router, err := NewRouter(time.Second, Weighted{Repository: mongo, Weight: mongoWeight}, Weighted{Repository: redis, Weight: redisWeight})
	require.NoError(t, err)
	return router, mongo, redis
}

func TestRouter_ExactInterleavedSplit(t *testing.T) {
	t.Parallel()

	router, mongo, redis := newTestRouter(t, 90, 10)
	var sequence strings.Builder
	for range 1000 {
		store, err := router.Save(context.Background(), Enquiry{ID: NewID()})
		require.NoError(t, err)
		sequence.WriteString(store[:1])
	}

	assert.Equal(t, 900, mongo.count())
	assert.Equal(t, 100, redis.count())
	runs := sequence.String()
	for start := 0; start+10 <= len(runs); start += 10 {
		assert.Equal(t, 1, strings.Count(runs[start:start+10], "r"), "every block of 10 has exactly one redis save: %s", runs[start:start+10])
	}
	assert.NotContains(t, runs, "rr")
}

func TestRouter_OtherSplits(t *testing.T) {
	t.Parallel()

	for _, weights := range [][2]int{{50, 50}, {70, 30}, {100, 0}, {0, 100}, {1, 99}} {
		router, mongo, redis := newTestRouter(t, weights[0], weights[1])
		for range 100 {
			_, err := router.Save(context.Background(), Enquiry{})
			require.NoError(t, err)
		}
		assert.Equal(t, weights[0], mongo.count(), "%v", weights)
		assert.Equal(t, weights[1], redis.count(), "%v", weights)
	}
}

func TestRouter_FailsOverBothWays(t *testing.T) {
	t.Parallel()

	router, mongo, redis := newTestRouter(t, 90, 10)
	mongo.err = errors.New("mongo down")
	for range 20 {
		store, err := router.Save(context.Background(), Enquiry{})
		require.NoError(t, err)
		assert.Equal(t, RedisStore, store)
	}
	assert.Equal(t, 20, redis.count())

	router, mongo, redis = newTestRouter(t, 90, 10)
	redis.err = errors.New("redis down")
	for range 20 {
		store, err := router.Save(context.Background(), Enquiry{})
		require.NoError(t, err)
		assert.Equal(t, MongoStore, store)
	}
	assert.Equal(t, 20, mongo.count())
}

func TestRouter_ZeroWeightIsStillAFallback(t *testing.T) {
	t.Parallel()

	router, mongo, redis := newTestRouter(t, 100, 0)
	mongo.err = errors.New("mongo down")
	store, err := router.Save(context.Background(), Enquiry{})
	require.NoError(t, err)
	assert.Equal(t, RedisStore, store)
	assert.Equal(t, 1, redis.count())
}

func TestRouter_AllStoresFail(t *testing.T) {
	t.Parallel()

	router, mongo, redis := newTestRouter(t, 90, 10)
	mongo.err = errors.New("mongo down")
	redis.err = errors.New("redis down")
	store, err := router.Save(context.Background(), Enquiry{})
	assert.Empty(t, store)
	assert.ErrorContains(t, err, "could not save in any store")
	assert.ErrorContains(t, err, "mongo: mongo down")
	assert.ErrorContains(t, err, "redis: redis down")
}

func TestRouter_StopsWhenCallerGivesUp(t *testing.T) {
	t.Parallel()

	router, mongo, redis := newTestRouter(t, 90, 10)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := router.Save(ctx, Enquiry{})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, mongo.count()+redis.count())
}

type slowRepo struct{ fakeRepo }

func (s *slowRepo) Save(ctx context.Context, e Enquiry) error {
	<-ctx.Done()
	return ctx.Err()
}

func TestRouter_EachAttemptHasItsOwnTimeout(t *testing.T) {
	t.Parallel()

	slow := &slowRepo{fakeRepo{name: MongoStore}}
	backup := &fakeRepo{name: RedisStore}
	router, err := NewRouter(50*time.Millisecond, Weighted{Repository: slow, Weight: 90}, Weighted{Repository: backup, Weight: 10})
	require.NoError(t, err)

	started := time.Now()
	store, err := router.Save(context.Background(), Enquiry{})
	require.NoError(t, err)
	assert.Equal(t, RedisStore, store)
	assert.Less(t, time.Since(started), time.Second)
}

func TestRouter_ConcurrentSavesKeepTheSplit(t *testing.T) {
	t.Parallel()

	router, mongo, redis := newTestRouter(t, 90, 10)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 20 {
				_, err := router.Save(context.Background(), Enquiry{})
				assert.NoError(t, err)
			}
		})
	}
	wg.Wait()
	assert.Equal(t, 900, mongo.count())
	assert.Equal(t, 100, redis.count())
}

func TestNewRouter_Rejects(t *testing.T) {
	t.Parallel()

	mongo := &fakeRepo{name: MongoStore}
	redis := &fakeRepo{name: RedisStore}
	tests := []struct {
		name     string
		timeout  time.Duration
		weighted []Weighted
		want     string
	}{
		{"no timeout", 0, []Weighted{{Repository: mongo, Weight: 1}}, "timeout must be positive"},
		{"no stores", time.Second, nil, "at least one store"},
		{"nil store", time.Second, []Weighted{{Weight: 1}}, "store is nil"},
		{"negative weight", time.Second, []Weighted{{Repository: mongo, Weight: -1}}, "must not be negative"},
		{"duplicate store", time.Second, []Weighted{{Repository: mongo, Weight: 1}, {Repository: mongo, Weight: 1}}, "listed twice"},
		{"all zero", time.Second, []Weighted{{Repository: mongo}, {Repository: redis}}, "weight above zero"},
	}
	for _, tc := range tests {
		_, err := NewRouter(tc.timeout, tc.weighted...)
		assert.ErrorContains(t, err, tc.want, tc.name)
	}
}

func TestNewID_IsSortableULID(t *testing.T) {
	t.Parallel()

	previous := NewID()
	for range 1000 {
		next := NewID()
		assert.Len(t, next, 26)
		assert.Greater(t, next, previous)
		previous = next
	}
}
