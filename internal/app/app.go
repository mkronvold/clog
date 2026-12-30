package app

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"sclog/internal/config"
	"sclog/internal/find"
	"sclog/internal/live"
	"sclog/internal/metrics"
	"sclog/internal/parser"
	"sclog/internal/query"
	"sclog/internal/store"
	"sclog/internal/telemetry"
)

type App struct {
	mu     sync.Mutex
	Cfg    config.Config
	Store  *store.Store
	Watch  *live.Watcher
	Tele   *telemetry.Client
	Events chan parser.Event
}

type Status struct {
	GameRunning     bool               `json:"game_running"`
	CurrentShard    string             `json:"current_shard,omitempty"`
	SessionID       string             `json:"session_id,omitempty"`
	SessionPnL      query.PnLGroup     `json:"session_pnl"`
	GameDir         string             `json:"game_dir,omitempty"`
	Channel         string             `json:"channel,omitempty"`
	LastPlayed      string             `json:"last_played,omitempty"`
	LastPlayedLocal string             `json:"last_played_local,omitempty"`
	Metrics         metrics.Snapshot   `json:"metrics"`
	Telemetry       telemetry.Snapshot `json:"telemetry"`
}

type Overview struct {
	Status
	System         parser.SystemInfo `json:"system"`
	Perf           parser.PerfInfo   `json:"perf"`
	Build          string            `json:"build,omitempty"`
	Version        string            `json:"version,omitempty"`
	Branch         string            `json:"branch,omitempty"`
	ChannelSizeGB  float64           `json:"channel_size_gb"`
	ShaderCacheGB  float64           `json:"shader_cache_gb"`
	DiskFreeGB     float64           `json:"disk_free_gb"`
	Screenshots    int               `json:"screenshots"`
	GameDir        string            `json:"game_dir"`
	ShaderCacheDir string            `json:"shader_cache_dir"`
}

func Open() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	db, err := config.DBPath()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(db)
	if err != nil {
		return nil, err
	}
	a := &App{
		Cfg:    cfg,
		Store:  st,
		Events: make(chan parser.Event, 64),
	}
	if cfg.ShaderCacheDir == "" {
		if cfg.GameDir != "" {
			cfg.ShaderCacheDir = find.DetectShaderCache(cfg.GameDir)
		}
		if cfg.ShaderCacheDir == "" {
			cfg.ShaderCacheDir = config.DefaultShaderCache()
		}
		a.Cfg = cfg
	}
	a.Tele = telemetry.New(cfg.TelemetryAddr, cfg.TelemetryPassphrase)
	a.Watch = &live.Watcher{GameDir: cfg.GameDir, Store: st, OnEvent: a.emit}
	return a, nil
}

func (a *App) Close() {
	if a.Watch != nil {
		a.Watch.Stop()
	}
	if a.Tele != nil {
		a.Tele.Stop()
	}
	if a.Store != nil {
		a.Store.Close()
	}
}

func (a *App) emit(ev parser.Event) {
	select {
	case a.Events <- ev:
	default:
	}
}

func (a *App) StartLive() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.Cfg.GameDir != "" {
		_, _ = live.ImportGameDir(a.Store, a.Cfg.GameDir)
		a.Watch.GameDir = a.Cfg.GameDir
		a.Watch.Start()
	}
	if a.Cfg.TelemetryPassphrase != "" {
		a.Tele.Start()
	}
}

func (a *App) ReloadConfig() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.Cfg = cfg
	a.mu.Unlock()
	a.Watch.Stop()
	a.Tele.Stop()
	a.Tele = telemetry.New(cfg.TelemetryAddr, cfg.TelemetryPassphrase)
	a.StartLive()
	return nil
}

func (a *App) SaveConfig(cfg config.Config) error {
	if cfg.GameDir != "" {
		inst, err := find.Resolve(cfg.GameDir)
		if err != nil {
			return fmt.Errorf("game folder must contain Game.log and/or logbackups: %w", err)
		}
		cfg.GameDir = inst.RealPath
		if cfg.Channel == "" {
			cfg.Channel = inst.Channel
		}
		if cfg.ShaderCacheDir == "" {
			cfg.ShaderCacheDir = find.DetectShaderCache(cfg.GameDir)
		}
	}
	if err := config.Save(cfg); err != nil {
		return err
	}
	return a.ReloadConfig()
}

func (a *App) Import(path string) (int, error) {
	if path == "" {
		path = a.Cfg.GameDir
	}
	if path == "" {
		return 0, fmt.Errorf("no import path and no game_dir configured")
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.IsDir() {
		// Channel folder or a dump of logs.
		if _, err := find.Validate(path); err == nil {
			return live.ImportGameDir(a.Store, path)
		}
		n, err := store.ImportPath(a.Store, path)
		if err != nil {
			return n, err
		}
		// Also pick up nested logbackups.
		_ = filepath.Walk(path, func(p string, info os.FileInfo, err error) error {
			if err != nil || info == nil || !info.IsDir() {
				return nil
			}
			if info.Name() == "logbackups" {
				c, _ := store.ImportPath(a.Store, p)
				n += c
				return filepath.SkipDir
			}
			return nil
		})
		return n, nil
	}
	return store.ImportPath(a.Store, path)
}

func (a *App) Sessions(since, day, channel string) ([]parser.Session, error) {
	f := store.SessionFilter{Day: day, Channel: channel}
	if since != "" {
		t, err := parseSince(since)
		if err != nil {
			return nil, err
		}
		f.Since = t
	}
	return a.Store.ListSessions(f)
}

func (a *App) Status() Status {
	st := Status{
		GameRunning: metrics.GameRunning(),
		GameDir:     a.Cfg.GameDir,
		Channel:     a.Cfg.Channel,
		Metrics:     metrics.Collect(a.Cfg.GameDir, a.Cfg.ShaderCacheDir),
		Telemetry:   a.Tele.Snapshot(),
	}
	if sess, err := a.Store.LatestSession(); err == nil && sess != nil {
		st.SessionID = sess.ID
		st.LastPlayed = sess.StartedAt.UTC().Format(time.RFC3339)
		st.LastPlayedLocal = parser.LocalTime(sess.StartedAt, sess.LocalOffset).Format("2006-01-02 15:04")
		st.SessionPnL = query.SessionPnL(*sess)
		if n := len(sess.Shards); n > 0 {
			st.CurrentShard = sess.Shards[n-1].Shard
		}
		if sess.Channel != "" {
			st.Channel = sess.Channel
		}
	}
	return st
}

func (a *App) Overview() Overview {
	st := a.Status()
	ov := Overview{
		Status:         st,
		ChannelSizeGB:  st.Metrics.ChannelSizeGB,
		ShaderCacheGB:  st.Metrics.ShaderCacheGB,
		DiskFreeGB:     st.Metrics.DiskFreeGB,
		Screenshots:    st.Metrics.Screenshots,
		GameDir:        a.Cfg.GameDir,
		ShaderCacheDir: a.Cfg.ShaderCacheDir,
	}
	if sess, err := a.Store.LatestSession(); err == nil && sess != nil {
		ov.System = sess.System
		ov.Perf = sess.Perf
		ov.Build = sess.Build
		ov.Version = parser.DisplayVersion(sess)
		ov.Branch = sess.Branch
	}
	return ov
}

func parseSince(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if len(s) >= 2 {
		unit := s[len(s)-1]
		num := s[:len(s)-1]
		var n int
		_, err := fmt.Sscanf(num, "%d", &n)
		if err == nil {
			now := time.Now().UTC()
			switch unit {
			case 'd':
				return now.Add(-time.Duration(n) * 24 * time.Hour), nil
			case 'h':
				return now.Add(-time.Duration(n) * time.Hour), nil
			case 'm':
				return now.Add(-time.Duration(n) * time.Minute), nil
			}
		}
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid --since %q (use 7d, 24h, or YYYY-MM-DD)", s)
}
