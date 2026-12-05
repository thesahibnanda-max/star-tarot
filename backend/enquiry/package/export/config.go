package export

import (
	"fmt"
	"time"

	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
)

const (
	deleteAttempts    = 4
	deleteTimeout     = 10 * time.Second
	deleteBackoffBase = 500 * time.Millisecond
	deleteBudget      = deleteAttempts*deleteTimeout + 7*deleteBackoffBase
	lockReleaseTime   = 5 * time.Second
	sentMemorySize    = 100000
	sentMemoryTTL     = 24 * time.Hour
	maxBatchesPerRun  = 10
)

type Config struct {
	OwnerEmail string        `json:"owner_email" yaml:"owner_email" validate:"required,email"`
	Interval   time.Duration `json:"interval" yaml:"interval" validate:"gte=60000000000,lte=86400000000000"`
	RunTimeout time.Duration `json:"run_timeout" yaml:"run_timeout" validate:"gte=10000000000"`
	BatchSize  int           `json:"batch_size" yaml:"batch_size" validate:"gte=1,lte=5000"`
	LockKey    string        `json:"lock_key" yaml:"lock_key" validate:"required,max=200"`
	LockTTL    time.Duration `json:"lock_ttl" yaml:"lock_ttl" validate:"gte=10000000000"`
	TimeZone   string        `json:"time_zone" yaml:"time_zone" validate:"required"`
}

func (c Config) Validate() error {
	if err := validation.Struct(c); err != nil {
		return fmt.Errorf("export: %w", err)
	}
	if _, err := time.LoadLocation(c.TimeZone); err != nil {
		return fmt.Errorf("export: time_zone %q is unknown", c.TimeZone)
	}
	if c.RunTimeout+deleteBudget > c.LockTTL {
		return fmt.Errorf("export: lock_ttl (%s) must be at least run_timeout (%s) plus %s for deleting", c.LockTTL, c.RunTimeout, deleteBudget)
	}
	if c.LockTTL > c.Interval {
		return fmt.Errorf("export: lock_ttl (%s) must not be longer than interval (%s)", c.LockTTL, c.Interval)
	}
	return nil
}
