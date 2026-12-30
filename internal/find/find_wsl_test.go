package find

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFastCandidatesIncludeMntLayout(t *testing.T) {
	// driveRoots always considers /mnt/<letter> when present; this just
	// checks channelDirs on a fake Program Files layout.
	root := t.TempDir()
	live := filepath.Join(root, "Program Files", "Roberts Space Industries", "StarCitizen", "LIVE")
	if err := os.MkdirAll(filepath.Join(live, "logbackups"), 0o755); err != nil {
		t.Fatal(err)
	}
	got := channelDirs(filepath.Join(root, "Program Files", "Roberts Space Industries"))
	if len(got) == 0 {
		t.Fatal("expected LIVE channel")
	}
}
