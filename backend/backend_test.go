package backend

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/mailer"
	"github.com/thesahibnanda-max/star-tarot/backend/shared/ratelimit"
	"github.com/thesahibnanda-max/star-tarot/backend/site/package/content"
)

type recordingSender struct {
	calls int
}

func (s *recordingSender) Send(_ context.Context, messages ...mailer.Message) []error {
	s.calls++
	return make([]error, len(messages))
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
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestLoadConfig_EmbeddedConfigWithSecrets(t *testing.T) {
	setSecrets(t)

	config, err := LoadConfig()
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:8081", config.ListenAddr)
	assert.Equal(t, "owner@example.com", config.Contact.OwnerEmail)
	assert.Equal(t, int64(32768), config.Contact.BodyLimitBytes)
	require.Len(t, config.SMTP.Senders, 2)
	assert.Equal(t, "first@gmail.com", config.SMTP.Senders[0].Email)
	assert.Equal(t, "abcd efgh ijkl mnop", config.SMTP.Senders[0].Password)
	assert.Equal(t, "second@gmail.com", config.SMTP.Senders[1].Username)
	assert.Equal(t, 587, config.SMTP.Senders[1].Port)
	assert.Equal(t, 20*time.Second, config.SMTP.Timeout)
	assert.Equal(t, 24*time.Hour, config.RateLimits.TTL)
	assert.Equal(t, ratelimit.Rule{Requests: 3, Per: time.Hour, Burst: 3}, config.RateLimits.Rules["contact_ip_sends"])
	assert.Equal(t, ratelimit.Rule{Requests: 150, Per: 24 * time.Hour, Burst: 150}, config.RateLimits.Rules["contact_global"])

	app, err := New(config, discardLogger())
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:8081", app.Server().Addr)
}

func TestLoadConfig_NamesEveryMissingSecret(t *testing.T) {
	t.Setenv("OWNER_EMAIL", "owner@example.com")

	_, err := LoadConfig()
	assert.EqualError(t, err, "backend config: missing environment variables: SMTP_SENDER_1_EMAIL, SMTP_SENDER_1_PASSWORD, SMTP_SENDER_1_USERNAME, SMTP_SENDER_2_EMAIL, SMTP_SENDER_2_PASSWORD, SMTP_SENDER_2_USERNAME")
}

func TestParseConfig_Rejections(t *testing.T) {
	setSecrets(t)

	tests := []struct {
		name    string
		replace [2]string
		want    string
	}{
		{"public listen address", [2]string{"listen_addr: 127.0.0.1:8081", "listen_addr: 0.0.0.0:8081"}, "must be a loopback address"},
		{"lan listen address", [2]string{"listen_addr: 127.0.0.1:8081", "listen_addr: 192.168.1.5:8081"}, "must be a loopback address"},
		{"hostname listen address", [2]string{"listen_addr: 127.0.0.1:8081", "listen_addr: example.com:8081"}, "must be a loopback address"},
		{"missing port", [2]string{"listen_addr: 127.0.0.1:8081", "listen_addr: 127.0.0.1"}, "listen_addr"},
		{"non-numeric port", [2]string{"listen_addr: 127.0.0.1:8081", "listen_addr: 127.0.0.1:http"}, "invalid port"},
		{"port out of range", [2]string{"listen_addr: 127.0.0.1:8081", "listen_addr: 127.0.0.1:70000"}, "invalid port"},
		{"unknown key", [2]string{"listen_addr: 127.0.0.1:8081", "listen_addr: 127.0.0.1:8081\nextra: true"}, "field extra not found"},
		{"misspelled nested key", [2]string{"from_name: Star Tarot", "fromname: Star Tarot"}, "field fromname not found"},
		{"bad smtp port", [2]string{"port: 587", "port: 0"}, "port"},
		{"same account twice", [2]string{"${SMTP_SENDER_2_EMAIL}", "${SMTP_SENDER_1_EMAIL}"}, "senders"},
		{"bad owner email", [2]string{"owner_email: ${OWNER_EMAIL}", "owner_email: nobody"}, "owner_email"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(embeddedConfig, tc.replace[0], tc.replace[1], 1)
			require.NotEqual(t, embeddedConfig, raw)
			_, err := ParseConfig(raw)
			assert.ErrorContains(t, err, tc.want)
		})
	}
}

func TestParseConfig_AcceptsLocalhostAndIPv6Loopback(t *testing.T) {
	setSecrets(t)

	for _, addr := range []string{"localhost:8081", "[::1]:8081", "127.0.0.1:0"} {
		raw := strings.Replace(embeddedConfig, "listen_addr: 127.0.0.1:8081", "listen_addr: \""+addr+"\"", 1)
		config, err := ParseConfig(raw)
		require.NoError(t, err, addr)
		assert.Equal(t, addr, config.ListenAddr)
	}
}

func TestNew_InvalidPieces(t *testing.T) {
	setSecrets(t)
	config, err := LoadConfig()
	require.NoError(t, err)

	broken := config
	broken.RateLimits.CacheSize = 0
	_, err = New(broken, discardLogger())
	assert.ErrorContains(t, err, "ratelimit:")

	broken = config
	broken.SMTP.Senders = nil
	_, err = New(broken, discardLogger())
	assert.ErrorContains(t, err, "mailer:")

	broken = config
	broken.Contact.OwnerEmail = ""
	_, err = New(broken, discardLogger())
	assert.ErrorContains(t, err, "contact:")
}

func newTestApp(t *testing.T) (*App, *recordingSender) {
	t.Helper()
	setSecrets(t)
	config, err := LoadConfig()
	require.NoError(t, err)
	site, err := content.Load()
	require.NoError(t, err)
	limiter, err := ratelimit.New(config.RateLimits)
	require.NoError(t, err)
	sender := &recordingSender{}
	app, err := newApp(config, site, limiter, sender, discardLogger())
	require.NoError(t, err)
	return app, sender
}

const contactBody = `{"package_id":"single","reading_type":"love","language":"english","questions":["Will we get back together?"],"email":"client@example.com","elapsed_ms":9000}`

func contactRequest(fetchSite string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(contactBody))
	r.Header.Set("Content-Type", "application/json")
	if fetchSite != "" {
		r.Header.Set("Sec-Fetch-Site", fetchSite)
	}
	return r
}

func TestRoutes(t *testing.T) {
	app, sender := newTestApp(t)

	serve := func(r *http.Request) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		app.Handler().ServeHTTP(w, r)
		return w
	}

	w := serve(contactRequest("same-origin"))
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, 1, sender.calls)

	w = serve(contactRequest("cross-site"))
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Equal(t, 1, sender.calls)

	w = serve(httptest.NewRequest(http.MethodGet, "/api/contact", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	assert.Equal(t, http.MethodPost, w.Header().Get("Allow"))
	assert.JSONEq(t, `{"error":"method_not_allowed"}`, w.Body.String())

	w = serve(httptest.NewRequest(http.MethodGet, "/api/healthz", nil))
	assert.Equal(t, http.StatusNoContent, w.Code)

	w = serve(httptest.NewRequest(http.MethodGet, "/api/nope", nil))
	assert.Equal(t, http.StatusNotFound, w.Code)
	assert.JSONEq(t, `{"error":"not_found"}`, w.Body.String())
}

func TestServer_Timeouts(t *testing.T) {
	app, _ := newTestApp(t)
	server := app.Server()
	assert.Equal(t, 5*time.Second, server.ReadHeaderTimeout)
	assert.Positive(t, server.ReadTimeout)
	assert.Positive(t, server.WriteTimeout)
	assert.Positive(t, server.IdleTimeout)
	assert.Equal(t, 16<<10, server.MaxHeaderBytes)
}
