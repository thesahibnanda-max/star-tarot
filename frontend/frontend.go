package frontend

import (
	_ "embed"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/klauspost/compress/gzhttp"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/clientip"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/utils"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/validation"
	"github.com/thesahibnanda-max/star-tarot/frontend/package/headers"
	"github.com/thesahibnanda-max/star-tarot/frontend/package/proxy"
	"github.com/thesahibnanda-max/star-tarot/frontend/package/static"
)

const requestsGroup = "requests"

//go:embed config.yaml
var embeddedConfig string

type Config struct {
	ListenAddr       string           `json:"listen_addr" yaml:"listen_addr" validate:"required"`
	TrustedIPHeaders []string         `json:"trusted_ip_headers" yaml:"trusted_ip_headers" validate:"max=5,dive,required,singleline,max=64"`
	ProxyTimeout     time.Duration    `json:"proxy_timeout" yaml:"proxy_timeout" validate:"gte=1000000000,lte=120000000000"`
	RateLimits       ratelimit.Config `json:"rate_limits" yaml:"rate_limits"`
}

type Deps struct {
	Dist         fs.FS
	BackendURL   *url.URL
	PixelEnabled bool
	Logger       *slog.Logger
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
		return Config{}, fmt.Errorf("frontend config: %w", err)
	}
	if err := validation.Struct(config); err != nil {
		return Config{}, fmt.Errorf("frontend config: %w", err)
	}
	return config, nil
}

func New(config Config, deps Deps) (*App, error) {
	limiter, err := ratelimit.New(config.RateLimits)
	if err != nil {
		return nil, fmt.Errorf("frontend: %w", err)
	}
	if err := limiter.Require(requestsGroup); err != nil {
		return nil, fmt.Errorf("frontend: %w", err)
	}
	files, err := static.New(deps.Dist)
	if err != nil {
		return nil, fmt.Errorf("frontend: %w", err)
	}

	clientIP := func(r *http.Request) string {
		return clientip.FromTrustedHeaders(r, config.TrustedIPHeaders)
	}

	mux := http.NewServeMux()
	mux.Handle("/api/", proxy.New(deps.BackendURL, clientIP, config.ProxyTimeout, deps.Logger))
	mux.Handle("/", files)

	limited := rateLimit(mux, limiter, clientIP)

	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	root.Handle("/", limited)

	return &App{config: config, handler: headers.Secure(gzhttp.GzipHandler(root), deps.PixelEnabled)}, nil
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
		MaxHeaderBytes:    32 << 10,
	}
}

func rateLimit(next http.Handler, limiter *ratelimit.Limiter, clientIP func(*http.Request) string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, retryAfter := limiter.Allow(requestsGroup, clientIP(r)); !ok {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"rate_limited","retry_after_seconds":` + strconv.Itoa(seconds) + `}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}
