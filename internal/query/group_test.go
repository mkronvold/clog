package query

import "testing"

func sampleCommodities() []PnLCommodity {
	return []PnLCommodity{
		{Commodity: "Bioplastic", Cost: 100, Sale: 150, Profit: 50, BuySCU: 1, SellSCU: 1},
		{Commodity: "Fresh Food", Cost: 200, Sale: 260, Profit: 60, BuySCU: 2, SellSCU: 2},
		{Commodity: "Processed Food", Cost: 80, Sale: 90, Profit: 10, BuySCU: 1, SellSCU: 1},
		{Commodity: "Medical Supplies", Cost: 300, Sale: 400, Profit: 100, BuySCU: 3, SellSCU: 3},
		{Commodity: "Cryptokey", Cost: 10, Sale: 40, Profit: 30, BuySCU: 1, SellSCU: 1},
		{Commodity: "SLAM Cryptokey", Cost: 20, Sale: 25, Profit: 5, BuySCU: 1, SellSCU: 1},
	}
}

func TestCryptokeyGroupingSort(t *testing.T) {
	got := SortCommodities(sampleCommodities(), CommoditySort{Key: "commodity"})
	want := []string{"Bioplastic", "Fresh Food", "Medical Supplies", "Processed Food", "Cryptokey", "SLAM Cryptokey"}
	if len(got) != len(want) {
		t.Fatalf("len %d", len(got))
	}
	for i, name := range want {
		if got[i].Commodity != name {
			t.Fatalf("order %v", names(got))
		}
	}
}

func TestFoodExpressionMatchesBothFoods(t *testing.T) {
	terms, err := ParseGroupExpr("Medical + Food")
	if err != nil {
		t.Fatal(err)
	}
	var matched []string
	for _, row := range sampleCommodities() {
		if MatchCommodity(row.Commodity, terms) {
			matched = append(matched, row.Commodity)
		}
	}
	if len(matched) != 3 || matched[0] != "Fresh Food" || matched[1] != "Processed Food" || matched[2] != "Medical Supplies" {
		t.Fatalf("matched %v", matched)
	}
}

func TestQuotedExactTerm(t *testing.T) {
	terms, err := ParseGroupExpr(`"Fresh Food"`)
	if err != nil {
		t.Fatal(err)
	}
	if !MatchCommodity("Fresh Food", terms) || MatchCommodity("Processed Food", terms) {
		t.Fatal("quoted term should match only the exact name")
	}
}

func TestFirstMatchWinsAndTotals(t *testing.T) {
	ungrouped, groups, err := AssignGroups(sampleCommodities(), []string{"Food", "Medical + Food"}, 3600, CommoditySort{Key: "commodity"})
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("groups %d", len(groups))
	}
	if groups[0].MatchCount != 2 || groups[0].Cost != 280 || groups[0].Sale != 350 || groups[0].Profit != 70 {
		t.Fatalf("food group %+v", groups[0])
	}
	if groups[0].AUECPerHour != 70 {
		t.Fatalf("food rate %v", groups[0].AUECPerHour)
	}
	if groups[1].MatchCount != 1 || groups[1].Commodities[0].Commodity != "Medical Supplies" {
		t.Fatalf("second group should not reclaim Food rows: %+v", groups[1])
	}
	if ungrouped.MatchCount != 3 || ungrouped.Profit != 85 {
		t.Fatalf("ungrouped %+v", ungrouped)
	}
	if groups[0].Profit+groups[1].Profit+ungrouped.Profit != 255 {
		t.Fatalf("totals do not add up")
	}
}

func TestPlainSortByProfit(t *testing.T) {
	got := SortCommodities(sampleCommodities(), CommoditySort{Key: "profit", Desc: true})
	if got[0].Commodity != "Medical Supplies" || got[len(got)-1].Profit != 5 {
		t.Fatalf("profit sort %v", names(got))
	}
}

func names(rows []PnLCommodity) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.Commodity
	}
	return out
}
