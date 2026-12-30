package query

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/parser"
)

func TestMain(m *testing.M) {
	if loc, err := time.LoadLocation("America/Chicago"); err == nil {
		time.Local = loc
	}
	os.Exit(m.Run())
}

func TestDec29TradeHour(t *testing.T) {
	sess, err := parser.ParseFile(filepath.Join("..", "..", "testdata", "logs", "Game_24df.log"))
	if err != nil {
		t.Fatal(err)
	}
	runs := TradeRuns([]parser.Session{*sess})
	if len(runs) != 1 {
		t.Fatalf("runs %d %+v", len(runs), runs)
	}
	r := runs[0]
	if r.Profit != 1024243 {
		t.Fatalf("profit %d", r.Profit)
	}
	// 23:08 to 00:22 local is about 74 minutes.
	if r.DurationSec < 70*60 || r.DurationSec > 80*60 {
		t.Fatalf("duration %d", r.DurationSec)
	}
	if r.AUECPerHour < 800000 || r.AUECPerHour > 860000 {
		t.Fatalf("auec/h %v", r.AUECPerHour)
	}
}

func TestLocalDayUsesMachineTZ(t *testing.T) {
	// 00:22 Chicago on 30 Dec is 06:22 UTC.
	ts := time.Date(2026, 12, 30, 6, 22, 0, 0, time.UTC)
	if parser.LocalDay(ts) != "2026-12-30" {
		t.Fatalf("day %s", parser.LocalDay(ts))
	}
}
