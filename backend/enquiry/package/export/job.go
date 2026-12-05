package export

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
)

type Deps struct {
	Repositories []enquiry.Repository
	Sender       mailer.Sender
	Locker       Locker
	Branding     Branding
	Logger       *slog.Logger
}

type Job struct {
	config       Config
	location     *time.Location
	repositories []enquiry.Repository
	sender       mailer.Sender
	locker       Locker
	branding     Branding
	logger       *slog.Logger
	sent         *expirable.LRU[string, struct{}]
	running      sync.Mutex
	now          func() time.Time
	sleep        func(time.Duration)
}

type batch struct {
	records []enquiry.Record
	full    bool
}

func NewJob(config Config, deps Deps) (*Job, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	if len(deps.Repositories) == 0 {
		return nil, errors.New("export: at least one repository is required")
	}
	names := map[string]bool{}
	for _, repository := range deps.Repositories {
		if repository == nil {
			return nil, errors.New("export: repository is nil")
		}
		if names[repository.Name()] {
			return nil, fmt.Errorf("export: repository %s listed twice", repository.Name())
		}
		names[repository.Name()] = true
	}
	if deps.Sender == nil || deps.Logger == nil {
		return nil, errors.New("export: sender and logger are required")
	}
	location, err := time.LoadLocation(config.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	return &Job{
		config:       config,
		location:     location,
		repositories: deps.Repositories,
		sender:       deps.Sender,
		locker:       deps.Locker,
		branding:     deps.Branding,
		logger:       deps.Logger,
		sent:         expirable.NewLRU[string, struct{}](sentMemorySize, nil, sentMemoryTTL),
		now:          utils.TimeNow,
		sleep:        time.Sleep,
	}, nil
}

func (j *Job) Run(ctx context.Context) error {
	if !j.running.TryLock() {
		j.logger.Info("export: previous run still going, skipping")
		return nil
	}
	defer j.running.Unlock()

	ctx, cancel := context.WithTimeout(ctx, j.config.RunTimeout)
	defer cancel()

	if j.locker != nil {
		release, acquired, err := j.locker.Acquire(ctx)
		switch {
		case err != nil:
			j.logger.Warn("export: lock unavailable, exporting without it", "error", err)
		case !acquired:
			j.logger.Info("export: another instance is exporting, skipping")
			return nil
		default:
			defer j.release(ctx, release)
		}
	}

	for range maxBatchesPerRun {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("export: %w", err)
		}
		more, err := j.exportBatch(ctx)
		if err != nil || !more {
			return err
		}
	}
	return nil
}

func (j *Job) release(ctx context.Context, release Release) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), lockReleaseTime)
	defer cancel()
	if err := release(releaseCtx); err != nil {
		j.logger.Warn("export: lock release failed, it will expire on its own", "error", err)
	}
}

func (j *Job) exportBatch(ctx context.Context) (bool, error) {
	found := j.collect(ctx)
	if len(found.records) == 0 {
		return false, nil
	}

	fresh := j.freshRecords(found.records)
	if len(fresh) == 0 {
		j.deleteSent(ctx, found.records)
		return found.full, nil
	}

	message, err := BuildEmail(fresh, j.config.OwnerEmail, j.branding, j.location, j.now())
	if err != nil {
		j.deleteSent(ctx, found.records)
		return false, err
	}

	if errs := j.sender.Send(ctx, message); len(errs) != 1 || errs[0] != nil {
		j.deleteSent(ctx, found.records)
		return false, fmt.Errorf("export: email not sent, %d enquiries kept for the next run: %w", len(fresh), errors.Join(errs...))
	}

	for _, record := range fresh {
		j.sent.Add(record.Enquiry.ID, struct{}{})
	}
	j.logger.Info("export: emailed enquiries", "count", len(fresh))
	j.deleteSent(ctx, found.records)
	return found.full, nil
}

func (j *Job) collect(ctx context.Context) batch {
	var found batch
	for _, repository := range j.repositories {
		records, err := repository.Oldest(ctx, j.config.BatchSize)
		if err != nil {
			j.logger.Warn("export: could not read store, trying again next run", "store", repository.Name(), "error", err)
			continue
		}
		if len(records) >= j.config.BatchSize {
			found.full = true
		}
		found.records = append(found.records, records...)
	}
	return found
}

func (j *Job) freshRecords(records []enquiry.Record) []enquiry.Record {
	seen := map[string]bool{}
	fresh := make([]enquiry.Record, 0, len(records))
	for _, record := range records {
		id := record.Enquiry.ID
		if seen[id] || j.sent.Contains(id) {
			continue
		}
		seen[id] = true
		fresh = append(fresh, record)
	}
	slices.SortStableFunc(fresh, func(a, b enquiry.Record) int {
		if byTime := a.Enquiry.ReceivedAt.Compare(b.Enquiry.ReceivedAt); byTime != 0 {
			return byTime
		}
		return cmp.Compare(a.Enquiry.ID, b.Enquiry.ID)
	})
	return fresh
}

func (j *Job) deleteSent(ctx context.Context, records []enquiry.Record) {
	refs := map[string][]string{}
	for _, record := range records {
		if j.sent.Contains(record.Enquiry.ID) {
			refs[record.Store] = append(refs[record.Store], record.Ref)
		}
	}

	cleanupCtx := context.WithoutCancel(ctx)
	for _, repository := range j.repositories {
		storeRefs := refs[repository.Name()]
		if len(storeRefs) == 0 {
			continue
		}
		if err := j.deleteWithRetry(cleanupCtx, repository, storeRefs); err != nil {
			j.logger.Error("export: delete failed after email, will retry next run without emailing again", "store", repository.Name(), "count", len(storeRefs), "error", err)
			continue
		}
		j.logger.Info("export: deleted emailed enquiries", "store", repository.Name(), "count", len(storeRefs))
	}
}

func (j *Job) deleteWithRetry(ctx context.Context, repository enquiry.Repository, refs []string) error {
	var err error
	for attempt := range deleteAttempts {
		if attempt > 0 {
			j.sleep(deleteBackoffBase << (attempt - 1))
		}
		attemptCtx, cancel := context.WithTimeout(ctx, deleteTimeout)
		err = repository.Delete(attemptCtx, refs)
		cancel()
		if err == nil {
			return nil
		}
	}
	return err
}
