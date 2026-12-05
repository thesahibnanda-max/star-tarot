package export

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcmongo "github.com/testcontainers/testcontainers-go/modules/mongodb"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
)

func realStores(t *testing.T) (enquiry.Repository, enquiry.Repository, *RedisLock) {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)
	ctx := context.Background()

	mongoContainer, err := tcmongo.Run(ctx, "mongo:8", tcmongo.WithReplicaSet("rs0"))
	testcontainers.CleanupContainer(t, mongoContainer)
	require.NoError(t, err)
	mongoURI, err := mongoContainer.ConnectionString(ctx)
	require.NoError(t, err)
	mongoURI += lo.Ternary(strings.Contains(mongoURI, "?"), "&", "/?") + "directConnection=true"

	redisContainer, err := tcredis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, redisContainer)
	require.NoError(t, err)
	redisURL, err := redisContainer.ConnectionString(ctx)
	require.NoError(t, err)

	mongo, err := enquiry.NewMongo(enquiry.MongoConfig{URI: mongoURI, Database: "star_tarot", Collection: "enquiries"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = mongo.Close(context.Background()) })

	client, err := enquiry.NewRedisClient(redisURL)
	require.NoError(t, err)
	redis := enquiry.NewRedis(client, "star-tarot:enquiries")
	t.Cleanup(func() { _ = redis.Close(context.Background()) })

	return mongo, redis, NewRedisLock(client, "star-tarot:export-lock", 4*time.Minute)
}

func remaining(t *testing.T, repository enquiry.Repository) int {
	t.Helper()
	records, err := repository.Oldest(context.Background(), 1000)
	require.NoError(t, err)
	return len(records)
}

func TestEndToEnd_SaveExportAndEmptyRealDatabases(t *testing.T) {
	mongo, redis, lock := realStores(t)
	ctx := context.Background()

	router, err := enquiry.NewRouter(4*time.Second, enquiry.Weighted{Repository: mongo, Weight: 90}, enquiry.Weighted{Repository: redis, Weight: 10})
	require.NoError(t, err)

	saved := map[string]string{}
	for i := range 25 {
		e := sample(i)
		e.Questions = []string{"क्या मुझे नौकरी मिलेगी?", "Comma, \"quote\"\nnewline"}
		store, err := router.Save(ctx, e)
		require.NoError(t, err)
		saved[e.ID] = store
	}
	assert.Equal(t, 23, remaining(t, mongo), "redis gets exactly one save in every ten")
	assert.Equal(t, 2, remaining(t, redis))

	sender := &fakeSender{}
	job, err := NewJob(testConfig(), Deps{
		Repositories: []enquiry.Repository{mongo, redis},
		Sender:       sender,
		Locker:       lock,
		Branding:     Branding{BrandName: "Star Tarot", CurrencySymbol: "₹"},
		Logger:       discardLogger(),
	})
	require.NoError(t, err)

	require.NoError(t, job.Run(ctx))

	sent := sender.sent()
	require.Len(t, sent, 1)
	assert.True(t, strings.HasPrefix(sent[0].Subject, "Star Tarot · 25 new enquiries · "))
	rows := readCSV(t, sent[0].Attachments[0].Data)
	require.Len(t, rows, 26)
	emailed := map[string]string{}
	for _, row := range rows[1:] {
		emailed[row[0]] = row[2]
		assert.Equal(t, "क्या मुझे नौकरी मिलेगी?", row[8])
		assert.Equal(t, "Comma, \"quote\"\nnewline", row[9])
	}
	assert.Equal(t, saved, emailed, "every saved enquiry is in the CSV exactly once, with the store it came from")

	assert.Zero(t, remaining(t, mongo), "mongo is emptied after the email went out")
	assert.Zero(t, remaining(t, redis), "redis is emptied after the email went out")

	require.NoError(t, job.Run(ctx))
	assert.Len(t, sender.sent(), 1, "nothing left, so no second email")

	_, acquired, err := lock.Acquire(ctx)
	require.NoError(t, err)
	assert.True(t, acquired, "the job released its lock")
}

func TestEndToEnd_FailedEmailKeepsEverythingInRealDatabases(t *testing.T) {
	mongo, redis, lock := realStores(t)
	ctx := context.Background()

	require.NoError(t, mongo.Save(ctx, sample(1)))
	require.NoError(t, redis.Save(ctx, sample(2)))

	sender := &fakeSender{err: assert.AnError}
	job, err := NewJob(testConfig(), Deps{
		Repositories: []enquiry.Repository{mongo, redis},
		Sender:       sender,
		Locker:       lock,
		Branding:     Branding{BrandName: "Star Tarot", CurrencySymbol: "₹"},
		Logger:       discardLogger(),
	})
	require.NoError(t, err)

	assert.Error(t, job.Run(ctx))
	assert.Equal(t, 1, remaining(t, mongo))
	assert.Equal(t, 1, remaining(t, redis))

	sender.err = nil
	require.NoError(t, job.Run(ctx))
	assert.Len(t, sender.sent(), 1)
	assert.Zero(t, remaining(t, mongo)+remaining(t, redis))
}
