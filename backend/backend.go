package backend

import (
	_ "embed"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/thesahibnanda-max/star-tarot/backend/contact/package/handler"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

//go:embed config.yaml
var embeddedConfig string

type Config struct {
	ListenAddr string           `json:"listen_addr" yaml:"listen_addr" validate:"required"`
	Contact    handler.Config   `json:"contact" yaml:"contact"`
	RateLimits ratelimit.Config `json:"rate_limits" yaml:"rate_limits"`
	SMTP       mailer.Config    `json:"smtp" yaml:"smtp"`
}

type App struct {
	config  Config
	handler http.Handler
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
	return newApp(config, site, limiter, sender, logger)
}

func newApp(config Config, site content.Content, limiter *ratelimit.Limiter, sender mailer.Sender, logger *slog.Logger) (*App, error) {
	contact, err := handler.New(config.Contact, site, limiter, sender, logger)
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

	return &App{config: config, handler: mux}, nil
}

func (a *App) Handler() http.Handler {
	return a.handler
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
