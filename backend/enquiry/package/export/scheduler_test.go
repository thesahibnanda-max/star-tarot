package export

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingRunner struct {
	runs    atomic.Int32
	running atomic.Int32
	overlap atomic.Bool
	hold    time.Duration
	err     error
	panics  bool
}

func (c *countingRunner) Run(ctx context.Context) error {
	if c.running.Add(1) > 1 {
		c.overlap.Store(true)
	}
	defer c.running.Add(-1)
	c.runs.Add(1)
	if c.panics {
		panic("boom")
	}
	select {
	case <-time.After(c.hold):
	case <-ctx.Done():
		return ctx.Err()
	}
	return c.err
}

func TestScheduler_RunsAtStartAndOnEveryTick(t *testing.T) {
	t.Parallel()

	runner := &countingRunner{err: errors.New("logged, not fatal")}
	scheduler := NewScheduler(time.Second, runner, discardLogger())
	scheduler.Start()
	require.Eventually(t, func() bool { return runner.runs.Load() >= 3 }, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, scheduler.Stop(context.Background()))

	stopped := runner.runs.Load()
	time.Sleep(1500 * time.Millisecond)
	assert.Equal(t, stopped, runner.runs.Load(), "no runs after stop")
}

func TestScheduler_NeverOverlapsRuns(t *testing.T) {
	t.Parallel()

	runner := &countingRunner{hold: 2500 * time.Millisecond}
	scheduler := NewScheduler(time.Second, runner, discardLogger())
	scheduler.Start()
	time.Sleep(3500 * time.Millisecond)
	require.NoError(t, scheduler.Stop(context.Background()))
	assert.False(t, runner.overlap.Load())
}

func TestScheduler_StopCancelsARunningExportAndWaits(t *testing.T) {
	t.Parallel()

	runner := &countingRunner{hold: time.Hour}
	scheduler := NewScheduler(time.Hour, runner, discardLogger())
	scheduler.Start()
	require.Eventually(t, func() bool { return runner.running.Load() == 1 }, 2*time.Second, 10*time.Millisecond)

	started := time.Now()
	require.NoError(t, scheduler.Stop(context.Background()))
	assert.Less(t, time.Since(started), time.Second)
	assert.Zero(t, runner.running.Load(), "stop returns only after the run has finished")
}

func TestScheduler_StopGivesUpWhenTheDeadlinePasses(t *testing.T) {
	t.Parallel()

	stuck := make(chan struct{})
	t.Cleanup(func() { close(stuck) })
	runner := runnerFunc(func(context.Context) error { <-stuck; return nil })
	scheduler := NewScheduler(time.Hour, runner, discardLogger())
	scheduler.Start()
	time.Sleep(50 * time.Millisecond)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	assert.ErrorIs(t, scheduler.Stop(ctx), context.DeadlineExceeded)
}

func TestScheduler_SurvivesAPanickingRun(t *testing.T) {
	t.Parallel()

	runner := &countingRunner{panics: true}
	scheduler := NewScheduler(time.Second, runner, discardLogger())
	scheduler.Start()
	require.Eventually(t, func() bool { return runner.runs.Load() >= 2 }, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, scheduler.Stop(context.Background()))
}

type runnerFunc func(context.Context) error

func (f runnerFunc) Run(ctx context.Context) error { return f(ctx) }
