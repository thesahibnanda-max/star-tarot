package headers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestContentSecurityPolicy(t *testing.T) {
	t.Parallel()

	without := ContentSecurityPolicy(false)
	assert.Contains(t, without, "script-src 'self';")
	assert.Contains(t, without, "frame-ancestors 'none'")
	assert.Contains(t, without, "object-src 'none'")
	assert.NotContains(t, without, "facebook")

	with := ContentSecurityPolicy(true)
	assert.Contains(t, with, "script-src 'self' https://connect.facebook.net;")
	assert.Contains(t, with, "img-src 'self' data: https://www.facebook.com;")
	assert.Contains(t, with, "connect-src 'self' https://www.facebook.com https://connect.facebook.net;")
}

func TestSecure_SetsHeadersOnEveryResponse(t *testing.T) {
	t.Parallel()

	handler := Secure(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}), false)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, http.StatusTeapot, w.Code)
	assert.Equal(t, ContentSecurityPolicy(false), w.Header().Get("Content-Security-Policy"))
	assert.Equal(t, "max-age=63072000; includeSubDomains", w.Header().Get("Strict-Transport-Security"))
	assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", w.Header().Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", w.Header().Get("Referrer-Policy"))
	assert.Contains(t, w.Header().Get("Permissions-Policy"), "camera=()")
	assert.Equal(t, "same-origin", w.Header().Get("Cross-Origin-Opener-Policy"))
}
