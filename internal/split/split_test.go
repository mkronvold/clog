package split

import "testing"

func TestParseOpPercentAndFlat(t *testing.T) {
	pct, v, err := ParseOp("10%")
	if err != nil || !pct || v != 10 {
		t.Fatalf("percent: %v %v %v", pct, v, err)
	}
	for _, raw := range []string{"50000", "50,000", "50k"} {
		pct, v, err = ParseOp(raw)
		if err != nil || pct || v != 50000 {
			t.Fatalf("%s: pct=%v v=%v err=%v", raw, pct, v, err)
		}
	}
}

func TestComputeWaysOneAndFee(t *testing.T) {
	one, err := Compute(Input{Purchases: 1000, Sales: 2000, Ways: 1})
	if err != nil {
		t.Fatal(err)
	}
	if one.Profit != 1000 || one.PerShare != 1000 || one.TotalFee != 0 {
		t.Fatalf("ways=1 %+v", one)
	}

	// net 1000, 2 ways, fee on: x = 1000 / (1 + 1.005*1) = 498.753...
	got, err := Compute(Input{Purchases: 0, Sales: 1000, Ways: 2, Fee: true})
	if err != nil {
		t.Fatal(err)
	}
	want := 1000 / (1 + 1.005)
	if got.ShareExact < want-0.001 || got.ShareExact > want+0.001 {
		t.Fatalf("share %v want %v", got.ShareExact, want)
	}
	if got.PerShare != int64(want) {
		t.Fatalf("floored %d want %d", got.PerShare, int64(want))
	}
	if got.FeePerXfer != int64(0.005*want) {
		t.Fatalf("fee %d", got.FeePerXfer)
	}
}

func TestComputePercentFlatAndUnrecorded(t *testing.T) {
	pct, err := Compute(Input{Purchases: 100, Sales: 1100, Unrecorded: 0, Op: "10%", Ways: 1})
	if err != nil {
		t.Fatal(err)
	}
	// profit 1000, op 100, net 900
	if pct.Profit != 1000 || pct.OpAmount != 100 || pct.Net != 900 || pct.PerShare != 900 {
		t.Fatalf("percent %+v", pct)
	}
	flat, err := Compute(Input{Purchases: 100, Sales: 1100, Unrecorded: 50, Op: "50k", Ways: 2})
	if err != nil {
		t.Fatal(err)
	}
	// adjusted 150, profit 950, op 50000 -> net floored at 0
	if flat.AdjustedCost != 150 || flat.Profit != 950 || flat.Net != 0 || flat.PerShare != 0 {
		t.Fatalf("flat %+v", flat)
	}
}

func TestParseRejectsNonFiniteAndAmountPercent(t *testing.T) {
	for _, raw := range []string{"NaN", "Inf", "+Inf", "1e309", "nan%"} {
		if _, _, err := ParseOp(raw); err == nil {
			t.Fatalf("ParseOp(%q) should fail", raw)
		}
	}
	if _, err := ParseAmount("10%"); err == nil {
		t.Fatal("percent amount should fail")
	}
	n, err := ParseAmount("50k")
	if err != nil || n != 50000 {
		t.Fatalf("amount %d %v", n, err)
	}
}

func TestPercentBoundaryUsesExactMath(t *testing.T) {
	got, err := Compute(Input{Purchases: 0, Sales: 100, Op: "55%", Ways: 3})
	if err != nil {
		t.Fatal(err)
	}
	if got.Profit != 100 || got.OpAmount != 55 || got.Net != 45 || got.PerShare != 15 {
		t.Fatalf("55%% of 100 across 3 ways: %+v", got)
	}
}

func TestComputeZeroOrNegativeProfit(t *testing.T) {
	for _, in := range []Input{
		{Purchases: 500, Sales: 500, Ways: 3, Fee: true},
		{Purchases: 800, Sales: 100, Ways: 2},
	} {
		got, err := Compute(in)
		if err != nil {
			t.Fatal(err)
		}
		if got.PerShare != 0 || got.Note == "" {
			t.Fatalf("expected zero share and note: %+v", got)
		}
	}
}
