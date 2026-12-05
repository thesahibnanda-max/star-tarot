package export

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
)

type memoryRepo struct {
	mu           sync.Mutex
	name         string
	next         int
	records      []enquiry.Record
	oldestErr    error
	deleteFails  int
	deleteCalls  int
	onOldest     func()
	deletedBatch [][]string
}

func newMemoryRepo(name string) *memoryRepo {
	return &memoryRepo{name: name}
}

func (m *memoryRepo) Name() string { return m.name }

func (m *memoryRepo) Save(_ context.Context, e enquiry.Enquiry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.next++
	m.records = append(m.records, enquiry.Record{Ref: m.name + "-" + strconv.Itoa(m.next), Store: m.name, Enquiry: e})
	return nil
}

func (m *memoryRepo) Oldest(_ context.Context, limit int) ([]enquiry.Record, error) {
	m.mu.Lock()
	hook := m.onOldest
	if m.oldestErr != nil {
		m.mu.Unlock()
		return nil, m.oldestErr
	}
	found := slices.Clone(m.records[:min(limit, len(m.records))])
	m.mu.Unlock()
	if hook != nil {
		hook()
	}
	return found, nil
}

func (m *memoryRepo) Delete(ctx context.Context, refs []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteCalls++
	if m.deleteFails > 0 {
		m.deleteFails--
		return errors.New("delete failed")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.deletedBatch = append(m.deletedBatch, slices.Clone(refs))
	m.records = slices.DeleteFunc(m.records, func(record enquiry.Record) bool { return slices.Contains(refs, record.Ref) })
	return nil
}

func (m *memoryRepo) Ping(context.Context) error  { return nil }
func (m *memoryRepo) Close(context.Context) error { return nil }

func (m *memoryRepo) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.records)
}

type fakeSender struct {
	mu       sync.Mutex
	messages []mailer.Message
	err      error
	onSend   func()
}

func (f *fakeSender) Send(_ context.Context, messages ...mailer.Message) []error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.onSend != nil {
		f.onSend()
	}
	if f.err != nil {
		return []error{f.err}
	}
	f.messages = append(f.messages, messages...)
	return make([]error, len(messages))
}

func (f *fakeSender) sent() []mailer.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.messages)
}

type fakeLocker struct {
	mu       sync.Mutex
	err      error
	held     bool
	acquired int
	released int
}

func (f *fakeLocker) Acquire(context.Context) (Release, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, false, f.err
	}
	if f.held {
		return nil, false, nil
	}
	f.acquired++
	return func(context.Context) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.released++
		return errors.New("release noise is only logged")
	}, true, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testConfig() Config {
	return Config{
		OwnerEmail: "tina@example.com",
		Interval:   5 * time.Minute,
		RunTimeout: 3 * time.Minute,
		BatchSize:  1000,
		LockKey:    "star-tarot:export-lock",
		LockTTL:    4 * time.Minute,
		TimeZone:   "Asia/Kolkata",
	}
}

func sample(minute int) enquiry.Enquiry {
	return enquiry.Enquiry{
		ID:           enquiry.NewID(),
		ReceivedAt:   time.Date(2026, 12, 5, 4, minute, 0, 0, time.UTC),
		PackageID:    "single",
		PackageLabel: "1 question",
		Price:        169,
		ReadingType:  "Love life",
		Language:     "English",
		Questions:    []string{"Will we get back together?"},
		Email:        "client" + strconv.Itoa(minute) + "@example.com",
	}
}
