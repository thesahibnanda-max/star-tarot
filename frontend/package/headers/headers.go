package headers

import (
	"net/http"
	"strings"
)

const (
	pixelScriptOrigin = "https://connect.facebook.net"
	pixelBeaconOrigin = "https://www.facebook.com"
)

func ContentSecurityPolicy(pixelEnabled bool) string {
	scriptSrc := []string{"'self'"}
	imgSrc := []string{"'self'", "data:"}
	connectSrc := []string{"'self'"}
	if pixelEnabled {
		scriptSrc = append(scriptSrc, pixelScriptOrigin)
		imgSrc = append(imgSrc, pixelBeaconOrigin)
		connectSrc = append(connectSrc, pixelBeaconOrigin, pixelScriptOrigin)
	}

	directives := []string{
		"default-src 'self'",
		"script-src " + strings.Join(scriptSrc, " "),
		"style-src 'self' 'unsafe-inline'",
		"img-src " + strings.Join(imgSrc, " "),
		"font-src 'self'",
		"connect-src " + strings.Join(connectSrc, " "),
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}
	return strings.Join(directives, "; ")
}

func Secure(next http.Handler, pixelEnabled bool) http.Handler {
	csp := ContentSecurityPolicy(pixelEnabled)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", csp)
		header.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}
