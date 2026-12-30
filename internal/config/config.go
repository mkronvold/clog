package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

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
	Window              WindowState `json:"window"`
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
	}
}

func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "sclog")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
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
	return filepath.Join(dir, "sclog.db"), nil
}

func Load() (Config, error) {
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
	return cfg, nil
}

func Save(cfg Config) error {
	path, err := Path()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func SaveWindow(ws WindowState) error {
	cfg, err := Load()
	if err != nil {
		return err
	}
	cfg.Window = ws
	return Save(cfg)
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
