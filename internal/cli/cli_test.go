package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/update"
)

func TestMain(m *testing.M) {
	if loc, err := time.LoadLocation("America/Chicago"); err == nil {
		time.Local = loc
	}
	os.Exit(m.Run())
}

func TestImportAndSessionsJSON(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("HOME", cfg)
	t.Setenv("APPDATA", cfg)
	t.Setenv("LOCALAPPDATA", cfg)
	logs, err := filepath.Abs(filepath.Join("..", "..", "testdata", "logs"))
	if err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"import", logs}); code != ExitOK {
		t.Fatalf("import exit %d", code)
	}
	if code := Run([]string{"sessions", "--json"}); code != ExitOK {
		t.Fatalf("sessions exit %d", code)
	}
	if code := Run([]string{"trades", "--day", "2026-12-29", "--by", "trade-hour", "--json"}); code != ExitOK {
		t.Fatalf("trades exit %d", code)
	}
	if code := Run([]string{"trades", "--day", "2026-12-29", "--by", "trade", "--csv"}); code != ExitOK {
		t.Fatalf("trades csv exit %d", code)
	}
	if code := Run([]string{"trades", "--by", "session-hour"}); code != ExitOK {
		t.Fatalf("session-hour alias exit %d", code)
	}
	if code := Run([]string{"trades", "--group", "Food", "--json"}); code != ExitOK {
		t.Fatalf("trades group exit %d", code)
	}
	if code := Run([]string{"split", "--profit", "1000", "--ways", "2", "--fee", "--json"}); code != ExitOK {
		t.Fatalf("split exit %d", code)
	}
	if code := Run([]string{"--version"}); code != ExitOK {
		t.Fatalf("version exit %d", code)
	}
	if code := Run([]string{"config", "set", "ui_scale", "125"}); code != ExitOK {
		t.Fatalf("config set exit %d", code)
	}
	got, code := captureStdout(t, func() int {
		return Run([]string{"config", "get", "ui_scale"})
	})
	if code != ExitOK || strings.TrimSpace(got) != "125" {
		t.Fatalf("config get %q exit %d", got, code)
	}
	if code := Run([]string{"config", "set", "ui_scale", "12"}); code != ExitOK {
		t.Fatalf("config clamp exit %d", code)
	}
	got, code = captureStdout(t, func() int {
		return Run([]string{"config", "get", "ui_scale"})
	})
	if code != ExitOK || strings.TrimSpace(got) != "50" {
		t.Fatalf("clamped config get %q exit %d", got, code)
	}
	if _, err := os.Stat(filepath.Join(cfg, "clog", "clog.db")); err != nil {
		t.Fatal(err)
	}
}

func TestTradesGroupCSV(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("HOME", cfg)
	t.Setenv("APPDATA", cfg)
	t.Setenv("LOCALAPPDATA", cfg)
	logs, err := filepath.Abs(filepath.Join("..", "..", "testdata", "logs"))
	if err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{"import", logs}); code != ExitOK {
		t.Fatalf("import exit %d", code)
	}

	out, code := captureStdout(t, func() int {
		return Run([]string{"trades", "--group", "Food", "--csv"})
	})
	if code != ExitOK {
		t.Fatalf("group csv exit %d", code)
	}
	if !strings.Contains(out, "Fresh Food") {
		t.Fatalf("group csv missing Fresh Food:\n%s", out)
	}
	if strings.Contains(out, "Bioplastic") || strings.Contains(out, "Medical Supplies") {
		t.Fatalf("group csv included commodities outside Food:\n%s", out)
	}
	if !strings.Contains(out, ",total,") {
		t.Fatalf("group csv missing subtotal:\n%s", out)
	}

	if code := Run([]string{"trades", "--group", "Food +", "--csv"}); code != ExitUsage {
		t.Fatalf("invalid group csv exit %d, want %d", code, ExitUsage)
	}
}

func TestStatusJSONIncludesUpdateCheck(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("HOME", cfg)
	t.Setenv("APPDATA", cfg)
	t.Setenv("LOCALAPPDATA", cfg)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.9.9","name":"v9.9.9","html_url":"http://example","assets":[]}`))
	}))
	defer srv.Close()
	defer update.SetReleaseURLForTest(srv.URL)()

	got, code := captureStdout(t, func() int {
		return Run([]string{"status", "--json"})
	})
	if code != ExitOK {
		t.Fatalf("status exit %d %s", code, got)
	}
	var st struct {
		UpdateAvailable bool   `json:"update_available"`
		LatestVersion   string `json:"latest_version"`
	}
	if err := json.Unmarshal([]byte(got), &st); err != nil {
		t.Fatal(err)
	}
	if !st.UpdateAvailable || st.LatestVersion != "9.9.9" {
		t.Fatalf("status json missed update: %s", got)
	}
}

func captureStdout(t *testing.T, fn func() int) (string, int) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	code := fn()
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	return buf.String(), code
}
