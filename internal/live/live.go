package live

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mkronvold/clog/internal/metrics"
	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/store"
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
	if err != nil {
		return
	}
	size := st.Size()
	w.mu.Lock()
	prev := w.lastSize
	w.lastSize = size
	w.mu.Unlock()

	if prev > 0 && size < prev {
		w.importFile(logPath, true)
		return
	}
	if size != prev {
		w.importFile(logPath, true)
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
	return n, nil
}
