package export

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
)

type harness struct {
	job    *Job
	mongo  *memoryRepo
	redis  *memoryRepo
	sender *fakeSender
	locker *fakeLocker
	sleeps []time.Duration
}

func newHarness(t *testing.T, mutate func(*Config)) *harness {
	t.Helper()
	config := testConfig()
	if mutate != nil {
		mutate(&config)
	}
	h := &harness{mongo: newMemoryRepo(enquiry.MongoStore), redis: newMemoryRepo(enquiry.RedisStore), sender: &fakeSender{}, locker: &fakeLocker{}}
	job, err := NewJob(config, Deps{
		Repositories: []enquiry.Repository{h.mongo, h.redis},
		Sender:       h.sender,
		Locker:       h.locker,
		Branding:     Branding{BrandName: "Star Tarot", CurrencySymbol: "₹"},
		Logger:       discardLogger(),
	})
	require.NoError(t, err)
	job.now = func() time.Time { return time.Date(2026, 12, 5, 4, 35, 0, 0, time.UTC) }
	job.sleep = func(d time.Duration) { h.sleeps = append(h.sleeps, d) }
	h.job = job
	return h
}

func (h *harness) save(t *testing.T, repo *memoryRepo, e enquiry.Enquiry) {
	t.Helper()
	require.NoError(t, repo.Save(context.Background(), e))
}

func csvLines(t *testing.T, data []byte) []string {
	t.Helper()
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte(byteOrderMark)))).ReadAll()
	require.NoError(t, err)
	return lo.Map(rows, func(row []string, _ int) string { return strings.Join(row, ",") })
}

func TestJob_NoDataMeansNoEmail(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	require.NoError(t, h.job.Run(context.Background()))
	assert.Empty(t, h.sender.sent())
	assert.Zero(t, h.mongo.deleteCalls+h.redis.deleteCalls)
	assert.Equal(t, 1, h.locker.released, "the lock is released even when there is nothing to do")
}

func TestJob_EmailsEverythingThenEmptiesBothStores(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(3))
	h.save(t, h.redis, sample(1))
	h.save(t, h.mongo, sample(2))

	require.NoError(t, h.job.Run(context.Background()))

	sent := h.sender.sent()
	require.Len(t, sent, 1)
	message := sent[0]
	assert.Equal(t, "tina@example.com", message.To)
	assert.Equal(t, "Star Tarot · 3 new enquiries · 5 Dec 2026, 10:05 IST", message.Subject)
	require.Len(t, message.Attachments, 1)
	assert.Equal(t, "enquiries-2026-12-05-1005.csv", message.Attachments[0].Filename)
	lines := csvLines(t, message.Attachments[0].Data)
	require.Len(t, lines, 4)
	assert.Contains(t, lines[1], "client1@example.com", "rows are in arrival order across stores")
	assert.Contains(t, lines[1], ",redis,")
	assert.Contains(t, lines[2], "client2@example.com")
	assert.Contains(t, lines[3], "client3@example.com")

	assert.Zero(t, h.mongo.count())
	assert.Zero(t, h.redis.count())

	require.NoError(t, h.job.Run(context.Background()))
	assert.Len(t, h.sender.sent(), 1, "the next run finds nothing and sends nothing")
}

func TestJob_FailedEmailDeletesNothing(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	h.save(t, h.redis, sample(2))
	h.sender.err = errors.New("gmail down")

	err := h.job.Run(context.Background())
	assert.ErrorContains(t, err, "email not sent, 2 enquiries kept for the next run")
	assert.Equal(t, 1, h.mongo.count())
	assert.Equal(t, 1, h.redis.count())
	assert.Zero(t, h.mongo.deleteCalls+h.redis.deleteCalls)

	h.sender.err = nil
	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 1)
	assert.Len(t, csvLines(t, h.sender.sent()[0].Attachments[0].Data), 3, "both kept enquiries go out on the next run")
	assert.Zero(t, h.mongo.count()+h.redis.count())
}

func TestJob_EnquiryArrivingDuringExportSurvives(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	late := sample(2)
	h.sender.onSend = func() { _ = h.mongo.Save(context.Background(), late) }

	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 1)
	assert.Len(t, csvLines(t, h.sender.sent()[0].Attachments[0].Data), 2)
	require.Equal(t, 1, h.mongo.count(), "the late enquiry is not deleted")
	h.sender.onSend = nil

	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 2)
	assert.Contains(t, string(h.sender.sent()[1].Attachments[0].Data), "client2@example.com")
	assert.Zero(t, h.mongo.count())
}

func TestJob_UnreadableStoreDoesNotBlockTheOther(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	h.save(t, h.redis, sample(2))
	h.mongo.oldestErr = errors.New("mongo down")

	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 1)
	assert.Contains(t, string(h.sender.sent()[0].Attachments[0].Data), "client2@example.com")
	assert.Equal(t, 1, h.mongo.count(), "mongo is untouched while it is down")
	assert.Zero(t, h.mongo.deleteCalls)
	assert.Zero(t, h.redis.count())

	h.mongo.oldestErr = nil
	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 2)
	assert.Contains(t, string(h.sender.sent()[1].Attachments[0].Data), "client1@example.com")
	assert.Zero(t, h.mongo.count())
}

func TestJob_DeleteIsRetriedWithBackoff(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	h.mongo.deleteFails = 3

	require.NoError(t, h.job.Run(context.Background()))
	assert.Equal(t, 4, h.mongo.deleteCalls)
	assert.Equal(t, []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second}, h.sleeps)
	assert.Zero(t, h.mongo.count())
}

func TestJob_DeleteThatKeepsFailingIsRetriedNextRunWithoutEmailingAgain(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	first := sample(1)
	h.save(t, h.mongo, first)
	h.mongo.deleteFails = deleteAttempts

	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 1)
	assert.Equal(t, 1, h.mongo.count(), "still there because every delete failed")

	second := sample(2)
	h.save(t, h.mongo, second)
	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 2)
	body := string(h.sender.sent()[1].Attachments[0].Data)
	assert.NotContains(t, body, first.ID, "already emailed, so not emailed again")
	assert.Contains(t, body, second.ID)
	assert.Zero(t, h.mongo.count(), "the recovered store ends up empty")

	h.save(t, h.redis, first)
	require.NoError(t, h.job.Run(context.Background()))
	assert.Len(t, h.sender.sent(), 2, "a leftover copy that was already emailed is only deleted")
	assert.Zero(t, h.redis.count())
}

func TestJob_SameEnquiryInBothStoresIsOneRowAndBothCopiesGo(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	twin := sample(1)
	h.save(t, h.mongo, twin)
	h.save(t, h.redis, twin)
	h.save(t, h.redis, twin)

	require.NoError(t, h.job.Run(context.Background()))
	require.Len(t, h.sender.sent(), 1)
	lines := csvLines(t, h.sender.sent()[0].Attachments[0].Data)
	assert.Len(t, lines, 2, "header and one row")
	assert.Equal(t, "Star Tarot · 1 new enquiry · 5 Dec 2026, 10:05 IST", h.sender.sent()[0].Subject)
	assert.Zero(t, h.mongo.count())
	assert.Zero(t, h.redis.count())
}

func TestJob_BatchesUntilEmptyButAtMostTenPerRun(t *testing.T) {
	t.Parallel()

	h := newHarness(t, func(c *Config) { c.BatchSize = 2 })
	for i := range 5 {
		h.save(t, h.mongo, sample(i))
	}
	require.NoError(t, h.job.Run(context.Background()))
	assert.Len(t, h.sender.sent(), 3, "2 + 2 + 1")
	assert.Zero(t, h.mongo.count())

	h = newHarness(t, func(c *Config) { c.BatchSize = 1 })
	for i := range 12 {
		h.save(t, h.mongo, sample(i))
	}
	require.NoError(t, h.job.Run(context.Background()))
	assert.Len(t, h.sender.sent(), maxBatchesPerRun)
	assert.Equal(t, 2, h.mongo.count(), "the rest waits for the next run")
}

func TestJob_SkipsWhenAnotherInstanceHoldsTheLock(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	h.locker.held = true

	require.NoError(t, h.job.Run(context.Background()))
	assert.Empty(t, h.sender.sent())
	assert.Equal(t, 1, h.mongo.count())
}

func TestJob_ExportsWithoutLockWhenRedisIsDown(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	h.locker.err = errors.New("redis down")

	require.NoError(t, h.job.Run(context.Background()))
	assert.Len(t, h.sender.sent(), 1)
	assert.Zero(t, h.mongo.count())
}

func TestJob_WorksWithoutALocker(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.job.locker = nil
	h.save(t, h.redis, sample(1))
	require.NoError(t, h.job.Run(context.Background()))
	assert.Len(t, h.sender.sent(), 1)
	assert.Zero(t, h.redis.count())
}

func TestJob_DeletesEvenIfCancelledRightAfterSending(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	ctx, cancel := context.WithCancel(context.Background())
	h.sender.onSend = cancel

	err := h.job.Run(ctx)
	assert.NoError(t, err)
	assert.Len(t, h.sender.sent(), 1)
	assert.Zero(t, h.mongo.count(), "a sent email is always followed by its delete")
}

func TestJob_CancelledBeforeStartDoesNothing(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.job.locker = nil
	h.save(t, h.mongo, sample(1))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.ErrorIs(t, h.job.Run(ctx), context.Canceled)
	assert.Empty(t, h.sender.sent())
	assert.Equal(t, 1, h.mongo.count())
}

func TestJob_OverlappingRunsAreSkipped(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	h.save(t, h.mongo, sample(1))
	var inner atomic.Int32
	h.mongo.onOldest = func() {
		if inner.Add(1) == 1 {
			assert.NoError(t, h.job.Run(context.Background()), "a second run while one is going returns straight away")
		}
	}

	require.NoError(t, h.job.Run(context.Background()))
	assert.Len(t, h.sender.sent(), 1)
}

func TestNewJob_Rejects(t *testing.T) {
	t.Parallel()

	repo := newMemoryRepo("mongo")
	good := Deps{Repositories: []enquiry.Repository{repo}, Sender: &fakeSender{}, Logger: discardLogger()}

	bad := testConfig()
	bad.OwnerEmail = "nope"
	_, err := NewJob(bad, good)
	assert.ErrorContains(t, err, "owner_email")

	for name, deps := range map[string]Deps{
		"no repositories": {Sender: &fakeSender{}, Logger: discardLogger()},
		"nil repository":  {Repositories: []enquiry.Repository{nil}, Sender: &fakeSender{}, Logger: discardLogger()},
		"duplicate":       {Repositories: []enquiry.Repository{repo, repo}, Sender: &fakeSender{}, Logger: discardLogger()},
		"no sender":       {Repositories: []enquiry.Repository{repo}, Logger: discardLogger()},
		"no logger":       {Repositories: []enquiry.Repository{repo}, Sender: &fakeSender{}},
	} {
		_, err := NewJob(testConfig(), deps)
		assert.Error(t, err, name)
	}
}

func TestConfig_Validate(t *testing.T) {
	t.Parallel()

	assert.NoError(t, testConfig().Validate())
	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"interval under a minute", func(c *Config) { c.Interval = 30 * time.Second }, "interval"},
		{"batch zero", func(c *Config) { c.BatchSize = 0 }, "batch_size"},
		{"no lock key", func(c *Config) { c.LockKey = "" }, "lock_key"},
		{"unknown zone", func(c *Config) { c.TimeZone = "Nowhere/Land" }, "time_zone"},
		{"lock too short for run and delete", func(c *Config) { c.LockTTL = 3*time.Minute + 30*time.Second }, "plus"},
		{"lock longer than interval", func(c *Config) { c.LockTTL = 6 * time.Minute }, "must not be longer than interval"},
	}
	for _, tc := range tests {
		config := testConfig()
		tc.mutate(&config)
		assert.ErrorContains(t, config.Validate(), tc.want, tc.name)
	}
}

func TestJob_SameMomentIsOrderedByID(t *testing.T) {
	t.Parallel()

	h := newHarness(t, nil)
	first, second := sample(1), sample(1)
	second.Email = "second@example.com"
	h.save(t, h.redis, second)
	h.save(t, h.mongo, first)

	require.NoError(t, h.job.Run(context.Background()))
	lines := csvLines(t, h.sender.sent()[0].Attachments[0].Data)
	require.Len(t, lines, 3)
	assert.True(t, strings.HasPrefix(lines[1], first.ID))
	assert.True(t, strings.HasPrefix(lines[2], second.ID))
}
