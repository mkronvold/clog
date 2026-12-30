package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
	if _, err := os.Stat(filepath.Join(cfg, "clog", "clog.db")); err != nil {
		t.Fatal(err)
	}
}
