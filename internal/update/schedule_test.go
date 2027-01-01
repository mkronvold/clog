package update

import (
	"context"
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	waits []time.Duration
	wake  chan time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC), wake: make(chan time.Duration, 4)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) bool {
	c.mu.Lock()
	c.waits = append(c.waits, d)
	c.mu.Unlock()
	select {
	case <-ctx.Done():
		return false
	case got := <-c.wake:
		c.mu.Lock()
		c.now = c.now.Add(got)
		c.mu.Unlock()
		return true
	}
}

func (c *fakeClock) advance(d time.Duration) {
	c.wake <- d
}

func (c *fakeClock) waitCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.waits)
}

func (c *fakeClock) lastWait() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.waits) == 0 {
		return 0
	}
	return c.waits[len(c.waits)-1]
}

func TestSchedulerStartupThenInterval(t *testing.T) {
	clock := newFakeClock()
	var checks int
	s := &Scheduler{
		clock: clock,
		check: func() (CheckResult, error) {
			checks++
			return CheckResult{Current: "0.3.2", Latest: "0.3.2"}, nil
		},
		apply:      func() error { return nil },
		autoUpdate: func() bool { return false },
		logf:       func(string, ...any) {},
	}
	s.Start()
	defer s.Stop()
	deadline := time.Now().Add(2 * time.Second)
	for clock.waitCount() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if clock.lastWait() != StartupDelay {
		t.Fatalf("startup wait %s", clock.lastWait())
	}
	if checks != 0 {
		t.Fatal("checked before startup delay")
	}
	clock.advance(StartupDelay)
	deadline = time.Now().Add(2 * time.Second)
	for checks < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if checks != 1 {
		t.Fatalf("checks %d", checks)
	}
	deadline = time.Now().Add(2 * time.Second)
	for clock.waitCount() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if clock.lastWait() != CheckEvery {
		t.Fatalf("interval %s", clock.lastWait())
	}
}

func TestSettingsDebounceSkipsRecentCheck(t *testing.T) {
	clock := newFakeClock()
	var checks int
	s := &Scheduler{
		clock: clock,
		check: func() (CheckResult, error) {
			checks++
			return CheckResult{Current: "0.3.2", Latest: "0.3.2"}, nil
		},
		apply:      func() error { return nil },
		autoUpdate: func() bool { return false },
		logf:       func(string, ...any) {},
	}
	s.CheckDebounced()
	if checks != 1 {
		t.Fatalf("first check %d", checks)
	}
	clock.mu.Lock()
	clock.now = clock.now.Add(30 * time.Second)
	clock.mu.Unlock()
	s.CheckDebounced()
	if checks != 1 {
		t.Fatalf("debounced check ran again: %d", checks)
	}
	clock.mu.Lock()
	clock.now = clock.now.Add(31 * time.Second)
	clock.mu.Unlock()
	s.CheckDebounced()
	if checks != 2 {
		t.Fatalf("check after debounce window: %d", checks)
	}
}

func TestDebouncedCheckDoesNotApply(t *testing.T) {
	clock := newFakeClock()
	var applied int
	s := &Scheduler{
		clock: clock,
		check: func() (CheckResult, error) {
			return CheckResult{Current: "0.3.2", Latest: "0.3.3", Available: true}, nil
		},
		apply: func() error {
			applied++
			return nil
		},
		autoUpdate: func() bool { return true },
		logf:       func(string, ...any) {},
	}
	st := s.CheckDebounced()
	if applied != 0 {
		t.Fatalf("settings check applied an update: %d", applied)
	}
	if !st.Available || st.ShowPill {
		t.Fatalf("auto-update state %+v", st)
	}
}

func TestDebouncedSnapshotUsesCurrentAutoUpdate(t *testing.T) {
	clock := newFakeClock()
	auto := false
	s := &Scheduler{
		clock: clock,
		check: func() (CheckResult, error) {
			return CheckResult{Current: "0.3.2", Latest: "0.3.3", Available: true}, nil
		},
		apply:      func() error { return nil },
		autoUpdate: func() bool { return auto },
		logf:       func(string, ...any) {},
	}
	first := s.CheckDebounced()
	if !first.ShowPill {
		t.Fatalf("expected pill while auto-update is off: %+v", first)
	}
	auto = true
	cached := s.CheckDebounced()
	if cached.ShowPill || !cached.AutoUpdate {
		t.Fatalf("cached result kept stale pill state: %+v", cached)
	}
}

func TestSnapshotDoesNotCheckNetwork(t *testing.T) {
	var checks int
	s := &Scheduler{
		clock: newFakeClock(),
		check: func() (CheckResult, error) {
			checks++
			return CheckResult{Current: "0.3.2"}, nil
		},
		apply:      func() error { return nil },
		autoUpdate: func() bool { return false },
		logf:       func(string, ...any) {},
	}
	s.CheckDebounced()
	s.Snapshot()
	s.Snapshot()
	if checks != 1 {
		t.Fatalf("status poll checked the network: %d", checks)
	}
}

func TestNoticePillOnlyWhenAutoUpdateOff(t *testing.T) {
	if Notice(true, false) != "pill" {
		t.Fatal("expected pill")
	}
	if Notice(true, true) != "auto" {
		t.Fatal("expected auto")
	}
	if Notice(false, false) != "none" || Notice(false, true) != "none" {
		t.Fatal("no update should show nothing")
	}
}
