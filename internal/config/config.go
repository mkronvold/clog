package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

var configMu sync.Mutex

type WindowState struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	Maximised bool `json:"maximised"`
	Pinned    bool `json:"pinned"`
}

type Config struct {
	GameDir             string      `json:"game_dir"`
	ShaderCacheDir      string      `json:"shader_cache_dir"`
	Channel             string      `json:"channel"`
	Listen              string      `json:"listen"`
	TelemetryPassphrase string      `json:"telemetry_passphrase,omitempty"`
	TelemetryAddr       string      `json:"telemetry_addr"`
	AutoUpdate          bool        `json:"auto_update"`
	LastUpdateCheck     string      `json:"last_update_check,omitempty"`
	Window              WindowState `json:"window"`
	ServersSort         string      `json:"servers_sort,omitempty"`
	ServersSortDesc     bool        `json:"servers_sort_desc,omitempty"`
	UIScale             int         `json:"ui_scale,omitempty"`
	TimeFormat          string      `json:"time_format,omitempty"`
	ShowSeconds         *bool       `json:"show_seconds,omitempty"`
}

func BoolPtr(v bool) *bool { return &v }

func (c Config) SecondsVisible() bool {
	return c.ShowSeconds == nil || *c.ShowSeconds
}

func (c Config) Hour12() bool {
	return c.TimeFormat == "12h"
}

const (
	DefaultUIScale = 100
	MinUIScale     = 50
	MaxUIScale     = 200
	UIScaleStep    = 5
)

// ClampUIScale keeps a UI scale inside 50–200 and snaps it to a 5% step.
// A missing or zero value becomes the 100% default.
func ClampUIScale(n int) int {
	if n == 0 {
		return DefaultUIScale
	}
	if n < MinUIScale {
		n = MinUIScale
	}
	if n > MaxUIScale {
		n = MaxUIScale
	}
	n = ((n + UIScaleStep/2) / UIScaleStep) * UIScaleStep
	if n < MinUIScale {
		return MinUIScale
	}
	if n > MaxUIScale {
		return MaxUIScale
	}
	return n
}

func Default() Config {
	return Config{
		Channel:       "LIVE",
		Listen:        "127.0.0.1:8787",
		TelemetryAddr: "127.0.0.1:2942",
		Window: WindowState{
			Width:  1280,
			Height: 800,
		},
		UIScale:     DefaultUIScale,
		TimeFormat:  "24h",
		ShowSeconds: BoolPtr(true),
	}
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "clog")
	if err := migrateFromSclog(base, dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// migrateFromSclog copies an existing sclog config/data directory into clog
// when the new directory does not exist yet. The old directory is left in place.
func migrateFromSclog(base, dest string) error {
	if st, err := os.Stat(dest); err == nil && st.IsDir() {
		return nil
	}
	src := filepath.Join(base, "sclog")
	st, err := os.Stat(src)
	if err != nil || !st.IsDir() {
		return nil
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		from := filepath.Join(src, e.Name())
		name := e.Name()
		if name == "sclog.db" {
			name = "clog.db"
		}
		to := filepath.Join(dest, name)
		if e.IsDir() {
			if err := copyDir(from, to); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = out.ReadFrom(in)
	return err
}

func copyDir(src, dest string) error {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		from := filepath.Join(src, e.Name())
		to := filepath.Join(dest, e.Name())
		if e.IsDir() {
			if err := copyDir(from, to); err != nil {
				return err
			}
			continue
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
	}
	return nil
}

func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func DBPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "clog.db"), nil
}

func Load() (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()
	return loadLocked()
}

func loadLocked() (Config, error) {
	cfg := Default()
	path, err := Path()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	normalize(&cfg)
	return cfg, nil
}

func normalize(cfg *Config) {
	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:8787"
	}
	if cfg.TelemetryAddr == "" {
		cfg.TelemetryAddr = "127.0.0.1:2942"
	}
	if cfg.Channel == "" {
		cfg.Channel = "LIVE"
	}
	if cfg.Window.Width <= 0 {
		cfg.Window.Width = 1280
	}
	if cfg.Window.Height <= 0 {
		cfg.Window.Height = 800
	}
	cfg.UIScale = ClampUIScale(cfg.UIScale)
	if cfg.TimeFormat != "12h" {
		cfg.TimeFormat = "24h"
	}
	if cfg.ShowSeconds == nil {
		cfg.ShowSeconds = BoolPtr(true)
	}
}

// Update reloads config, applies fn, and saves the result under one lock.
func Update(fn func(*Config)) (Config, error) {
	configMu.Lock()
	defer configMu.Unlock()
	cfg, err := loadLocked()
	if err != nil {
		return cfg, err
	}
	if fn != nil {
		fn(&cfg)
	}
	normalize(&cfg)
	if err := saveLocked(cfg); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func Save(cfg Config) error {
	_, err := Update(func(dst *Config) {
		*dst = cfg
	})
	return err
}

func saveLocked(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	return nil
}

func SaveWindow(ws WindowState) error {
	_, err := Update(func(cfg *Config) {
		cfg.Window = ws
	})
	return err
}

func DefaultShaderCache() string {
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "Star Citizen")
		}
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(home, ".wine", "drive_c", "users", os.Getenv("USER"), "AppData", "Local", "Star Citizen"),
		filepath.Join(home, ".wine", "drive_c", "users", os.Getenv("USER"), "Local Settings", "Application Data", "Star Citizen"),
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	return ""
}
