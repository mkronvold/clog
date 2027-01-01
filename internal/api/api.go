package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mkronvold/clog/internal/app"
	"github.com/mkronvold/clog/internal/config"
	"github.com/mkronvold/clog/internal/find"
	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/query"
	"github.com/mkronvold/clog/internal/update"
	"github.com/mkronvold/clog/internal/webui"
)

var (
	restartOnce sync.Once
	restartCh   = make(chan struct{})
)

func requestRestart() {
	restartOnce.Do(func() { close(restartCh) })
}

// RequestRestart asks serve to re-exec after a verified update.
func RequestRestart() { requestRestart() }

func osArgs() []string {
	if len(os.Args) > 1 {
		return os.Args[1:]
	}
	return nil
}

func ListenAndServe(addr string, a *app.App) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return fmt.Errorf("serve binds to localhost only, got %q", addr)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: Handler(a)}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()
	select {
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	case <-restartCh:
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		return reexec()
	}
}

func Handler(a *app.App) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/overview", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.Overview())
	})
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.Status())
	})
	mux.HandleFunc("/api/sessions", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		list, err := a.Sessions(q.Get("since"), q.Get("day"), q.Get("channel"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, list)
	})
	mux.HandleFunc("/api/trades", func(w http.ResponseWriter, r *http.Request) {
		list, err := sessionsFromReq(a, r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		by := query.NormalizeBy(r.URL.Query().Get("by"))
		writeJSON(w, map[string]any{
			"by":             by,
			"trades":         query.Trades(list),
			"pnl_by_day":     query.PnLByDay(list),
			"pnl_by_session": query.PnLBySession(list),
			"pnl_runs":       query.TradeRuns(list),
			"view":           query.PnLView(list, by),
		})
	})
	mux.HandleFunc("/api/missions", func(w http.ResponseWriter, r *http.Request) {
		list, err := sessionsFromReq(a, r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		rows := query.Missions(list, r.URL.Query().Get("status"))
		if picks, err := a.Store.ContractPicks(); err == nil {
			query.MarkMissionPicks(rows, picks)
		}
		if hidden, err := a.Store.HiddenIDs(); err == nil {
			query.MarkMissionHidden(rows, hidden)
		}
		if col := r.URL.Query().Get("sort"); col != "" {
			query.SortMissions(rows, col, r.URL.Query().Get("desc") == "1")
		}
		writeJSON(w, rows)
	})
	mux.HandleFunc("/api/contracts", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		if !guardMutation(w, r) {
			return
		}
		var body struct {
			MissionID string `json:"mission_id"`
			Kind      string `json:"kind"`
			Add       bool   `json:"add"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		var err error
		if body.Add {
			err = a.Store.AddContractPnL(body.MissionID, body.Kind)
		} else {
			err = a.Store.RemoveContractPnL(body.MissionID, body.Kind)
		}
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/missions/cost", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		if !guardMutation(w, r) {
			return
		}
		var body struct {
			MissionID string `json:"mission_id"`
			Amount    *int64 `json:"amount"`
			Clear     bool   `json:"clear"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		var err error
		if body.Clear {
			err = a.Store.ClearManualCost(body.MissionID)
		} else if body.Amount == nil {
			http.Error(w, "amount is required", 400)
			return
		} else {
			err = a.Store.SetManualCost(body.MissionID, *body.Amount)
		}
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/hidden", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			hidden, err := a.Store.HiddenIDs()
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			writeJSON(w, hidden)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		if !guardMutation(w, r) {
			return
		}
		var body struct {
			Key    string `json:"key"`
			Hidden bool   `json:"hidden"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if err := a.Store.SetHidden(body.Key, body.Hidden); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/history", func(w http.ResponseWriter, r *http.Request) {
		list, err := sessionsFromReq(a, r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		hidden, err := a.Store.HiddenIDs()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		writeJSON(w, query.History(list, hidden, r.URL.Query().Get("all") == "1"))
	})
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) {
		list, err := sessionsFromReq(a, r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		servers := query.Servers(list)
		col := a.Cfg.ServersSort
		desc := a.Cfg.ServersSortDesc
		if col == "" {
			col = "last"
			desc = true
		}
		query.SortServers(servers, col, desc)
		writeJSON(w, map[string]any{
			"servers": servers,
			"regions": query.Regions(list),
			"sort":    col,
			"desc":    desc,
		})
	})
	mux.HandleFunc("/api/servers/sort", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		if !guardMutation(w, r) {
			return
		}
		var body struct {
			Sort string `json:"sort"`
			Desc bool   `json:"desc"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		a.Cfg.ServersSort = body.Sort
		a.Cfg.ServersSortDesc = body.Desc
		if err := a.SaveConfig(a.Cfg); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/ui-scale", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodPut {
			http.Error(w, "method not allowed", 405)
			return
		}
		if !guardMutation(w, r) {
			return
		}
		var body struct {
			UIScale int `json:"ui_scale"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		saved, err := config.Update(func(cfg *config.Config) {
			cfg.UIScale = config.ClampUIScale(body.UIScale)
		})
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		a.Cfg.UIScale = saved.UIScale
		writeJSON(w, map[string]any{"ui_scale": saved.UIScale})
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			cfg := a.Cfg
			cfg.TelemetryPassphrase = mask(cfg.TelemetryPassphrase)
			writeJSON(w, cfg)
		case http.MethodPost, http.MethodPut:
			if !guardMutation(w, r) {
				return
			}
			var cfg config.Config
			if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			// Keep existing passphrase if the UI sent the masked placeholder.
			if cfg.TelemetryPassphrase == "" || strings.Contains(cfg.TelemetryPassphrase, "•") {
				cfg.TelemetryPassphrase = a.Cfg.TelemetryPassphrase
			}
			cfg.Window = a.Cfg.Window
			if cfg.Listen == "" {
				cfg.Listen = a.Cfg.Listen
			}
			if cfg.UIScale == 0 {
				cfg.UIScale = a.Cfg.UIScale
			} else {
				cfg.UIScale = config.ClampUIScale(cfg.UIScale)
			}
			if cfg.TimeFormat == "" {
				cfg.TimeFormat = a.Cfg.TimeFormat
			}
			if cfg.ShowSeconds == nil {
				cfg.ShowSeconds = a.Cfg.ShowSeconds
			}
			if err := a.SaveConfig(cfg); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			writeJSON(w, a.Cfg)
		default:
			http.Error(w, "method not allowed", 405)
		}
	})
	mux.HandleFunc("/api/find", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, find.SearchContext(r.Context()))
	})
	mux.HandleFunc("/api/browse", func(w http.ResponseWriter, r *http.Request) {
		cur, parent, entries, err := find.Browse(r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{"current": cur, "parent": parent, "entries": entries})
	})
	mux.HandleFunc("/api/validate", func(w http.ResponseWriter, r *http.Request) {
		inst, err := find.Resolve(r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, inst)
	})
	mux.HandleFunc("/api/import", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", 405)
			return
		}
		if !guardMutation(w, r) {
			return
		}
		if r.URL.Query().Get("background") == "1" {
			a.ImportBackground(r.URL.Query().Get("path"))
			writeJSON(w, map[string]any{"started": true})
			return
		}
		n, err := a.Import(r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]int{"imported": n})
	})
	mux.HandleFunc("/api/import/status", func(w http.ResponseWriter, r *http.Request) {
		running, prog := a.ImportStatus()
		writeJSON(w, map[string]any{"running": running, "progress": prog})
	})
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{"version": update.Current()})
	})
	mux.HandleFunc("/api/update/check", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.CheckUpdatesDebounced())
	})
	mux.HandleFunc("/api/update/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.UpdateState())
	})
	mux.HandleFunc("/api/update/apply", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", 405)
			return
		}
		if !guardMutation(w, r) {
			return
		}
		if err := update.Apply(); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{"ok": true, "restart": true})
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go func() {
			time.Sleep(200 * time.Millisecond)
			requestRestart()
		}()
	})
	mux.HandleFunc("/api/passphrase", func(w http.ResponseWriter, r *http.Request) {
		found := a.PassphraseStatus()
		writeJSON(w, map[string]any{"found": found.Found, "source": found.Source})
	})
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "stream unsupported", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		enc := json.NewEncoder(w)
		for {
			select {
			case <-r.Context().Done():
				return
			case ev := <-a.Events:
				fmt.Fprintf(w, "data: ")
				_ = enc.Encode(ev)
				fmt.Fprintf(w, "\n")
				flusher.Flush()
			case <-tick.C:
				fmt.Fprintf(w, "data: ")
				_ = enc.Encode(parser.Event{Type: "status", At: time.Now().UTC(), Payload: a.Status()})
				fmt.Fprintf(w, "\n")
				flusher.Flush()
			}
		}
	})
	static, err := fs.Sub(webui.FS, "static")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			html, err := webui.IndexHTML(a.Cfg.UIScale)
			if err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(html)
			return
		}
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost(r.Host) {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func sessionsFromReq(a *app.App, r *http.Request) ([]parser.Session, error) {
	q := r.URL.Query()
	return a.Sessions(q.Get("since"), q.Get("day"), q.Get("channel"))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func mask(s string) string {
	if s == "" {
		return ""
	}
	return "••••••••"
}
