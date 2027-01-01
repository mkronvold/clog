package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mkronvold/clog/internal/app"
	"github.com/mkronvold/clog/internal/update"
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

func TestUpdateCheckGETDoesNotInstall(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)
	var downloads int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "download") {
			downloads++
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","assets":[{"name":"clog-linux-amd64","browser_download_url":"` + "http://" + r.Host + `/download"}]}`))
	}))
	defer srv.Close()
	defer update.SetReleaseURLForTest(srv.URL)()

	a, err := app.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	cfg := a.Cfg
	cfg.AutoUpdate = true
	if err := a.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	a.StartUpdateWatch(func() { t.Error("GET check requested a restart") })

	req := httptest.NewRequest(http.MethodGet, "/api/update/check", nil)
	req.Host = "127.0.0.1:8787"
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	Handler(a).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("check status %d %s", rec.Code, rec.Body.String())
	}
	var st update.State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Available {
		t.Fatalf("expected available update: %s", rec.Body.String())
	}
	if downloads != 0 {
		t.Fatalf("GET check downloaded an update asset")
	}
}
