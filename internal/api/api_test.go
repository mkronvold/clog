package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mkronvold/clog/internal/app"
)

func TestStateChangingEndpointsRejectCrossOriginForms(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)
	a, err := app.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	h := Handler(a)

	paths := []string{"/api/update/apply", "/api/config", "/api/ui-scale", "/api/import", "/api/servers/sort", "/api/contracts", "/api/missions/cost", "/api/hidden"}
	for _, path := range paths {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("update=1"))
		req.Host = "127.0.0.1:8787"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("%s form post: %d %s", path, rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
		req.Host = "127.0.0.1:8787"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://evil.example")
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s cross origin: %d %s", path, rec.Code, rec.Body.String())
		}

		req = httptest.NewRequest(http.MethodGet, "/api/status", nil)
		req.Host = "evil.example"
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("rebind host: %d", rec.Code)
		}
	}
}
