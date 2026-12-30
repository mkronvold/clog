package api

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// loopbackHost reports whether host is a loopback name or address, with an optional port.
// This blocks DNS rebinding: a browser that resolved an attacker name to 127.0.0.1 still
// sends that attacker Host header.
func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Host, host) && loopbackHost(u.Host)
}

// guardMutation rejects cross-origin and non-JSON state changes.
// application/json forces a CORS preflight, which a simple HTML form cannot satisfy.
func guardMutation(w http.ResponseWriter, r *http.Request) bool {
	if !loopbackHost(r.Host) {
		http.Error(w, "invalid host", http.StatusForbidden)
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" && !sameOrigin(origin, r.Host) {
		http.Error(w, "cross-origin request blocked", http.StatusForbidden)
		return false
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if ct != "application/json" && !strings.HasPrefix(ct, "application/json;") {
		http.Error(w, "Content-Type must be application/json", http.StatusUnsupportedMediaType)
		return false
	}
	return true
}
