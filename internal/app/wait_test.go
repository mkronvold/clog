package app

import (
	"testing"
	"time"
)

func TestWaitTelemetrySkipsWithoutPassphrase(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)
	a, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.Cfg.TelemetryPassphrase = ""
	start := time.Now()
	a.WaitTelemetry(1500 * time.Millisecond)
	if time.Since(start) > 300*time.Millisecond {
		t.Fatalf("waited %s with no passphrase", time.Since(start))
	}
	st := a.Status()
	if st.Telemetry.Status != "no passphrase" {
		t.Fatalf("status %q", st.Telemetry.Status)
	}
}
