package query

import (
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/parser"
)

func TestVirtualContractEntriesChangeSessionTotals(t *testing.T) {
	start := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	cost, payout := int64(15000), int64(40000)
	sess := parser.Session{
		ID:          "s1",
		StartedAt:   start,
		EndedAt:     start.Add(time.Hour),
		DurationSec: 3600,
		Trades: []parser.Trade{
			{At: start.Add(time.Minute), Side: "buy", Commodity: "Gold", AUEC: 100000, SCU: 1},
			{At: start.Add(2 * time.Minute), Side: "sell", Commodity: "Gold", AUEC: 130000, SCU: 1},
			{At: start.Add(3 * time.Minute), Side: "buy", Commodity: "Contract", AUEC: cost, Virtual: true, MissionID: "m1", Kind: "cost", Location: "Salvage rights"},
			{At: start.Add(4 * time.Minute), Side: "sell", Commodity: "Contract", AUEC: payout, Virtual: true, MissionID: "m1", Kind: "payout", Location: "Salvage rights"},
		},
	}
	g := PnLBySession([]parser.Session{sess})
	if len(g) != 1 {
		t.Fatalf("sessions %d", len(g))
	}
	if g[0].Cost != 115000 || g[0].Sale != 170000 || g[0].Profit != 55000 {
		t.Fatalf("totals %+v", g[0])
	}
	found := false
	for _, c := range g[0].Commodities {
		if c.Commodity == "Contract" {
			found = true
			if c.Cost != cost || c.Sale != payout {
				t.Fatalf("contract row %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("contract commodity missing")
	}
	rows := Trades([]parser.Session{sess})
	virtual := 0
	for _, r := range rows {
		if r.Virtual {
			virtual++
			if r.MissionID != "m1" {
				t.Fatalf("mission %s", r.MissionID)
			}
		}
	}
	if virtual != 2 {
		t.Fatalf("virtual rows %d", virtual)
	}
}

func TestVirtualPayoutCreatesTradeRun(t *testing.T) {
	start := time.Date(2026, 12, 30, 6, 0, 0, 0, time.UTC)
	sess := parser.Session{
		ID: "s2", StartedAt: start, EndedAt: start.Add(time.Hour), DurationSec: 3600,
		Trades: []parser.Trade{
			{At: start.Add(time.Minute), Side: "sell", Commodity: "Contract", AUEC: 22000, Virtual: true, MissionID: "m2", Kind: "payout"},
		},
	}
	runs := TradeRuns([]parser.Session{sess})
	if len(runs) != 1 || runs[0].Sale != 22000 || runs[0].Profit != 22000 {
		t.Fatalf("runs %+v", runs)
	}
	groups := PnLBySession([]parser.Session{sess})
	if len(groups) != 1 || groups[0].Sale != 22000 {
		t.Fatalf("session card %+v", groups)
	}
}

func TestSortMissionsMissingLast(t *testing.T) {
	cost := int64(10)
	rows := []MissionRow{
		{Mission: parser.Mission{ID: "b"}},
		{Mission: parser.Mission{ID: "a", ContractCostAUEC: &cost}},
	}
	SortMissions(rows, "cost", false)
	if rows[0].ID != "a" || rows[1].ContractCostAUEC != nil {
		t.Fatalf("asc %+v", rows)
	}
	SortMissions(rows, "cost", true)
	if rows[0].ID != "a" || rows[1].ContractCostAUEC != nil {
		t.Fatalf("desc %+v", rows)
	}
}

func TestSortMissionsBothMissingDoesNotPanic(t *testing.T) {
	rows := []MissionRow{
		{Mission: parser.Mission{ID: "b"}},
		{Mission: parser.Mission{ID: "a"}},
	}
	SortMissions(rows, "cost", false)
	if rows[0].ID != "a" || rows[1].ID != "b" {
		t.Fatalf("both missing %+v", rows)
	}
	SortMissions(rows, "net", true)
	if rows[0].ID != "a" || rows[1].ID != "b" {
		t.Fatalf("both missing desc %+v", rows)
	}
}
