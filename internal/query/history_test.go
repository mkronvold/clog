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
	hidden := map[string]bool{"mission:s1:m1": true}
	rows := History([]parser.Session{sess}, hidden, false)
	for _, row := range rows {
		if row.Kind == "mission" {
			t.Fatal("hidden mission included")
		}
	}
	all := History([]parser.Session{sess}, hidden, true)
	found := false
	for _, row := range all {
		if row.Key == "mission:s1:m1" && row.Hidden {
			found = true
		}
	}
	if !found {
		t.Fatalf("all rows %+v", all)
	}
}

func TestHistoryMissionKeysArePerSession(t *testing.T) {
	at := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	a := parser.Session{ID: "s-a", StartedAt: at, Missions: []parser.Mission{{ID: "m1", Title: "Haul", Status: "accepted", AcceptedAt: at}}}
	b := parser.Session{ID: "s-b", StartedAt: at.Add(time.Hour), Missions: []parser.Mission{{ID: "m1", Title: "Haul", Status: "completed", EndedAt: at.Add(2 * time.Hour)}}}
	hidden := map[string]bool{"mission:s-a:m1": true}
	rows := History([]parser.Session{a, b}, hidden, false)
	var keys []string
	for _, row := range rows {
		if row.Kind == "mission" {
			keys = append(keys, row.Key)
		}
	}
	if len(keys) != 1 || keys[0] != "mission:s-b:m1" {
		t.Fatalf("keys %v", keys)
	}
}

func TestHistoryUsesEndedAtWhenAcceptMissing(t *testing.T) {
	end := time.Date(2026, 12, 30, 6, 0, 0, 0, time.UTC)
	sess := parser.Session{
		ID: "s1", StartedAt: end.Add(-time.Hour),
		Missions: []parser.Mission{{ID: "m-end", Title: "Gone", Status: "abandoned", EndedAt: end}},
	}
	rows := History([]parser.Session{sess}, nil, false)
	if len(rows) != 1 || rows[0].At == "" {
		t.Fatalf("rows %+v", rows)
	}
}

func TestHistorySortsByInstant(t *testing.T) {
	loc := time.FixedZone("x", -5*3600)
	early := time.Date(2026, 11, 1, 1, 50, 0, 0, time.FixedZone("y", -4*3600))
	late := time.Date(2026, 11, 1, 1, 10, 0, 0, loc)
	sess := parser.Session{
		ID: "s1", StartedAt: early,
		Disconnects: []parser.Disconnect{
			{At: late, Message: "later"},
			{At: early, Message: "earlier"},
		},
	}
	rows := History([]parser.Session{sess}, nil, false)
	if len(rows) != 2 || rows[0].Text != "earlier" || rows[1].Text != "later" {
		t.Fatalf("order %+v", rows)
	}
}
