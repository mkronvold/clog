package find

import (
	"os"
	"path/filepath"
	"testing"
)

func TestJunctionDedupe(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "D", "Games", "Roberts Space Industries", "StarCitizen", "LIVE")
	if err := os.MkdirAll(filepath.Join(real, "logbackups"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "Game.log"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkParent := filepath.Join(root, "C")
	if err := os.MkdirAll(linkParent, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(linkParent, "Games")
	if err := os.Symlink(filepath.Join(root, "D", "Games"), link); err != nil {
		t.Fatal(err)
	}
	viaLink := filepath.Join(link, "Roberts Space Industries", "StarCitizen", "LIVE")
	got := dedupe([]string{viaLink, real})
	if len(got) != 1 {
		t.Fatalf("deduped %d: %+v", len(got), got)
	}
	resolved, err := RealPath(viaLink)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].RealPath != resolved {
		t.Fatalf("real path %s want %s", got[0].RealPath, resolved)
	}
}

func TestResolveParentFolder(t *testing.T) {
	root := t.TempDir()
	live := filepath.Join(root, "StarCitizen", "LIVE")
	if err := os.MkdirAll(filepath.Join(live, "logbackups"), 0o755); err != nil {
		t.Fatal(err)
	}
	inst, err := Resolve(filepath.Join(root, "StarCitizen"))
	if err != nil {
		t.Fatal(err)
	}
	if inst.Channel != "LIVE" {
		t.Fatalf("%+v", inst)
	}
}
