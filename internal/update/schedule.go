package update

import (
	"context"
	"log"
	"sync"
	"time"
)

const (
	StartupDelay     = 20 * time.Second
	CheckEvery       = 20 * time.Minute
	SettingsDebounce = 60 * time.Second
	maxBackoff       = 2 * time.Hour
)

// Clock is the scheduler's time source. Tests inject a fake clock.
type Clock interface {
	Now() time.Time
	Sleep(ctx context.Context, d time.Duration) bool
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// Notice is what the UI should do after a check.
func Notice(available, autoUpdate bool) string {
	if !available {
		return "none"
	}
	if autoUpdate {
		return "auto"
	}
	return "pill"
}

// State is the last update-check result, safe to show without a network call.
type State struct {
	Current    string `json:"current"`
	Latest     string `json:"latest,omitempty"`
	Available  bool   `json:"available"`
	NoRelease  bool   `json:"no_release,omitempty"`
	Checked    bool   `json:"checked"`
	Failed     bool   `json:"failed,omitempty"`
	Error      string `json:"error,omitempty"`
	AutoUpdate bool   `json:"auto_update"`
	ShowPill   bool   `json:"show_pill"`
	Notice     string `json:"notice,omitempty"`
	CheckedAt  string `json:"checked_at,omitempty"`
}

// Scheduler checks GitHub Releases on a timer and applies updates when asked.
type Scheduler struct {
	clock      Clock
	check      func() (CheckResult, error)
	apply      func() error
	autoUpdate func() bool
	restart    func()
	logf       func(string, ...any)

	mu       sync.Mutex
	last     State
	lastAt   time.Time
	failures int
	started  bool
	cancel   context.CancelFunc
	inflight chan struct{}
}

func NewScheduler(autoUpdate func() bool, restart func()) *Scheduler {
	return &Scheduler{
		clock:      realClock{},
		check:      Check,
		apply:      Apply,
		autoUpdate: autoUpdate,
		restart:    restart,
		logf:       log.Printf,
	}
}

func (s *Scheduler) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.started = true
	s.mu.Unlock()
	go s.loop(ctx)
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *Scheduler) loop(ctx context.Context) {
	if !s.clock.Sleep(ctx, StartupDelay) {
		return
	}
	for {
		s.runCheck(true)
		wait := CheckEvery
		s.mu.Lock()
		if s.failures > 0 {
			wait = CheckEvery << (s.failures - 1)
			if wait > maxBackoff || wait <= 0 {
				wait = maxBackoff
			}
		}
		s.mu.Unlock()
		if !s.clock.Sleep(ctx, wait) {
			return
		}
	}
}

// CheckDebounced skips the network when the last check is newer than 60s.
func (s *Scheduler) CheckDebounced() State {
	s.mu.Lock()
	fresh := !s.lastAt.IsZero() && s.clock.Now().Sub(s.lastAt) < SettingsDebounce
	s.mu.Unlock()
	if fresh {
		return s.Snapshot()
	}
	s.runCheck(false)
	return s.Snapshot()
}

func (s *Scheduler) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.last
	st.AutoUpdate = s.auto()
	st.ShowPill = Notice(st.Available, st.AutoUpdate) == "pill"
	return st
}

func (s *Scheduler) auto() bool {
	if s.autoUpdate == nil {
		return false
	}
	return s.autoUpdate()
}

// runCheck looks up the latest release. allowAuto lets the background
// scheduler install when auto-update is on. Settings and GET checks pass false.
func (s *Scheduler) runCheck(allowAuto bool) {
	s.mu.Lock()
	if s.inflight != nil {
		wait := s.inflight
		s.mu.Unlock()
		<-wait
		return
	}
	done := make(chan struct{})
	s.inflight = done
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inflight = nil
		close(done)
		s.mu.Unlock()
	}()

	res, err := s.check()
	now := s.clock.Now()
	auto := s.auto()
	s.mu.Lock()
	s.lastAt = now
	s.last.Checked = true
	s.last.CheckedAt = now.UTC().Format(time.RFC3339)
	s.last.Current = res.Current
	s.last.AutoUpdate = auto
	if err != nil {
		s.failures++
		s.last.Failed = true
		s.last.Error = err.Error()
		s.last.Available = false
		s.last.ShowPill = false
		s.mu.Unlock()
		if s.logf != nil {
			s.logf("update check: %v", err)
		}
		return
	}
	s.failures = 0
	s.last.Failed = false
	s.last.Error = ""
	s.last.Latest = res.Latest
	s.last.Available = res.Available
	s.last.NoRelease = res.NoRelease
	s.last.ShowPill = Notice(res.Available, auto) == "pill"
	notice := Notice(res.Available, auto)
	if allowAuto && notice == "auto" {
		s.last.Notice = "Updating to v" + res.Latest
	}
	s.mu.Unlock()

	if allowAuto && notice == "auto" {
		if err := s.apply(); err != nil {
			if s.logf != nil {
				s.logf("update apply: %v", err)
			}
			s.mu.Lock()
			s.last.Notice = ""
			s.last.Failed = true
			s.last.Error = err.Error()
			s.mu.Unlock()
			return
		}
		if s.restart != nil {
			s.restart()
		}
	}
}
