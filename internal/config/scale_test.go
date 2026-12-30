package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClampUIScale(t *testing.T) {
	cases := map[int]int{
		0:   100,
		40:  50,
		50:  50,
		52:  50,
		53:  55,
		100: 100,
		125: 125,
		200: 200,
		240: 200,
	}
	for in, want := range cases {
		if got := ClampUIScale(in); got != want {
			t.Fatalf("ClampUIScale(%d)=%d want %d", in, got, want)
		}
	}
}

func TestUIScalePersists(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("HOME", base)
	cfg := Default()
	cfg.UIScale = 150
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.UIScale != 150 {
		t.Fatalf("ui scale %d", got.UIScale)
	}
	path := filepath.Join(base, "clog", "config.json")
	if err := os.WriteFile(path, []byte(`{"ui_scale":12}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.UIScale != 50 {
		t.Fatalf("clamped scale %d", got.UIScale)
	}
}
