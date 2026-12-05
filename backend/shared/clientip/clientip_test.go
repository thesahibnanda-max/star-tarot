package clientip

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

var renderHeaders = []string{"CF-Connecting-IP", "True-Client-IP", "X-Forwarded-For"}

func TestFromProxy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		remoteAddr string
		realIP     string
		want       string
	}{
		{"loopback proxy forwards real ip", "127.0.0.1:51000", "203.0.113.7", "203.0.113.7"},
		{"ipv6 loopback proxy", "[::1]:51000", "2001:db8::1", "2001:db8::1"},
		{"loopback without header", "127.0.0.1:51000", "", "127.0.0.1"},
		{"loopback with garbage header", "127.0.0.1:51000", "not-an-ip", "127.0.0.1"},
		{"non-loopback caller cannot spoof", "198.51.100.9:40000", "203.0.113.7", "198.51.100.9"},
		{"remote addr without port", "198.51.100.9", "", "198.51.100.9"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest("POST", "/api/contact", nil)
			r.RemoteAddr = tc.remoteAddr
			if tc.realIP != "" {
				r.Header.Set(RealIPHeader, tc.realIP)
			}
			assert.Equal(t, tc.want, FromProxy(r))
		})
	}
}

func TestFromTrustedHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{"cloudflare header first", map[string]string{"CF-Connecting-IP": "203.0.113.1", "X-Forwarded-For": "198.51.100.1"}, "203.0.113.1"},
		{"true client ip next", map[string]string{"True-Client-IP": "203.0.113.2", "X-Forwarded-For": "198.51.100.1"}, "203.0.113.2"},
		{"first forwarded-for entry", map[string]string{"X-Forwarded-For": "203.0.113.3, 10.0.0.1, 10.0.0.2"}, "203.0.113.3"},
		{"invalid header skipped", map[string]string{"CF-Connecting-IP": "garbage", "X-Forwarded-For": "203.0.113.4"}, "203.0.113.4"},
		{"ipv6 normalised", map[string]string{"CF-Connecting-IP": "2001:DB8:0:0:0:0:0:1"}, "2001:db8::1"},
		{"falls back to remote addr", map[string]string{}, "192.0.2.10"},
		{"untrusted header ignored", map[string]string{"X-Client-IP": "203.0.113.99"}, "192.0.2.10"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = "192.0.2.10:443"
			for key, value := range tc.headers {
				r.Header.Set(key, value)
			}
			assert.Equal(t, tc.want, FromTrustedHeaders(r, renderHeaders))
		})
	}
}

func TestFromTrustedHeaders_UnparseableRemoteAddr(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "@unix"
	assert.Equal(t, "@unix", FromTrustedHeaders(r, nil))
}
