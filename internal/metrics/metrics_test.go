package metrics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCollectDoesNotBlockOnLargeTree(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		dir := filepath.Join(root, "d", string(rune('a'+i%26)))
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "f.bin"), make([]byte, 1024), 0o644)
	}
	start := time.Now()
	_ = Collect(root, "")
	if time.Since(start) > 2*time.Second {
		t.Fatalf("Collect blocked for %s", time.Since(start))
	}
}
