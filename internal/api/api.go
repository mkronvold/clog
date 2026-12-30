package api

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"sclog/internal/app"
	"sclog/internal/config"
	"sclog/internal/find"
	"sclog/internal/parser"
	"sclog/internal/query"
	"sclog/internal/webui"
)

func ListenAndServe(addr string, a *app.App) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return fmt.Errorf("serve binds to localhost only, got %q", addr)
	}
	return http.ListenAndServe(addr, Handler(a))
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
		writeJSON(w, map[string]any{
			"trades":         query.Trades(list),
			"pnl_by_day":     query.PnLByDay(list),
			"pnl_by_session": query.PnLBySession(list),
		})
	})
	mux.HandleFunc("/api/missions", func(w http.ResponseWriter, r *http.Request) {
		list, err := sessionsFromReq(a, r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, query.Missions(list, r.URL.Query().Get("status")))
	})
	mux.HandleFunc("/api/servers", func(w http.ResponseWriter, r *http.Request) {
		list, err := sessionsFromReq(a, r)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]any{
			"servers": query.Servers(list),
			"regions": query.Regions(list),
		})
	})
	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			cfg := a.Cfg
			cfg.TelemetryPassphrase = mask(cfg.TelemetryPassphrase)
			writeJSON(w, cfg)
		case http.MethodPost, http.MethodPut:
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
		writeJSON(w, find.Search())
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
		n, err := a.Import(r.URL.Query().Get("path"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		writeJSON(w, map[string]int{"imported": n})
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
	mux.Handle("/", http.FileServer(http.FS(static)))
	return mux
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
