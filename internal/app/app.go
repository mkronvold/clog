package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mkronvold/clog/internal/config"
	"github.com/mkronvold/clog/internal/find"
	"github.com/mkronvold/clog/internal/live"
	"github.com/mkronvold/clog/internal/metrics"
	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/query"
	"github.com/mkronvold/clog/internal/store"
	"github.com/mkronvold/clog/internal/telemetry"
	"github.com/mkronvold/clog/internal/update"
)

type App struct {
	mu     sync.Mutex
	Cfg    config.Config
	Store  *store.Store
	Watch  *live.Watcher
	Tele   *telemetry.Client
	Events chan parser.Event

	importMu   sync.Mutex
	importing  bool
	importProg store.ImportProgress

	fpsStop chan struct{}

	updates *update.Scheduler
}

type Status struct {
	GameRunning         bool               `json:"game_running"`
	CurrentShard        string             `json:"current_shard,omitempty"`
	CurrentShardDisplay string             `json:"current_shard_display,omitempty"`
	ShardName           *string            `json:"shard_name"`
	ShardNameSource     string             `json:"shard_name_source,omitempty"`
	SessionID           string             `json:"session_id,omitempty"`
	SessionPnL          query.PnLGroup     `json:"session_pnl"`
	GameDir             string             `json:"game_dir,omitempty"`
	Channel             string             `json:"channel,omitempty"`
	LastPlayed          string             `json:"last_played,omitempty"`
	LastPlayedLocal     string             `json:"last_played_local,omitempty"`
	Day                 string             `json:"day,omitempty"`
	Metrics             metrics.Snapshot   `json:"metrics"`
	Telemetry           telemetry.Snapshot `json:"telemetry"`
	ServerFPS           parser.FPSStats    `json:"server_fps,omitempty"`
	UpdateAvailable     bool               `json:"update_available"`
	LatestVersion       string             `json:"latest_version,omitempty"`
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
	MissionNet     *int64            `json:"mission_net"`
	MissionCost    int64             `json:"mission_cost"`
	MissionPayout  int64             `json:"mission_payout"`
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
	if dir, err := config.Dir(); err == nil {
		metrics.SetCacheFile(filepath.Join(dir, "size-cache.json"))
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
	a.autoPassphrase()
	a.Tele = telemetry.New(cfg.TelemetryAddr, a.Cfg.TelemetryPassphrase)
	a.Watch = &live.Watcher{GameDir: cfg.GameDir, Store: st, OnEvent: a.emit}
	metrics.RefreshSizes(a.Cfg.GameDir, a.Cfg.ShaderCacheDir)
	return a, nil
}

func (a *App) autoPassphrase() {
	if a.Cfg.GameDir == "" {
		return
	}
	found := telemetry.FindPassphrase(a.Cfg.GameDir)
	if found.Found && a.Cfg.TelemetryPassphrase == "" {
		a.Cfg.TelemetryPassphrase = found.Value
	}
}

func (a *App) PassphraseStatus() telemetry.FoundPassphrase {
	return telemetry.FindPassphrase(a.Cfg.GameDir)
}

func (a *App) Close() {
	if a.Watch != nil {
		a.Watch.Stop()
	}
	if a.Tele != nil {
		a.Tele.Stop()
	}
	a.stopFPS()
	a.stopUpdates()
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
		go func() { _, _ = live.ImportGameDir(a.Store, a.Cfg.GameDir) }()
		a.Watch.GameDir = a.Cfg.GameDir
		a.Watch.Start()
	}
	if a.Cfg.TelemetryPassphrase != "" {
		a.Tele.Start()
	}
	a.startFPS()
}

func (a *App) startFPS() {
	if a.fpsStop != nil {
		return
	}
	a.fpsStop = make(chan struct{})
	stop := a.fpsStop
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		n := 0
		lastUEC := ""
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				n++
				snap := a.Tele.Snapshot()
				sess, err := a.Store.LatestSession()
				if err != nil || sess == nil {
					continue
				}
				if at, key, ok := uecObservation(snap, lastUEC); ok {
					lastUEC = key
					_ = a.Store.RecordUEC(sess.ID, at, snap.UEC)
				}
				if n%8 != 0 {
					continue
				}
				if snap.ServerFPS <= 0 && snap.ShardName == "" && !snap.HasServer {
					continue
				}
				shard := snap.Shard
				if shard == "" && len(sess.Shards) > 0 {
					shard = sess.Shards[len(sess.Shards)-1].Shard
				}
				_ = a.Store.RecordTelemetry(sess.ID, shard, snap.ShardName, snap.ServerFPS, snap.ServerFrameMS, snap.ServerHitch, snap.HasServer)
			}
		}
	}()
}

// uecObservation returns the snapshot's own observation time the first time that
// frame is seen. A stalled stream keeps the same UpdatedAt, so it is not recorded again.
func uecObservation(snap telemetry.Snapshot, last string) (time.Time, string, bool) {
	if !snap.HasUEC || snap.UpdatedAt == "" || snap.UpdatedAt == last {
		return time.Time{}, last, false
	}
	at, err := time.Parse(time.RFC3339Nano, snap.UpdatedAt)
	if err != nil {
		at, err = time.Parse(time.RFC3339, snap.UpdatedAt)
	}
	if err != nil {
		return time.Time{}, last, false
	}
	return at.UTC(), snap.UpdatedAt, true
}

func (a *App) stopFPS() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fpsStop != nil {
		close(a.fpsStop)
		a.fpsStop = nil
	}
}

// StartUpdateWatch checks GitHub Releases shortly after startup and every 20 minutes.
// It is for the GUI and long-running serve/watch processes.
func (a *App) StartUpdateWatch(restart func()) {
	a.mu.Lock()
	if a.updates != nil {
		a.mu.Unlock()
		return
	}
	sched := update.NewScheduler(func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.Cfg.AutoUpdate
	}, restart)
	a.updates = sched
	a.mu.Unlock()
	sched.Start()
}

func (a *App) UpdateState() update.State {
	a.mu.Lock()
	sched := a.updates
	a.mu.Unlock()
	if sched == nil {
		return update.State{Current: update.Current()}
	}
	return sched.Snapshot()
}

func (a *App) CheckUpdatesDebounced() update.State {
	a.mu.Lock()
	sched := a.updates
	a.mu.Unlock()
	if sched == nil {
		res, err := update.Check()
		st := update.State{Current: res.Current, Latest: res.Latest, Available: res.Available, NoRelease: res.NoRelease, Checked: err == nil}
		if err != nil {
			st.Failed = true
			st.Error = err.Error()
		}
		st.ShowPill = update.Notice(st.Available, a.Cfg.AutoUpdate) == "pill"
		return st
	}
	return sched.CheckDebounced()
}

func (a *App) stopUpdates() {
	a.mu.Lock()
	sched := a.updates
	a.updates = nil
	a.mu.Unlock()
	if sched != nil {
		sched.Stop()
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
	a.autoPassphrase()
	a.Watch.Stop()
	a.Tele.Stop()
	a.stopFPS()
	a.Tele = telemetry.New(cfg.TelemetryAddr, a.Cfg.TelemetryPassphrase)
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
	if _, err := config.Update(func(dst *config.Config) {
		window := dst.Window
		*dst = cfg
		dst.Window = window
	}); err != nil {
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
		if _, err := find.Validate(path); err == nil {
			return live.ImportGameDir(a.Store, path)
		}
		n, err := store.ImportPath(a.Store, path)
		if err != nil {
			return n, err
		}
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

func (a *App) ImportBackground(path string) {
	a.importMu.Lock()
	if a.importing {
		a.importMu.Unlock()
		return
	}
	a.importing = true
	a.importProg = store.ImportProgress{}
	a.importMu.Unlock()
	go func() {
		n, err := a.Import(path)
		a.importMu.Lock()
		a.importing = false
		if err != nil {
			a.importProg.Current = err.Error()
		} else {
			a.importProg.Done = n
			a.importProg.Current = "done"
		}
		a.importMu.Unlock()
	}()
}

func (a *App) ImportStatus() (bool, store.ImportProgress) {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	return a.importing, a.importProg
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
	list, err := a.Store.ListSessions(f)
	if err != nil {
		return nil, err
	}
	for i := range list {
		localizeSession(&list[i])
	}
	picks, err := a.Store.ContractPicks()
	if err != nil {
		return nil, err
	}
	return store.AttachContractPnL(list, picks), nil
}

func localizeSession(s *parser.Session) {
	s.StartedAt = parser.InLocal(s.StartedAt)
	s.EndedAt = parser.InLocal(s.EndedAt)
	for i := range s.Shards {
		s.Shards[i].JoinedAt = parser.InLocal(s.Shards[i].JoinedAt)
		s.Shards[i].LeftAt = parser.InLocal(s.Shards[i].LeftAt)
	}
	for i := range s.Disconnects {
		s.Disconnects[i].At = parser.InLocal(s.Disconnects[i].At)
	}
	for i := range s.Trades {
		s.Trades[i].At = parser.InLocal(s.Trades[i].At)
	}
	for i := range s.Missions {
		s.Missions[i].AcceptedAt = parser.InLocal(s.Missions[i].AcceptedAt)
		s.Missions[i].EndedAt = parser.InLocal(s.Missions[i].EndedAt)
	}
}

// WaitTelemetry waits briefly for the first telemetry connection result.
// With no passphrase, telemetry was never started, so there is nothing to wait for.
func (a *App) WaitTelemetry(timeout time.Duration) {
	if a.Tele == nil || strings.TrimSpace(a.Cfg.TelemetryPassphrase) == "" {
		return
	}
	a.Tele.WaitFirst(timeout)
}

func (a *App) Status() Status {
	st := Status{
		GameRunning: metrics.GameRunning(),
		GameDir:     a.Cfg.GameDir,
		Channel:     a.Cfg.Channel,
		Metrics:     metrics.Collect(a.Cfg.GameDir, a.Cfg.ShaderCacheDir),
		Telemetry:   a.Tele.Snapshot(),
	}
	if strings.TrimSpace(a.Cfg.TelemetryPassphrase) == "" {
		st.Telemetry.Status = "no passphrase"
		st.Telemetry.Connected = false
	}
	if sess, err := a.Store.LatestSession(); err == nil && sess != nil {
		st.SessionID = sess.ID
		st.LastPlayed = parser.JSONTime(sess.StartedAt)
		st.LastPlayedLocal = parser.FormatDisplay(sess.StartedAt, a.Cfg.Hour12(), a.Cfg.SecondsVisible())
		st.Day = parser.LocalDay(sess.StartedAt)
		if list, err := a.Sessions("", "", ""); err == nil {
			for i := range list {
				if list[i].ID == sess.ID {
					st.SessionPnL = query.SessionPnL(list[i])
					break
				}
			}
		} else {
			st.SessionPnL = query.SessionPnL(*sess)
		}
		st.ServerFPS = sess.ServerFPS
		if n := len(sess.Shards); n > 0 {
			st.CurrentShard = sess.Shards[n-1].Shard
			st.CurrentShardDisplay = parser.ShardDisplay(sess.Shards[n-1].Shard)
			st.ShardNameSource = "no api"
			if sess.Shards[n-1].ShardName != "" && sess.Shards[n-1].ShardNameSource == "telemetry" {
				name := sess.Shards[n-1].ShardName
				st.ShardName = &name
				st.ShardNameSource = "telemetry"
			}
			// Always take the current shard, even with zero samples, so a hop
			// from A to B cannot keep A's (or the session-wide) FPS. The live
			// telemetry fallback below then supplies B's reading.
			st.ServerFPS = sess.Shards[n-1].ServerFPS
		}
		if sess.Channel != "" {
			st.Channel = sess.Channel
		}
	}
	if st.ServerFPS.Samples == 0 {
		st.ServerFPS = parser.FPSStats{Source: "no api"}
		if st.Telemetry.ServerFPS > 0 {
			st.ServerFPS.Avg = st.Telemetry.ServerFPS
			st.ServerFPS.Min = st.Telemetry.ServerFPS
			st.ServerFPS.Max = st.Telemetry.ServerFPS
			st.ServerFPS.Samples = 1
			st.ServerFPS.Source = "telemetry"
		}
	}
	up := a.UpdateState()
	st.UpdateAvailable = up.Available
	st.LatestVersion = up.Latest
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
		ov.Perf.FPSAvg = 0
		ov.Perf.FPSMin = 0
		ov.Perf.FPSMax = 0
		ov.Perf.FPSSamples = 0
		var net int64
		known := false
		for _, m := range sess.Missions {
			if m.ContractCostAUEC != nil {
				ov.MissionCost += *m.ContractCostAUEC
			}
			if m.PayoutAUEC != nil {
				ov.MissionPayout += *m.PayoutAUEC
			}
			if m.NetAUEC != nil {
				net += *m.NetAUEC
				known = true
			}
		}
		if known {
			ov.MissionNet = &net
		}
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
			now := time.Now()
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
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid --since %q (use 7d, 24h, or YYYY-MM-DD)", s)
}
