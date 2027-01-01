package query

import (
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/parser"
)

func TestHistoryHidesByDefaultAndKeepsAll(t *testing.T) {
	at := time.Date(2026, 12, 30, 4, 30, 0, 0, time.UTC)
	sess := parser.Session{
		ID: "s1", StartedAt: at,
		Missions: []parser.Mission{{ID: "m1", Title: "Haul", Status: "completed", AcceptedAt: at, EndedAt: at.Add(time.Hour)}},
		Trades:   []parser.Trade{{At: at, Side: "buy", Commodity: "Gold", SCU: 2, AUEC: 100}},
	}
	hidden := map[string]bool{"mission:m1": true}
	rows := History([]parser.Session{sess}, hidden, false)
	for _, row := range rows {
		if row.Key == "mission:m1" {
			t.Fatal("hidden mission included")
		}
	}
	all := History([]parser.Session{sess}, hidden, true)
	found := false
	for _, row := range all {
		if row.Key == "mission:m1" && row.Hidden {
			found = true
		}
	}
	if !found {
		t.Fatalf("all rows %+v", all)
	}
}
