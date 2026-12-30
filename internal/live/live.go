package live

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"sclog/internal/metrics"
	"sclog/internal/parser"
	"sclog/internal/store"
)

type Watcher struct {
	GameDir string
	Store   *store.Store
	OnEvent func(parser.Event)

	mu       sync.Mutex
	lastSize int64
	lastID   string
	stop     chan struct{}
}

func (w *Watcher) Start() {
	w.mu.Lock()
	if w.stop != nil {
		w.mu.Unlock()
		return
	}
	w.stop = make(chan struct{})
	w.mu.Unlock()
	go w.loop()
}

func (w *Watcher) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stop != nil {
		close(w.stop)
		w.stop = nil
	}
}

func (w *Watcher) loop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	w.tick()
	for {
		select {
		case <-w.stop:
			return
		case <-t.C:
			w.tick()
		}
	}
}

func (w *Watcher) tick() {
	if w.GameDir == "" || w.Store == nil {
		return
	}
	logPath := filepath.Join(w.GameDir, "Game.log")
	st, err := os.Stat(logPath)
	running := metrics.GameRunning()
	if err != nil {
		return
	}
	size := st.Size()
	w.mu.Lock()
	prev := w.lastSize
	w.lastSize = size
	w.mu.Unlock()

	// Recreated or truncated Game.log means a new launch.
	if prev > 0 && size < prev {
		w.importFile(logPath, true)
		return
	}
	if size != prev || running {
		w.importFile(logPath, size != prev)
	}
}

func (w *Watcher) importFile(path string, changed bool) {
	sess, err := parser.ParseFile(path)
	if err != nil || sess.StartedAt.IsZero() {
		return
	}
	if sess.Ended == "unknown" && metrics.GameRunning() {
		sess.Ended = "running"
	}
	_ = w.Store.UpsertSession(sess)
	w.mu.Lock()
	newSession := w.lastID != "" && w.lastID != sess.ID
	w.lastID = sess.ID
	w.mu.Unlock()
	if w.OnEvent != nil && changed {
		typ := "session_update"
		if newSession {
			typ = "session_start"
		}
		w.OnEvent(parser.Event{Type: typ, SessionID: sess.ID, At: time.Now().UTC(), Payload: sess})
	}
}

func ImportGameDir(st *store.Store, gameDir string) (int, error) {
	n := 0
	if gameDir == "" {
		return 0, nil
	}
	if c, err := store.ImportPath(st, gameDir); err == nil {
		n += c
	}
	backups := filepath.Join(gameDir, "logbackups")
	if stt, err := os.Stat(backups); err == nil && stt.IsDir() {
		if c, err := store.ImportPath(st, backups); err == nil {
			n += c
		}
	}
	return n, nil
}
