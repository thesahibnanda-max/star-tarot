package enquiry

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcmongo "github.com/testcontainers/testcontainers-go/modules/mongodb"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func sampleEnquiry(minute int) Enquiry {
	return Enquiry{
		ID:             NewID(),
		ReceivedAt:     time.Date(2026, 12, 5, 4, minute, 7, 123000000, time.UTC),
		PackageID:      "triple",
		PackageLabel:   "3 questions",
		Price:          349,
		FirstTimeOffer: minute%2 == 0,
		ReadingType:    "Career",
		Language:       "Hindi",
		Questions:      []string{"क्या मुझे नौकरी मिलेगी?", "Should I move, \"yes\" or no?", "Line one\nline two"},
		Name:           "Asha",
		Age:            lo.Ternary(minute%2 == 0, lo.ToPtr(31), nil),
		Email:          "asha@example.com",
		Phone:          "+91 98765 43210",
		Details:        "=cmd|' /C calc'!A0",
		ClientIP:       "198.51.100.7",
	}
}

func refs(records []Record) []string {
	return lo.Map(records, func(record Record, _ int) string { return record.Ref })
}

func enquiries(records []Record) []Enquiry {
	return lo.Map(records, func(record Record, _ int) Enquiry { return record.Enquiry })
}

func runContract(t *testing.T, repository Repository) {
	ctx := context.Background()
	require.NoError(t, repository.Ping(ctx))

	empty, err := repository.Oldest(ctx, 10)
	require.NoError(t, err)
	assert.Empty(t, empty)
	require.NoError(t, repository.Delete(ctx, nil))

	saved := lo.Times(5, func(i int) Enquiry { return sampleEnquiry(i) })
	for _, e := range saved {
		require.NoError(t, repository.Save(ctx, e))
	}

	first, err := repository.Oldest(ctx, 3)
	require.NoError(t, err)
	require.Len(t, first, 3)
	for i, record := range first {
		assert.Equal(t, repository.Name(), record.Store)
		assert.NotEmpty(t, record.Ref)
		assert.True(t, saved[i].ReceivedAt.Equal(record.Enquiry.ReceivedAt), "received_at survives the round trip")
		record.Enquiry.ReceivedAt = saved[i].ReceivedAt
		assert.Equal(t, saved[i], record.Enquiry, "every field survives the round trip")
	}

	require.NoError(t, repository.Delete(ctx, refs(first[:2])))
	require.NoError(t, repository.Delete(ctx, refs(first[:2])), "deleting twice is harmless")

	late := sampleEnquiry(30)
	require.NoError(t, repository.Save(ctx, late), "an enquiry saved mid-export")

	rest, err := repository.Oldest(ctx, 100)
	require.NoError(t, err)
	assert.Equal(t, []string{saved[2].ID, saved[3].ID, saved[4].ID, late.ID}, lo.Map(enquiries(rest), func(e Enquiry, _ int) string { return e.ID }), "only the deleted ones are gone, order kept")

	require.NoError(t, repository.Delete(ctx, refs(rest)))
	left, err := repository.Oldest(ctx, 100)
	require.NoError(t, err)
	assert.Empty(t, left, "store is empty after deleting everything")
}

func startRedis(t *testing.T) *redis.Client {
	t.Helper()
	server := miniredis.RunT(t)
	client, err := NewRedisClient("redis://" + server.Addr())
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestRedis_ContractInMemory(t *testing.T) {
	t.Parallel()
	runContract(t, NewRedis(startRedis(t), "star-tarot:enquiries"))
}

func TestRedis_UnreadableEntriesStillComeBack(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	client := startRedis(t)
	repository := NewRedis(client, "s")
	require.NoError(t, client.XAdd(ctx, &redis.XAddArgs{Stream: "s", Values: []any{"enquiry", "{not json"}}).Err())
	require.NoError(t, client.XAdd(ctx, &redis.XAddArgs{Stream: "s", Values: []any{"other", "x"}}).Err())
	require.NoError(t, client.XAdd(ctx, &redis.XAddArgs{Stream: "s", Values: []any{"enquiry", `{"email":"no-id@example.com"}`}}).Err())

	records, err := repository.Oldest(ctx, 10)
	require.NoError(t, err)
	require.Len(t, records, 3)
	for _, record := range records {
		assert.Equal(t, record.Ref, record.Enquiry.ID)
		assert.True(t, strings.HasPrefix(record.Enquiry.Details, unreadablePrefix))
	}
	assert.Contains(t, records[0].Enquiry.Details, "{not json")

	require.NoError(t, repository.Delete(ctx, refs(records)))
	left, err := repository.Oldest(ctx, 10)
	require.NoError(t, err)
	assert.Empty(t, left)
}

func TestRedis_ErrorsWhenUnreachable(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	server := miniredis.RunT(t)
	client, err := NewRedisClient("redis://" + server.Addr())
	require.NoError(t, err)
	repository := NewRedis(client, "s")
	server.Close()

	assert.ErrorContains(t, repository.Save(ctx, sampleEnquiry(1)), "redis xadd")
	_, err = repository.Oldest(ctx, 1)
	assert.ErrorContains(t, err, "redis xrange")
	assert.ErrorContains(t, repository.Delete(ctx, []string{"1-1"}), "redis xdel")
	assert.Error(t, repository.Ping(ctx))
	assert.NoError(t, repository.Close(ctx))
}

func TestNewRedisClient_RejectsBadURL(t *testing.T) {
	t.Parallel()

	_, err := NewRedisClient("http://user:secret@host")
	assert.EqualError(t, err, "enquiry: redis url is invalid")
}

func TestNewMongo_RejectsBadURI(t *testing.T) {
	t.Parallel()

	_, err := NewMongo(MongoConfig{URI: "mongodb://user:secret@", Database: "d", Collection: "c"})
	assert.EqualError(t, err, "enquiry: mongo uri is invalid")
}

func TestMongo_ErrorsWhenUnreachable(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	repository, err := NewMongo(MongoConfig{URI: "mongodb://127.0.0.1:1", Database: "d", Collection: "c"})
	require.NoError(t, err, "connecting is lazy so a database outage never stops the site")

	assert.ErrorContains(t, repository.Save(ctx, sampleEnquiry(1)), "mongo insert")
	_, err = repository.Oldest(ctx, 1)
	assert.ErrorContains(t, err, "mongo find")
	assert.ErrorContains(t, repository.Delete(ctx, []string{"x"}), "mongo delete")
	assert.Error(t, repository.Ping(ctx))
	assert.NoError(t, repository.Close(context.Background()))
}

func startMongo(t *testing.T) string {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)
	ctx := context.Background()
	container, err := tcmongo.Run(ctx, "mongo:8", tcmongo.WithReplicaSet("rs0"))
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	uri, err := container.ConnectionString(ctx)
	require.NoError(t, err)
	if strings.Contains(uri, "?") {
		return uri + "&directConnection=true"
	}
	return uri + "/?directConnection=true"
}

func TestMongo_ContractAgainstRealMongo(t *testing.T) {
	uri := startMongo(t)
	ctx := context.Background()

	repository, err := NewMongo(MongoConfig{URI: uri, Database: "star_tarot_test", Collection: "enquiries"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = repository.Close(context.Background()) })
	runContract(t, repository)

	e := sampleEnquiry(1)
	require.NoError(t, repository.Save(ctx, e))
	require.NoError(t, repository.Save(ctx, e), "saving the same id again is treated as already saved")
	records, err := repository.Oldest(ctx, 10)
	require.NoError(t, err)
	require.Len(t, records, 1)
	require.NoError(t, repository.Delete(ctx, refs(records)))

	collection := repository.(*mongoRepo).collection
	_, err = collection.InsertOne(ctx, bson.D{{Key: "_id", Value: "01BROKEN"}, {Key: "price", Value: "not a number"}})
	require.NoError(t, err)
	_, err = collection.InsertOne(ctx, bson.D{{Key: "_id", Value: primitive.NewObjectID()}, {Key: "email", Value: "manual@example.com"}})
	require.NoError(t, err)

	records, err = repository.Oldest(ctx, 10)
	require.NoError(t, err)
	require.Len(t, records, 1, "documents we did not write (non-string _id) are left alone")
	assert.Equal(t, "01BROKEN", records[0].Ref)
	assert.True(t, strings.HasPrefix(records[0].Enquiry.Details, unreadablePrefix))
	require.NoError(t, repository.Delete(ctx, refs(records)))
}

func TestRedis_ContractAgainstRealRedis(t *testing.T) {
	testcontainers.SkipIfProviderIsNotHealthy(t)
	ctx := context.Background()
	container, err := tcredis.Run(ctx, "redis:7-alpine")
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	url, err := container.ConnectionString(ctx)
	require.NoError(t, err)

	client, err := NewRedisClient(url)
	require.NoError(t, err)
	repository := NewRedis(client, "star-tarot:enquiries")
	t.Cleanup(func() { _ = repository.Close(context.Background()) })
	runContract(t, repository)
}
