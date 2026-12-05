package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend"
	"github.com/thesahibnanda-max/star-tarot/frontend"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func setSecrets(t *testing.T) {
	t.Helper()
	t.Setenv("OWNER_EMAIL", "owner@example.com")
	t.Setenv("SMTP_SENDER_1_EMAIL", "first@gmail.com")
	t.Setenv("SMTP_SENDER_1_USERNAME", "first@gmail.com")
	t.Setenv("SMTP_SENDER_1_PASSWORD", "abcd efgh ijkl mnop")
	t.Setenv("SMTP_SENDER_2_EMAIL", "second@gmail.com")
	t.Setenv("SMTP_SENDER_2_USERNAME", "second@gmail.com")
	t.Setenv("SMTP_SENDER_2_PASSWORD", "qrst uvwx yzab cdef")
	t.Setenv("MONGO_URI", "mongodb://127.0.0.1:1")
	t.Setenv("REDIS_URL", "redis://127.0.0.1:1")
	t.Setenv("PORT", "0")
}

func TestLoadDotEnv(t *testing.T) {
	t.Setenv("STAR_TAROT_KEEP", "from-environment")
	t.Cleanup(func() { _ = os.Unsetenv("STAR_TAROT_ADDED") })

	path := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(path, []byte("STAR_TAROT_KEEP=from-file\nSTAR_TAROT_ADDED=added\n"), 0o600))

	require.NoError(t, loadDotEnv(path))
	assert.Equal(t, "from-environment", os.Getenv("STAR_TAROT_KEEP"), "real env vars win over .env")
	assert.Equal(t, "added", os.Getenv("STAR_TAROT_ADDED"))

	assert.NoError(t, loadDotEnv(filepath.Join(t.TempDir(), "missing.env")))

	broken := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(broken, []byte("NOT VALID LINE WITHOUT EQUALS\n"), 0o600))
	assert.ErrorContains(t, loadDotEnv(broken), "load ")
}

func TestRun_FailsFastOnMissingSecrets(t *testing.T) {
	t.Setenv("OWNER_EMAIL", "owner@example.com")

	err := run(context.Background(), discardLogger(), filepath.Join(t.TempDir(), "none.env"))
	assert.ErrorContains(t, err, "missing environment variables: MONGO_URI, REDIS_URL, SMTP_SENDER_1_EMAIL, SMTP_SENDER_1_PASSWORD, SMTP_SENDER_1_USERNAME, SMTP_SENDER_2_EMAIL, SMTP_SENDER_2_PASSWORD, SMTP_SENDER_2_USERNAME")
}

func TestRun_FailsOnBrokenDotEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	require.NoError(t, os.WriteFile(path, []byte("BROKEN LINE\n"), 0o600))
	assert.ErrorContains(t, run(context.Background(), discardLogger(), path), "load ")
}

func TestListen_ReleasesBackendPortWhenFrontendFails(t *testing.T) {
	t.Parallel()

	busy, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = busy.Close() })

	probe, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	backendAddr := probe.Addr().String()
	require.NoError(t, probe.Close())

	_, err = listen(&http.Server{Addr: backendAddr}, &http.Server{Addr: busy.Addr().String()})
	require.ErrorContains(t, err, "frontend listen")

	again, err := net.Listen("tcp", backendAddr)
	require.NoError(t, err, "backend listener must be closed on failure")
	require.NoError(t, again.Close())

	_, err = listen(&http.Server{Addr: busy.Addr().String()}, &http.Server{Addr: "127.0.0.1:0"})
	assert.ErrorContains(t, err, "backend listen")
}

func TestServe_EndToEndThroughBothServers(t *testing.T) {
	setSecrets(t)

	backendConfig, err := backend.LoadConfig()
	require.NoError(t, err)
	backendConfig.ListenAddr = "127.0.0.1:0"
	backendApp, err := backend.New(backendConfig, discardLogger())
	require.NoError(t, err)
	backendListener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	frontendConfig, err := frontend.LoadConfig()
	require.NoError(t, err)
	frontendApp, err := frontend.New(frontendConfig, frontend.Deps{
		Dist:       fstest.MapFS{"index.html": {Data: []byte("<title>Star Tarot</title>")}},
		BackendURL: &url.URL{Scheme: "http", Host: backendListener.Addr().String()},
		Logger:     discardLogger(),
	})
	require.NoError(t, err)
	frontendListener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, discardLogger(), []server{
			{name: "frontend", http: frontendApp.Server(), listener: frontendListener},
			{name: "backend", http: backendApp.Server(), listener: backendListener},
		}, backendApp)
	}()

	base := "http://" + frontendListener.Addr().String()
	client := &http.Client{Timeout: 5 * time.Second}

	require.Eventually(t, func() bool {
		resp, err := client.Get(base + "/healthz")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 5*time.Second, 20*time.Millisecond)

	page, err := client.Get(base + "/")
	require.NoError(t, err)
	body, _ := io.ReadAll(page.Body)
	_ = page.Body.Close()
	assert.Equal(t, http.StatusOK, page.StatusCode)
	assert.Contains(t, string(body), "Star Tarot")
	assert.NotEmpty(t, page.Header.Get("Content-Security-Policy"))

	health, err := client.Get(base + "/api/healthz")
	require.NoError(t, err)
	_ = health.Body.Close()
	assert.Equal(t, http.StatusNoContent, health.StatusCode, "api requests reach the backend through the proxy")

	crossSite, err := http.NewRequest(http.MethodPost, base+"/api/contact", strings.NewReader(`{}`))
	require.NoError(t, err)
	crossSite.Header.Set("Content-Type", "application/json")
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := client.Do(crossSite)
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	sameSite, err := http.NewRequest(http.MethodPost, base+"/api/contact", strings.NewReader(`{"package_id":"nope","email":"x","elapsed_ms":9000}`))
	require.NoError(t, err)
	sameSite.Header.Set("Content-Type", "application/json")
	sameSite.Header.Set("Sec-Fetch-Site", "same-origin")
	resp, err = client.Do(sameSite)
	require.NoError(t, err)
	invalid, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, string(invalid), `"invalid_request"`)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "servers did not shut down")
	}

	_, err = client.Get(base + "/healthz")
	assert.Error(t, err, "frontend must stop accepting connections after shutdown")
}

func TestServe_ReturnsServeErrors(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())

	err = serve(context.Background(), discardLogger(), []server{{name: "frontend", http: &http.Server{}, listener: listener}}, nil)
	assert.ErrorContains(t, err, "frontend:")
}
