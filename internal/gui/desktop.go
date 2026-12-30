//go:build !nogui

package gui

import (
	"context"
	"fmt"
	"io/fs"
	"time"

	"github.com/mkronvold/clog/internal/app"
	"github.com/mkronvold/clog/internal/config"
	"github.com/mkronvold/clog/internal/find"
	"github.com/mkronvold/clog/internal/metrics"
	"github.com/mkronvold/clog/internal/query"
	"github.com/mkronvold/clog/internal/update"
	"github.com/mkronvold/clog/internal/webui"
	"github.com/mkronvold/clog/build"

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
		Frameless:        true,
		AlwaysOnTop:      cfg.Window.Pinned,
		WindowStartState: startState,
		BackgroundColour: &options.RGBA{R: 14, G: 16, B: 20, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        d.startup,
		OnBeforeClose:    d.beforeClose,
		OnShutdown:       d.shutdown,
		Bind:             []interface{}{d},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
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
	return query.Missions(list, status), nil
}

func (d *Desktop) GetServers() (any, error) {
	list, err := d.app.Sessions("", "", "")
	if err != nil {
		return nil, err
	}
	return map[string]any{"servers": query.Servers(list), "regions": query.Regions(list)}, nil
}

func (d *Desktop) GetConfig() config.Config {
	cfg := d.app.Cfg
	return cfg
}

func (d *Desktop) SaveConfig(cfg config.Config) error {
	cfg.Window = d.app.Cfg.Window
	if cfg.Listen == "" {
		cfg.Listen = d.app.Cfg.Listen
	}
	if cfg.TelemetryPassphrase == "" {
		cfg.TelemetryPassphrase = d.app.Cfg.TelemetryPassphrase
	}
	return d.app.SaveConfig(cfg)
}

func (d *Desktop) FindInstalls() []find.Install { return find.Search() }

func (d *Desktop) CheckUpdate() (any, error) { return update.Check() }

func (d *Desktop) ApplyUpdate() error { return update.Apply() }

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
