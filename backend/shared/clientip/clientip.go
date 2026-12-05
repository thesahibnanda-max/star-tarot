package clientip

import (
	"net"
	"net/http"
	"strings"
)

const RealIPHeader = "X-Real-IP"

func FromProxy(r *http.Request) string {
	remote := remoteHost(r)
	if !isLoopback(remote) {
		return remote
	}
	if forwarded := parseIP(r.Header.Get(RealIPHeader)); forwarded != "" {
		return forwarded
	}
	return remote
}

func FromTrustedHeaders(r *http.Request, headers []string) string {
	for _, header := range headers {
		value := r.Header.Get(header)
		if value == "" {
			continue
		}
		if strings.EqualFold(header, "X-Forwarded-For") {
			value, _, _ = strings.Cut(value, ",")
		}
		if ip := parseIP(value); ip != "" {
			return ip
		}
	}
	return remoteHost(r)
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := parseIP(host); ip != "" {
		return ip
	}
	return host
}

func parseIP(value string) string {
	ip := net.ParseIP(strings.TrimSpace(value))
	if ip == nil {
		return ""
	}
	return ip.String()
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
