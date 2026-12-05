package export

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
)

type Runner interface {
	Run(ctx context.Context) error
}

type cronLogger struct {
	logger *slog.Logger
}

func (l cronLogger) Info(string, ...any) {}

func (l cronLogger) Error(err error, msg string, keysAndValues ...any) {
	l.logger.Error("export cron: "+msg, append([]any{"error", err}, keysAndValues...)...)
}

type Scheduler struct {
	cron    *cron.Cron
	job     cron.Job
	startup sync.WaitGroup
	cancel  context.CancelFunc
}

func NewScheduler(interval time.Duration, runner Runner, logger *slog.Logger) *Scheduler {
	log := cronLogger{logger: logger}
	ctx, cancel := context.WithCancel(context.Background())
	job := cron.NewChain(cron.SkipIfStillRunning(log), cron.Recover(log)).Then(cron.FuncJob(func() {
		if ctx.Err() != nil {
			return
		}
		if err := runner.Run(ctx); err != nil {
			logger.Error("export: run failed", "error", err)
		}
	}))
	scheduler := &Scheduler{cron: cron.New(cron.WithLogger(log)), job: job, cancel: cancel}
	scheduler.cron.Schedule(cron.Every(interval), job)
	return scheduler
}

func (s *Scheduler) Start() {
	s.cron.Start()
	s.startup.Go(s.job.Run)
}

func (s *Scheduler) Stop(ctx context.Context) error {
	stopped := s.cron.Stop()
	s.cancel()
	done := make(chan struct{})
	go func() {
		<-stopped.Done()
		s.startup.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("export: stop: %w", ctx.Err())
	}
}
