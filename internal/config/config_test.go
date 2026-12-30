package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateFromSclog(t *testing.T) {
	base := t.TempDir()
	old := filepath.Join(base, "sclog")
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "config.json"), []byte(`{"game_dir":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "sclog.db"), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(base, "clog")
	if err := migrateFromSclog(base, dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "config.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "clog.db")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(old, "sclog.db")); err != nil {
		t.Fatal("old dir should remain")
	}
}
