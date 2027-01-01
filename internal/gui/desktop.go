//go:build !nogui

package gui

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/mkronvold/clog/build"
	"github.com/mkronvold/clog/internal/app"
	"github.com/mkronvold/clog/internal/clipboard"
	"github.com/mkronvold/clog/internal/config"
	"github.com/mkronvold/clog/internal/find"
	"github.com/mkronvold/clog/internal/metrics"
	"github.com/mkronvold/clog/internal/query"
	"github.com/mkronvold/clog/internal/update"
	"github.com/mkronvold/clog/internal/webui"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type Desktop struct {
	ctx context.Context
	app *app.App
}

func Run() error {
	a, err := app.Open()
	if err != nil {
		return err
	}
	d := &Desktop{app: a}
	assets, err := fs.Sub(webui.FS, "static")
	if err != nil {
		a.Close()
		return err
	}
	cfg := a.Cfg
	if cfg.Window.Width < 900 {
		cfg.Window.Width = 900
	}
	if cfg.Window.Height < 600 {
		cfg.Window.Height = 600
	}
	startState := options.Normal
	if cfg.Window.Maximised {
		startState = options.Maximised
	}
	err = wails.Run(&options.App{
		Title:            "Citizen Log",
		Width:            cfg.Window.Width,
		Height:           cfg.Window.Height,
		MinWidth:         900,
		MinHeight:        600,
		DisableResize:    false,
		Frameless:        true,
		AlwaysOnTop:      cfg.Window.Pinned,
		WindowStartState: startState,
		BackgroundColour: &options.RGBA{R: 14, G: 16, B: 20, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/" || r.URL.Path == "/index.html" {
						html, err := webui.IndexHTML(d.app.Cfg.UIScale)
						if err != nil {
							http.Error(w, err.Error(), 500)
							return
						}
						w.Header().Set("Content-Type", "text/html; charset=utf-8")
						_, _ = w.Write(html)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
		},
		OnStartup:     d.startup,
		OnBeforeClose: d.beforeClose,
		OnShutdown:    d.shutdown,
		Bind:          []interface{}{d},
		Windows: &windows.Options{
			WebviewIsTransparent:              false,
			WindowIsTranslucent:               false,
			DisableWindowIcon:                 false,
			DisableFramelessWindowDecorations: false,
		},
		Linux: &linux.Options{
			Icon:                build.AppIconPNG,
			ProgramName:         "clog",
			WebviewGpuPolicy:    linux.WebviewGpuPolicyOnDemand,
			WindowIsTranslucent: false,
		},
	})
	a.Close()
	return err
}

func (d *Desktop) startup(ctx context.Context) {
	d.ctx = ctx
	ws := d.app.Cfg.Window
	if ws.Width > 0 && ws.Height > 0 {
		runtime.WindowSetSize(ctx, ws.Width, ws.Height)
	}
	if ws.X != 0 || ws.Y != 0 {
		runtime.WindowSetPosition(ctx, ws.X, ws.Y)
	}
	runtime.WindowSetAlwaysOnTop(ctx, ws.Pinned)
	if ws.Maximised {
		runtime.WindowMaximise(ctx)
	}
	d.app.StartLive()
	d.app.StartUpdateWatch(func() {
		_ = update.Restart(os.Args[1:])
	})
	go d.persistLoop()
}

func (d *Desktop) persistLoop() {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for range t.C {
		if d.ctx == nil {
			return
		}
		d.saveWindow()
	}
}

func (d *Desktop) beforeClose(ctx context.Context) bool {
	d.saveWindow()
	return false
}

func (d *Desktop) shutdown(ctx context.Context) {
	d.saveWindow()
}

func (d *Desktop) saveWindow() {
	if d.ctx == nil {
		return
	}
	ws := d.app.Cfg.Window
	ws.Pinned = d.app.Cfg.Window.Pinned
	ws.Maximised = runtime.WindowIsMaximised(d.ctx)
	if !ws.Maximised && !runtime.WindowIsMinimised(d.ctx) {
		w, h := runtime.WindowGetSize(d.ctx)
		x, y := runtime.WindowGetPosition(d.ctx)
		if w > 0 && h > 0 {
			ws.Width, ws.Height = w, h
			ws.X, ws.Y = x, y
		}
	}
	d.app.Cfg.Window = ws
	_ = config.SaveWindow(ws)
}

func (d *Desktop) Overview() app.Overview { return d.app.Overview() }

func (d *Desktop) Status() app.Status { return d.app.Status() }

func (d *Desktop) Sessions(since, day, channel string) ([]interface{}, error) {
	list, err := d.app.Sessions(since, day, channel)
	if err != nil {
		return nil, err
	}
	out := make([]interface{}, len(list))
	for i := range list {
		out[i] = list[i]
	}
	return out, nil
}

func (d *Desktop) GetSessions(since, day, channel string) (any, error) {
	return d.app.Sessions(since, day, channel)
}

func (d *Desktop) GetTrades(day string) (any, error) {
	list, err := d.app.Sessions("", day, "")
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"by":             "session",
		"trades":         query.Trades(list),
		"pnl_by_day":     query.PnLByDay(list),
		"pnl_by_session": query.PnLBySession(list),
		"pnl_runs":       query.TradeRuns(list),
	}, nil
}

func (d *Desktop) GetMissions(status string) (any, error) {
	list, err := d.app.Sessions("", "", "")
	if err != nil {
		return nil, err
	}
	rows := query.Missions(list, status)
	if picks, err := d.app.Store.ContractPicks(); err == nil {
		query.MarkMissionPicks(rows, picks)
	}
	if hidden, err := d.app.Store.HiddenIDs(); err == nil {
		query.MarkMissionHidden(rows, hidden)
	}
	return rows, nil
}

func (d *Desktop) SetHidden(key string, hidden bool) error {
	return d.app.Store.SetHidden(key, hidden)
}

func (d *Desktop) GetHistory() (any, error) {
	list, err := d.app.Sessions("", "", "")
	if err != nil {
		return nil, err
	}
	hidden, err := d.app.Store.HiddenIDs()
	if err != nil {
		return nil, err
	}
	return query.History(list, hidden, true), nil
}

func (d *Desktop) SetManualCost(missionID string, amount int64) error {
	return d.app.Store.SetManualCost(missionID, amount)
}

func (d *Desktop) ClearManualCost(missionID string) error {
	return d.app.Store.ClearManualCost(missionID)
}

func (d *Desktop) SetContractPnL(missionID, kind string, add bool) error {
	if add {
		return d.app.Store.AddContractPnL(missionID, kind)
	}
	return d.app.Store.RemoveContractPnL(missionID, kind)
}

func (d *Desktop) GetServers() (any, error) {
	list, err := d.app.Sessions("", "", "")
	if err != nil {
		return nil, err
	}
	servers := query.Servers(list)
	col, desc := d.app.Cfg.ServersSort, d.app.Cfg.ServersSortDesc
	if col == "" {
		col = "last"
		desc = true
	}
	query.SortServers(servers, col, desc)
	return map[string]any{
		"servers": servers,
		"regions": query.Regions(list),
		"sort":    col,
		"desc":    desc,
	}, nil
}

func (d *Desktop) SaveServersSort(column string, desc bool) error {
	d.app.Cfg.ServersSort = column
	d.app.Cfg.ServersSortDesc = desc
	return d.app.SaveConfig(d.app.Cfg)
}

func (d *Desktop) GetConfig() config.Config {
	cfg := d.app.Cfg
	return cfg
}

func (d *Desktop) SaveUIScale(scale int) (int, error) {
	saved, err := config.Update(func(cfg *config.Config) {
		cfg.UIScale = config.ClampUIScale(scale)
	})
	if err != nil {
		return d.app.Cfg.UIScale, err
	}
	d.app.Cfg.UIScale = saved.UIScale
	return saved.UIScale, nil
}

func (d *Desktop) SaveConfig(cfg config.Config) error {
	cfg.Window = d.app.Cfg.Window
	if cfg.UIScale == 0 {
		cfg.UIScale = d.app.Cfg.UIScale
	} else {
		cfg.UIScale = config.ClampUIScale(cfg.UIScale)
	}
	if cfg.TimeFormat == "" {
		cfg.TimeFormat = d.app.Cfg.TimeFormat
	}
	if cfg.ShowSeconds == nil {
		cfg.ShowSeconds = d.app.Cfg.ShowSeconds
	}
	if cfg.Listen == "" {
		cfg.Listen = d.app.Cfg.Listen
	}
	if cfg.TelemetryPassphrase == "" {
		cfg.TelemetryPassphrase = d.app.Cfg.TelemetryPassphrase
	}
	if cfg.ServersSort == "" {
		cfg.ServersSort = d.app.Cfg.ServersSort
		cfg.ServersSortDesc = d.app.Cfg.ServersSortDesc
	}
	return d.app.SaveConfig(cfg)
}

func (d *Desktop) FindInstalls() []find.Install { return find.Search() }

func (d *Desktop) CheckUpdate() (any, error) { return d.app.CheckUpdatesDebounced(), nil }

func (d *Desktop) UpdateState() any { return d.app.UpdateState() }

func (d *Desktop) CopyText(text string) error {
	return clipboard.CopyText(text)
}

func (d *Desktop) CopyImagePNG(b64 string) error {
	raw, err := decodeB64(b64)
	if err != nil {
		return err
	}
	return clipboard.CopyPNG(raw)
}

func (d *Desktop) SavePNG(b64, name string) (string, error) {
	raw, err := decodeB64(b64)
	if err != nil {
		return "", err
	}
	if d.ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	if name == "" {
		name = "citizen-log.png"
	}
	path, err := runtime.SaveFileDialog(d.ctx, runtime.SaveDialogOptions{
		Title:           "Save PNG",
		DefaultFilename: name,
		Filters: []runtime.FileFilter{
			{DisplayName: "PNG image", Pattern: "*.png"},
		},
	})
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func decodeB64(b64 string) ([]byte, error) {
	b64 = strings.TrimSpace(b64)
	if i := strings.Index(b64, ","); i >= 0 && strings.Contains(b64[:i], "base64") {
		b64 = b64[i+1:]
	}
	return base64.StdEncoding.DecodeString(b64)
}

func (d *Desktop) AppVersion() map[string]string {
	return map[string]string{"version": update.Current()}
}

func (d *Desktop) ApplyUpdate() error {
	if err := update.Apply(); err != nil {
		return err
	}
	return update.Restart(os.Args[1:])
}

func (d *Desktop) PassphraseStatus() any {
	found := d.app.PassphraseStatus()
	return map[string]any{"found": found.Found, "source": found.Source}
}

func (d *Desktop) RefreshSizes() {
	metrics.RefreshSizes(d.app.Cfg.GameDir, d.app.Cfg.ShaderCacheDir)
}

func (d *Desktop) ValidateDir(path string) (find.Install, error) {
	return find.Resolve(path)
}

func (d *Desktop) BrowseGameDir() (string, error) {
	return d.browse("Select Star Citizen channel folder")
}

func (d *Desktop) BrowseShaderDir() (string, error) {
	return d.browse("Select shader cache folder")
}

func (d *Desktop) browse(title string) (string, error) {
	if d.ctx == nil {
		return "", fmt.Errorf("window not ready")
	}
	dir, err := runtime.OpenDirectoryDialog(d.ctx, runtime.OpenDialogOptions{
		Title:                title,
		DefaultDirectory:     d.app.Cfg.GameDir,
		CanCreateDirectories: false,
	})
	if err != nil {
		return "", err
	}
	if dir == "" {
		return "", nil
	}
	if real, err := find.RealPath(dir); err == nil {
		return real, nil
	}
	return dir, nil
}

func (d *Desktop) Import(path string) (int, error) { return d.app.Import(path) }

func (d *Desktop) TogglePin() bool {
	pinned := !d.app.Cfg.Window.Pinned
	d.app.Cfg.Window.Pinned = pinned
	if d.ctx != nil {
		runtime.WindowSetAlwaysOnTop(d.ctx, pinned)
	}
	d.saveWindow()
	return pinned
}

func (d *Desktop) IsPinned() bool { return d.app.Cfg.Window.Pinned }

func (d *Desktop) Minimise() {
	if d.ctx != nil {
		runtime.WindowMinimise(d.ctx)
	}
}

func (d *Desktop) ToggleMaximise() bool {
	if d.ctx == nil {
		return false
	}
	runtime.WindowToggleMaximise(d.ctx)
	d.saveWindow()
	return runtime.WindowIsMaximised(d.ctx)
}

func (d *Desktop) IsMaximised() bool {
	if d.ctx == nil {
		return false
	}
	return runtime.WindowIsMaximised(d.ctx)
}

func (d *Desktop) CloseWindow() {
	d.saveWindow()
	if d.ctx != nil {
		runtime.Quit(d.ctx)
	}
}

func (d *Desktop) IsNative() bool { return true }
