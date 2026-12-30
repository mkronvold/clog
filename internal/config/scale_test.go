package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func isolateConfigDir(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("APPDATA", base)
	t.Setenv("LOCALAPPDATA", base)
	return base
}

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
	isolateConfigDir(t)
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
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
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

func TestConcurrentConfigUpdates(t *testing.T) {
	isolateConfigDir(t)
	if err := Save(Default()); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if _, err := Update(func(cfg *Config) { cfg.UIScale = 125 }); err != nil {
				t.Errorf("scale update: %v", err)
			}
		}()
		go func(i int) {
			defer wg.Done()
			if err := SaveWindow(WindowState{Width: 1100 + i, Height: 700, X: i, Y: 4}); err != nil {
				t.Errorf("window update: %v", err)
			}
		}(i)
	}
	wg.Wait()
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.UIScale != 125 {
		t.Fatalf("scale %d", got.UIScale)
	}
	if got.Window.Width < 1100 || got.Window.Height != 700 {
		t.Fatalf("window %+v", got.Window)
	}
}
