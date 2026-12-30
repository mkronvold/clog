package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceExecutableDoesNotExit(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "clog-test-bin")
	tmp := filepath.Join(dir, "clog-test-bin.new")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmp, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(exe, tmp); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("replaced contents %q", got)
	}
}
