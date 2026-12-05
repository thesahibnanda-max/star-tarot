package proxy

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func fixedIP(*http.Request) string {
	return "203.0.113.9"
}

func TestProxy_RewritesHeadersAndKeepsHostAndPath(t *testing.T) {
	t.Parallel()

	var seen *http.Request
	var seenBody string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Clone(r.Context())
		body, _ := io.ReadAll(r.Body)
		seenBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"status":"sent"}`)
	}))
	t.Cleanup(backend.Close)

	target, err := url.Parse(backend.URL)
	require.NoError(t, err)
	p := New(target, fixedIP, 5*time.Second, discardLogger())

	r := httptest.NewRequest(http.MethodPost, "https://startarot.example/api/contact?x=1", strings.NewReader(`{"a":1}`))
	r.Header.Set("X-Real-IP", "6.6.6.6")
	r.Header.Set("X-Forwarded-For", "6.6.6.6")
	r.Header.Set("X-Forwarded-Host", "evil.example")
	r.Header.Set("Forwarded", "for=6.6.6.6")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Origin", "https://startarot.example")
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)

	assert.Equal(t, http.StatusCreated, w.Code)
	assert.JSONEq(t, `{"status":"sent"}`, w.Body.String())

	require.NotNil(t, seen)
	assert.Equal(t, "/api/contact", seen.URL.Path)
	assert.Equal(t, "x=1", seen.URL.RawQuery)
	assert.Equal(t, "startarot.example", seen.Host)
	assert.Equal(t, "203.0.113.9", seen.Header.Get("X-Real-IP"))
	assert.Empty(t, seen.Header.Get("X-Forwarded-For"))
	assert.Empty(t, seen.Header.Get("X-Forwarded-Host"))
	assert.Empty(t, seen.Header.Get("Forwarded"))
	assert.Equal(t, "same-origin", seen.Header.Get("Sec-Fetch-Site"))
	assert.Equal(t, "https://startarot.example", seen.Header.Get("Origin"))
	assert.Equal(t, `{"a":1}`, seenBody)
}

func TestProxy_BackendDownIs502JSON(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()
	require.NoError(t, listener.Close())

	p := New(&url.URL{Scheme: "http", Host: addr}, fixedIP, time.Second, discardLogger())
	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/contact", nil))

	assert.Equal(t, http.StatusBadGateway, w.Code)
	assert.JSONEq(t, `{"error":"upstream_unavailable"}`, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
}

func TestProxy_SlowBackendTimesOut(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		<-release
	}))
	t.Cleanup(func() { close(release); backend.Close() })

	target, err := url.Parse(backend.URL)
	require.NoError(t, err)
	p := New(target, fixedIP, 100*time.Millisecond, discardLogger())

	w := httptest.NewRecorder()
	p.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/contact", nil))
	assert.Equal(t, http.StatusBadGateway, w.Code)
}
