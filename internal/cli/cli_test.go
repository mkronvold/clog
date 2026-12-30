package cli

import (
	"os"
	"path/filepath"
	"testing"
)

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
	if code := Run([]string{"trades", "--day", "2026-12-29", "--json"}); code != ExitOK {
		t.Fatalf("trades exit %d", code)
	}
	if _, err := os.Stat(filepath.Join(cfg, "sclog", "sclog.db")); err != nil {
		t.Fatal(err)
	}
}
