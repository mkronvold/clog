package update

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckNoReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()
	prev := releasesLatestURL
	releasesLatestURL = srv.URL
	defer func() { releasesLatestURL = prev }()

	res, err := Check()
	if err != nil {
		t.Fatalf("404 should not be an error: %v", err)
	}
	if !res.NoRelease {
		t.Fatalf("expected no_release, got %+v", res)
	}
	if res.Available {
		t.Fatal("no release should not be available")
	}
}

func TestCheckNetworkError(t *testing.T) {
	prev := releasesLatestURL
	releasesLatestURL = "http://127.0.0.1:1"
	defer func() { releasesLatestURL = prev }()

	_, err := Check()
	if err == nil {
		t.Fatal("expected network error")
	}
}

func TestApplyRejectsConcurrentCall(t *testing.T) {
	if !applyMu.TryLock() {
		t.Fatal("mutex should be free")
	}
	defer applyMu.Unlock()
	err := Apply()
	if !errors.Is(err, ErrUpdateInProgress) {
		t.Fatalf("got %v", err)
	}
}

func TestCheckUpToDateAndAvailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v9.9.9",
			"html_url": "https://example.invalid/release",
			"assets":   []any{},
		})
	}))
	defer srv.Close()
	prev := releasesLatestURL
	releasesLatestURL = srv.URL
	defer func() { releasesLatestURL = prev }()

	res, err := Check()
	if err != nil {
		t.Fatal(err)
	}
	if res.NoRelease {
		t.Fatal("published release should not set no_release")
	}
	if res.Latest != "9.9.9" {
		t.Fatalf("latest %s", res.Latest)
	}
	if !res.Available {
		t.Fatal("dev/current should see 9.9.9 as available")
	}
}
