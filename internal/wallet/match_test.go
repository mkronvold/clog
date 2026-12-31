package wallet

import (
	"testing"
	"time"
)

func ts(sec int) time.Time {
	return time.Date(2026, 12, 30, 4, 0, sec, 0, time.UTC)
}

func samples(pairs ...int64) []Sample {
	out := make([]Sample, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Sample{At: ts(int(pairs[i])), Balance: pairs[i+1]})
	}
	return out
}

func TestMatchCostDropInsideSettleWindow(t *testing.T) {
	series := samples(0, 100000, 4, 100000, 6, 85000, 12, 85000)
	got := MatchCost(series, ts(5), "m1", nil, SettleWindow, ts(20))
	if got.Source != "api" || got.Amount == nil || *got.Amount != 15000 {
		t.Fatalf("cost %+v", got)
	}
}

func TestMatchCostNoDropIsZero(t *testing.T) {
	series := samples(0, 50000, 8, 50000, 16, 50000)
	got := MatchCost(series, ts(5), "m1", nil, SettleWindow, ts(20))
	if got.Source != "api" || got.Amount == nil || *got.Amount != 0 {
		t.Fatalf("free contract %+v", got)
	}
}

func TestMatchCostIgnoresChangeAfterWindow(t *testing.T) {
	series := samples(0, 80000, 9, 80000, 16, 10000, 20, 10000)
	got := MatchCost(series, ts(5), "m1", nil, SettleWindow, ts(25))
	if got.Source != "api" || got.Amount == nil || *got.Amount != 0 {
		t.Fatalf("late drop should not count: %+v", got)
	}
}

func TestMatchCostOpenWindowStaysEmpty(t *testing.T) {
	series := samples(0, 80000, 6, 80000)
	got := MatchCost(series, ts(5), "m1", nil, SettleWindow, ts(8))
	if got.Amount != nil || got.Source != "no api" {
		t.Fatalf("open window %+v", got)
	}
}

func TestMatchCostAmbiguousShopWithoutAmount(t *testing.T) {
	series := samples(0, 90000, 7, 70000, 16, 70000)
	moves := []Move{{At: ts(6), Kind: "shop", Known: false}}
	got := MatchCost(series, ts(5), "m1", moves, SettleWindow, ts(20))
	if got.Source != "ambiguous" || got.Amount != nil {
		t.Fatalf("ambiguous %+v", got)
	}
}

func TestMatchCostSubtractsKnownTrade(t *testing.T) {
	// Balance drops 25000: commodity buy 10000 plus contract cost 15000.
	series := samples(0, 100000, 7, 75000, 16, 75000)
	moves := []Move{{At: ts(6), Kind: "trade", Delta: -10000, Known: true}}
	got := MatchCost(series, ts(5), "m1", moves, SettleWindow, ts(20))
	if got.Source != "api" || got.Amount == nil || *got.Amount != 15000 {
		t.Fatalf("subtracted trade %+v", got)
	}
}

func TestMatchCostOtherAcceptIsAmbiguous(t *testing.T) {
	series := samples(0, 100000, 7, 80000, 16, 80000)
	moves := []Move{{At: ts(6), Kind: "accept", MissionID: "m2"}}
	got := MatchCost(series, ts(5), "m1", moves, SettleWindow, ts(20))
	if got.Source != "ambiguous" || got.Amount != nil {
		t.Fatalf("second accept %+v", got)
	}
}

func TestMatchPayoutPrefersAwarded(t *testing.T) {
	series := samples(0, 10000, 3, 10000, 5, 45000, 16, 45000)
	got := MatchPayout(series, ts(2), "m1", nil, SettleWindow, ts(20), 40000, true)
	if got.Source != "log" || got.Amount == nil || *got.Amount != 40000 {
		t.Fatalf("award %+v", got)
	}
	if !got.Mismatch || got.APIAmount == nil || *got.APIAmount != 35000 {
		t.Fatalf("mismatch %+v", got)
	}
}

func TestMatchPayoutAwardAgreesWithAPI(t *testing.T) {
	series := samples(0, 10000, 4, 50000, 16, 50000)
	got := MatchPayout(series, ts(2), "m1", nil, SettleWindow, ts(20), 40000, true)
	if got.Source != "log" || got.Mismatch || got.Amount == nil || *got.Amount != 40000 {
		t.Fatalf("agree %+v", got)
	}
	if got.APIAmount == nil || *got.APIAmount != 40000 {
		t.Fatalf("api cross-check %+v", got)
	}
}

func TestMatchPayoutAPIRiseWithoutAward(t *testing.T) {
	series := samples(0, 10000, 4, 28000, 16, 28000)
	got := MatchPayout(series, ts(2), "m1", nil, SettleWindow, ts(20), 0, false)
	if got.Source != "api" || got.Amount == nil || *got.Amount != 18000 {
		t.Fatalf("api payout %+v", got)
	}
}

func TestMatchWithoutSamplesIsNoAPI(t *testing.T) {
	got := MatchCost(nil, ts(5), "m1", nil, SettleWindow, ts(20))
	if got.Source != "no api" || got.Amount != nil {
		t.Fatalf("%+v", got)
	}
	pay := MatchPayout(nil, ts(5), "m1", nil, SettleWindow, ts(20), 1200, true)
	if pay.Source != "log" || pay.Amount == nil || *pay.Amount != 1200 {
		t.Fatalf("log award without telemetry %+v", pay)
	}
}
