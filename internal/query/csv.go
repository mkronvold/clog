package query

import (
	"encoding/csv"
	"strconv"
	"strings"

	"github.com/mkronvold/clog/internal/parser"
)

// TradesCSV renders the selected profit view as CSV with a header, one row per
// commodity, and a totals row per session or trade run. Numbers are plain
// (no thousands separators). Timestamps are local RFC3339.
func TradesCSV(sessions []parser.Session, by string) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	header := []string{
		"kind", "label", "started_at", "ended_at", "duration_sec", "locations",
		"commodity", "buy_scu", "cost", "sell_scu", "sale", "profit", "margin",
		"profit_per_scu", "auec_per_hour",
	}
	if err := w.Write(header); err != nil {
		return "", err
	}
	if NormalizeBy(by) == "trade" {
		for _, r := range TradeRuns(sessions) {
			if err := writeCSVGroup(w, "trade", r.StartedAt+" → "+r.EndedAt, r.StartedAt, r.EndedAt, r.DurationSec, r.Locations, r.Commodities, r.BuySCU, r.Cost, r.SellSCU, r.Sale, r.Profit, r.Margin, r.AUECPerHour); err != nil {
				return "", err
			}
		}
	} else {
		for _, g := range PnLBySession(sessions) {
			label := g.Day
			if g.SessionID != "" {
				label = g.Day + " " + g.SessionID
			}
			buy, sell := g.BuySCU, g.SellSCU
			if err := writeCSVGroup(w, "session", label, g.StartedAt, g.EndedAt, g.DurationSec, g.Locations, g.Commodities, buy, g.Cost, sell, g.Sale, g.Profit, g.Margin, g.AUECPerHour); err != nil {
				return "", err
			}
		}
	}
	w.Flush()
	return b.String(), w.Error()
}

func writeCSVGroup(w *csv.Writer, kind, label, start, end string, dur int64, locations []string, commodities []PnLCommodity, buySCU float64, cost int64, sellSCU float64, sale, profit int64, margin, perHour float64) error {
	locs := strings.Join(locations, "; ")
	for _, c := range commodities {
		if err := w.Write([]string{
			kind, label, start, end, strconv.FormatInt(dur, 10), locs,
			c.Commodity, plainFloat(c.BuySCU), strconv.FormatInt(c.Cost, 10),
			plainFloat(c.SellSCU), strconv.FormatInt(c.Sale, 10), strconv.FormatInt(c.Profit, 10),
			plainFloat(c.Margin), plainFloat(c.ProfitPerSCU), plainFloat(c.AUECPerHour),
		}); err != nil {
			return err
		}
	}
	return w.Write([]string{
		kind, label, start, end, strconv.FormatInt(dur, 10), locs,
		"total", plainFloat(buySCU), strconv.FormatInt(cost, 10),
		plainFloat(sellSCU), strconv.FormatInt(sale, 10), strconv.FormatInt(profit, 10),
		plainFloat(margin), "", plainFloat(perHour),
	})
}

// GroupCSV writes the commodities matched by one group expression, plus a
// subtotal row, for each session.
func GroupCSV(views []SessionGroups) (string, error) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	header := []string{
		"session_id", "day", "group", "commodity", "buy_scu", "cost", "sell_scu",
		"sale", "profit", "margin", "profit_per_scu", "auec_per_hour",
	}
	if err := w.Write(header); err != nil {
		return "", err
	}
	for _, view := range views {
		g := view.Group
		for _, c := range g.Commodities {
			if err := w.Write([]string{
				view.SessionID, view.Day, view.Expr, c.Commodity, plainFloat(c.BuySCU),
				strconv.FormatInt(c.Cost, 10), plainFloat(c.SellSCU), strconv.FormatInt(c.Sale, 10),
				strconv.FormatInt(c.Profit, 10), plainFloat(c.Margin), plainFloat(c.ProfitPerSCU),
				plainFloat(c.AUECPerHour),
			}); err != nil {
				return "", err
			}
		}
		if err := w.Write([]string{
			view.SessionID, view.Day, view.Expr, "total", plainFloat(g.BuySCU),
			strconv.FormatInt(g.Cost, 10), plainFloat(g.SellSCU), strconv.FormatInt(g.Sale, 10),
			strconv.FormatInt(g.Profit, 10), plainFloat(g.Margin), "", plainFloat(g.AUECPerHour),
		}); err != nil {
			return "", err
		}
	}
	w.Flush()
	return b.String(), w.Error()
}

func plainFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// CardCSV is the per-card table: commodity rows plus a totals row.
func CardCSV(start, end string, commodities []PnLCommodity, buySCU float64, cost int64, sellSCU float64, sale, profit int64, margin, perHour float64) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"started_at", "ended_at", "commodity", "buy_scu", "cost", "sell_scu", "sale", "profit", "margin", "profit_per_scu", "auec_per_hour"})
	for _, c := range commodities {
		_ = w.Write([]string{
			start, end, c.Commodity, plainFloat(c.BuySCU), strconv.FormatInt(c.Cost, 10),
			plainFloat(c.SellSCU), strconv.FormatInt(c.Sale, 10), strconv.FormatInt(c.Profit, 10),
			plainFloat(c.Margin), plainFloat(c.ProfitPerSCU), plainFloat(c.AUECPerHour),
		})
	}
	_ = w.Write([]string{
		start, end, "total", plainFloat(buySCU), strconv.FormatInt(cost, 10),
		plainFloat(sellSCU), strconv.FormatInt(sale, 10), strconv.FormatInt(profit, 10),
		plainFloat(margin), "", plainFloat(perHour),
	})
	w.Flush()
	return b.String()
}
