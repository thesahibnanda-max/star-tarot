package backend

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/thesahibnanda-max/star-tarot/backend/contact/package/handler"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/export"
	"github.com/thesahibnanda-max/star-tarot/backend/enquiry/package/repository/enquiry"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

//go:embed config.yaml
var embeddedConfig string

const startupPingTimeout = 5 * time.Second

type Config struct {
	ListenAddr string           `json:"listen_addr" yaml:"listen_addr" validate:"required"`
	Contact    handler.Config   `json:"contact" yaml:"contact"`
	RateLimits ratelimit.Config `json:"rate_limits" yaml:"rate_limits"`
	SMTP       mailer.Config    `json:"smtp" yaml:"smtp"`
	Enquiries  enquiry.Config   `json:"enquiries" yaml:"enquiries"`
	Export     export.Config    `json:"export" yaml:"export"`
}

type App struct {
	config       Config
	handler      http.Handler
	logger       *slog.Logger
	repositories []enquiry.Repository
	scheduler    *export.Scheduler
}

func LoadConfig() (Config, error) {
	return ParseConfig(embeddedConfig)
}

func ParseConfig(raw string) (Config, error) {
	config, err := utils.ReadParametrisedYAMLStrict[Config](raw)
	if err != nil {
		return Config{}, fmt.Errorf("backend config: %w", err)
	}
	if err := validation.Struct(config); err != nil {
		return Config{}, fmt.Errorf("backend config: %w", err)
	}
	if err := config.Enquiries.Validate(); err != nil {
		return Config{}, fmt.Errorf("backend config: %w", err)
	}
	if err := config.Export.Validate(); err != nil {
		return Config{}, fmt.Errorf("backend config: %w", err)
	}
	if err := requireLoopback(config.ListenAddr); err != nil {
		return Config{}, fmt.Errorf("backend config: %w", err)
	}
	return config, nil
}

func New(config Config, logger *slog.Logger) (*App, error) {
	site, err := content.Load()
	if err != nil {
		return nil, err
	}
	limiter, err := ratelimit.New(config.RateLimits)
	if err != nil {
		return nil, err
	}
	sender, err := mailer.NewSMTPSender(config.SMTP)
	if err != nil {
		return nil, err
	}

	mongoRepository, err := enquiry.NewMongo(config.Enquiries.Mongo)
	if err != nil {
		return nil, err
	}
	redisClient, err := enquiry.NewRedisClient(config.Enquiries.Redis.URL)
	if err != nil {
		_ = mongoRepository.Close(context.Background())
		return nil, err
	}
	redisRepository := enquiry.NewRedis(redisClient, config.Enquiries.Redis.Stream)
	repositories := []enquiry.Repository{mongoRepository, redisRepository}

	router, err := enquiry.NewRouter(config.Enquiries.SaveTimeout,
		enquiry.Weighted{Repository: mongoRepository, Weight: config.Enquiries.Weights.Mongo},
		enquiry.Weighted{Repository: redisRepository, Weight: config.Enquiries.Weights.Redis},
	)
	if err != nil {
		return nil, errors.Join(err, closeAll(context.Background(), repositories))
	}
	job, err := export.NewJob(config.Export, export.Deps{
		Repositories: repositories,
		Sender:       sender,
		Locker:       export.NewRedisLock(redisClient, config.Export.LockKey, config.Export.LockTTL),
		Branding:     export.Branding{BrandName: site.BrandName, CurrencySymbol: site.CurrencySymbol},
		Logger:       logger,
	})
	if err != nil {
		return nil, errors.Join(err, closeAll(context.Background(), repositories))
	}

	app, err := newApp(config, site, limiter, router, logger)
	if err != nil {
		return nil, errors.Join(err, closeAll(context.Background(), repositories))
	}
	app.repositories = repositories
	app.scheduler = export.NewScheduler(config.Export.Interval, job, logger)
	return app, nil
}

func newApp(config Config, site content.Content, limiter *ratelimit.Limiter, saver enquiry.Saver, logger *slog.Logger) (*App, error) {
	contact, err := handler.New(config.Contact, site, limiter, saver, logger)
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.Handle("POST /api/contact", http.NewCrossOriginProtection().Handler(contact))
	mux.HandleFunc("/api/contact", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed")
	})
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSONError(w, http.StatusNotFound, "not_found")
	})

	return &App{config: config, handler: mux, logger: logger}, nil
}

func (a *App) Handler() http.Handler {
	return a.handler
}

func (a *App) StartJobs() {
	for _, repository := range a.repositories {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), startupPingTimeout)
			defer cancel()
			if err := repository.Ping(ctx); err != nil {
				a.logger.Warn("enquiry store not reachable yet, will keep retrying", "store", repository.Name(), "error", err)
				return
			}
			a.logger.Info("enquiry store reachable", "store", repository.Name())
		}()
	}
	if a.scheduler != nil {
		a.scheduler.Start()
	}
}

func (a *App) Shutdown(ctx context.Context) error {
	var errs []error
	if a.scheduler != nil {
		errs = append(errs, a.scheduler.Stop(ctx))
	}
	errs = append(errs, closeAll(ctx, a.repositories))
	return errors.Join(errs...)
}

func closeAll(ctx context.Context, repositories []enquiry.Repository) error {
	var errs []error
	for _, repository := range repositories {
		if err := repository.Close(ctx); err != nil {
			errs = append(errs, fmt.Errorf("close %s: %w", repository.Name(), err))
		}
	}
	return errors.Join(errs...)
}

func (a *App) Server() *http.Server {
	return &http.Server{
		Addr:              a.config.ListenAddr,
		Handler:           a.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}

func requireLoopback(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen_addr: %w", err)
	}
	if number, err := strconv.Atoi(port); err != nil || number < 0 || number > 65535 {
		return fmt.Errorf("listen_addr %q has an invalid port", addr)
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("listen_addr %q must be a loopback address so the backend is never public", addr)
	}
	return nil
}

func writeJSONError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`{"error":"` + code + `"}`))
}
