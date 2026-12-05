package frontend

import (
	"compress/gzip"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
)

func testDist() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte("<!DOCTYPE html><title>Star Tarot</title>" + strings.Repeat("<p>stars</p>", 200))},
		"404.html":   {Data: []byte("<h1>lost</h1>")},
	}
}

func testConfig(burst int) Config {
	return Config{
		ListenAddr:       "127.0.0.1:0",
		TrustedIPHeaders: []string{"CF-Connecting-IP", "X-Forwarded-For"},
		ProxyTimeout:     5 * time.Second,
		RateLimits: ratelimit.Config{
			CacheSize: 100,
			TTL:       time.Minute,
			Rules:     map[string]ratelimit.Rule{requestsGroup: {Requests: 60, Per: time.Minute, Burst: burst}},
		},
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestApp(t *testing.T, config Config, backendURL string) *App {
	t.Helper()
	target, err := url.Parse(backendURL)
	require.NoError(t, err)
	app, err := New(config, Deps{Dist: testDist(), BackendURL: target, PixelEnabled: true, Logger: discardLogger()})
	require.NoError(t, err)
	return app
}

func serve(app *App, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	app.Handler().ServeHTTP(w, r)
	return w
}

func TestLoadConfig_Embedded(t *testing.T) {
	t.Setenv("PORT", "10000")

	config, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0:10000", config.ListenAddr)
	assert.Equal(t, []string{"CF-Connecting-IP", "True-Client-IP", "X-Forwarded-For"}, config.TrustedIPHeaders)
	assert.Equal(t, 25*time.Second, config.ProxyTimeout)
	assert.Equal(t, ratelimit.Rule{Requests: 600, Per: time.Minute, Burst: 200}, config.RateLimits.Rules[requestsGroup])
}

func TestLoadConfig_RequiresPort(t *testing.T) {
	t.Setenv("PORT", "")
	_, err := ParseConfig(strings.Replace(embeddedConfig, "${PORT}", "${STAR_TAROT_UNSET_PORT}", 1))
	assert.EqualError(t, err, "frontend config: missing environment variables: STAR_TAROT_UNSET_PORT")
}

func TestParseConfig_Rejections(t *testing.T) {
	t.Setenv("PORT", "10000")

	for name, raw := range map[string]string{
		"unknown key":    embeddedConfig + "extra: 1\n",
		"tiny timeout":   strings.Replace(embeddedConfig, "proxy_timeout: 25s", "proxy_timeout: 1ms", 1),
		"header newline": strings.Replace(embeddedConfig, "- True-Client-IP", "- \"True-Client-IP\\nX: y\"", 1),
	} {
		_, err := ParseConfig(raw)
		assert.ErrorContains(t, err, "frontend config", name)
	}
}

func TestNew_Errors(t *testing.T) {
	t.Parallel()

	target := &url.URL{Scheme: "http", Host: "127.0.0.1:1"}

	bad := testConfig(10)
	bad.RateLimits.CacheSize = 0
	_, err := New(bad, Deps{Dist: testDist(), BackendURL: target, Logger: discardLogger()})
	assert.ErrorContains(t, err, "frontend: ratelimit")

	wrongGroup := testConfig(10)
	wrongGroup.RateLimits.Rules = map[string]ratelimit.Rule{"other": {Requests: 1, Per: time.Minute, Burst: 1}}
	_, err = New(wrongGroup, Deps{Dist: testDist(), BackendURL: target, Logger: discardLogger()})
	assert.ErrorContains(t, err, "missing rules: requests")

	_, err = New(testConfig(10), Deps{Dist: fstest.MapFS{}, BackendURL: target, Logger: discardLogger()})
	assert.ErrorContains(t, err, "index.html missing")
}

func TestHandler_ServesPagesWithSecurityHeadersAndGzip(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, testConfig(50), "http://127.0.0.1:1")

	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	w := serve(app, r)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "gzip", w.Header().Get("Content-Encoding"))
	reader, err := gzip.NewReader(w.Body)
	require.NoError(t, err)
	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Contains(t, string(body), "<title>Star Tarot</title>")
	assert.Contains(t, w.Header().Get("Content-Security-Policy"), "https://connect.facebook.net")

	notFound := serve(app, httptest.NewRequest(http.MethodGet, "/missing", nil))
	assert.Equal(t, http.StatusNotFound, notFound.Code)
	assert.Equal(t, "DENY", notFound.Header().Get("X-Frame-Options"))

	badGateway := serve(app, httptest.NewRequest(http.MethodPost, "/api/contact", nil))
	assert.Equal(t, http.StatusBadGateway, badGateway.Code)
	assert.Equal(t, "nosniff", badGateway.Header().Get("X-Content-Type-Options"))
}

func TestHandler_RateLimitPerClientIPButNotHealthz(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, testConfig(3), "http://127.0.0.1:1")

	request := func(ip string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("CF-Connecting-IP", ip)
		return r
	}

	for i := 0; i < 3; i++ {
		require.Equal(t, http.StatusOK, serve(app, request("203.0.113.1")).Code)
	}
	limited := serve(app, request("203.0.113.1"))
	assert.Equal(t, http.StatusTooManyRequests, limited.Code)
	assert.Equal(t, "1", limited.Header().Get("Retry-After"))
	assert.JSONEq(t, `{"error":"rate_limited","retry_after_seconds":1}`, limited.Body.String())
	assert.Equal(t, "DENY", limited.Header().Get("X-Frame-Options"))

	assert.Equal(t, http.StatusOK, serve(app, request("203.0.113.2")).Code)

	for i := 0; i < 10; i++ {
		health := serve(app, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		require.Equal(t, http.StatusOK, health.Code)
		assert.Equal(t, "ok", health.Body.String())
	}
}

func TestHandler_ProxiesAPIWithTrustedClientIP(t *testing.T) {
	t.Parallel()

	var realIP string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		realIP = r.Header.Get("X-Real-IP")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"sent"}`)
	}))
	t.Cleanup(backend.Close)

	app := newTestApp(t, testConfig(50), backend.URL)
	r := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(`{}`))
	r.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.1")
	r.Header.Set("X-Real-IP", "6.6.6.6")
	w := serve(app, r)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"status":"sent"}`, w.Body.String())
	assert.Equal(t, "198.51.100.7", realIP)
}

func TestServer_Settings(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, testConfig(50), "http://127.0.0.1:1")
	server := app.Server()
	assert.Equal(t, "127.0.0.1:0", server.Addr)
	assert.Equal(t, 5*time.Second, server.ReadHeaderTimeout)
	assert.Equal(t, 32<<10, server.MaxHeaderBytes)
}

func TestDist_EmbedsBuildFolder(t *testing.T) {
	t.Parallel()

	_, err := Dist().Open(".gitkeep")
	assert.NoError(t, err)
}
