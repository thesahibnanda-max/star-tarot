package export

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRedisLock(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	first := NewRedisLock(client, "lock", 4*time.Minute)
	second := NewRedisLock(client, "lock", 4*time.Minute)

	release, acquired, err := first.Acquire(ctx)
	require.NoError(t, err)
	require.True(t, acquired)
	assert.Equal(t, 4*time.Minute, server.TTL("lock"))

	_, acquired, err = second.Acquire(ctx)
	require.NoError(t, err)
	assert.False(t, acquired, "only one holder at a time")

	server.FastForward(4*time.Minute + time.Second)
	releaseSecond, acquired, err := second.Acquire(ctx)
	require.NoError(t, err)
	require.True(t, acquired, "an expired lock can be taken over")

	require.NoError(t, release(ctx))
	assert.True(t, server.Exists("lock"), "a stale holder never deletes the new holder's lock")

	require.NoError(t, releaseSecond(ctx))
	assert.False(t, server.Exists("lock"))

	server.Close()
	_, acquired, err = first.Acquire(ctx)
	assert.Error(t, err)
	assert.False(t, acquired)
}
