package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoopbackHost(t *testing.T) {
	for _, h := range []string{"127.0.0.1:8787", "localhost:8787", "[::1]:8787", "127.0.0.1"} {
		if !loopbackHost(h) {
			t.Fatalf("expected loopback %s", h)
		}
	}
	for _, h := range []string{"evil.example:8787", "192.168.1.4:8787", "example.com"} {
		if loopbackHost(h) {
			t.Fatalf("expected reject %s", h)
		}
	}
}

func TestGuardMutation(t *testing.T) {
	cases := []struct {
		name   string
		host   string
		origin string
		ctype  string
		want   int
	}{
		{"form post", "127.0.0.1:8787", "", "application/x-www-form-urlencoded", http.StatusUnsupportedMediaType},
		{"missing type", "127.0.0.1:8787", "", "", http.StatusUnsupportedMediaType},
		{"cross origin", "127.0.0.1:8787", "http://evil.example", "application/json", http.StatusForbidden},
		{"rebind host", "evil.example:8787", "", "application/json", http.StatusForbidden},
		{"ok", "127.0.0.1:8787", "http://127.0.0.1:8787", "application/json", 0},
		{"ok charset", "localhost:8787", "", "application/json; charset=utf-8", 0},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/update/apply", strings.NewReader("{}"))
		req.Host = tc.host
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		if tc.ctype != "" {
			req.Header.Set("Content-Type", tc.ctype)
		}
		rec := httptest.NewRecorder()
		ok := guardMutation(rec, req)
		if tc.want == 0 {
			if !ok {
				t.Fatalf("%s: rejected %d %s", tc.name, rec.Code, rec.Body.String())
			}
			continue
		}
		if ok || rec.Code != tc.want {
			t.Fatalf("%s: ok=%v code=%d want %d", tc.name, ok, rec.Code, tc.want)
		}
	}
}
