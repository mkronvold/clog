package query

import (
	"os"
	"path/filepath"
	"strings"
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

func TestServerJSONUsesShortRegion(t *testing.T) {
	sess := parser.Session{
		ID: "s1",
		Shards: []parser.ShardJoin{{
			Shard: "pub_ape1a_1_020", Region: "ape1a", RegionName: "Asia Pacific East",
		}, {
			Shard: "pub_apse2a_1_040", Region: "apse2a", RegionName: "Australia",
		}},
	}
	servers := Servers([]parser.Session{sess})
	got := map[string]ServerRow{}
	for _, s := range servers {
		got[s.Shard] = s
	}
	if got["pub_ape1a_1_020"].Region != "AP East" || got["pub_ape1a_1_020"].RegionName != "Asia Pacific East" {
		t.Fatalf("ape %+v", got["pub_ape1a_1_020"])
	}
	if got["pub_apse2a_1_040"].Region != "AU" || got["pub_apse2a_1_040"].RegionName != "Australia" {
		t.Fatalf("apse %+v", got["pub_apse2a_1_040"])
	}
}

func TestLocationsKeepVisitOrder(t *testing.T) {
	later := time.Date(2026, 12, 30, 6, 0, 0, 0, time.UTC)
	earlier := later.Add(-time.Hour)
	got := uniqueLocations([]parser.Trade{
		{At: later, Location: "Admin"},
		{At: earlier, Location: "Rayari"},
		{At: later.Add(time.Minute), Location: "Rayari"},
		{At: later.Add(2 * time.Minute), Location: "Admin"},
	})
	if len(got) != 2 || got[0] != "Rayari" || got[1] != "Admin" {
		t.Fatalf("locations %v", got)
	}
}

func TestNormalizeByAliases(t *testing.T) {
	if NormalizeBy("session-hour") != "session" || NormalizeBy("trade-hour") != "trade" {
		t.Fatal("aliases should collapse to session/trade")
	}
	if NormalizeBy("trade") != "trade" || NormalizeBy("") != "session" {
		t.Fatal("canonical names")
	}
}

func TestTradesCSVHasTotalsAndLocalTime(t *testing.T) {
	sess, err := parser.ParseFile(filepath.Join("..", "..", "testdata", "logs", "Game_24df.log"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := TradesCSV([]parser.Session{*sess}, "trade-hour")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "auec_per_hour") || !strings.Contains(text, "total") {
		t.Fatalf("csv missing header/total:\n%s", text)
	}
	if strings.Contains(text, "1,024,243") {
		t.Fatal("csv should use plain numbers")
	}
	if !strings.Contains(text, "1024243") {
		t.Fatalf("missing profit:\n%s", text)
	}
}

func TestLocalDayUsesMachineTZ(t *testing.T) {
	// 00:22 Chicago on 30 Dec is 06:22 UTC.
	ts := time.Date(2026, 12, 30, 6, 22, 0, 0, time.UTC)
	if parser.LocalDay(ts) != "2026-12-30" {
		t.Fatalf("day %s", parser.LocalDay(ts))
	}
}
