package query

import (
	"fmt"
	"sort"
	"strings"
)

// GroupTerm is one clause in a commodity group expression.
// Unquoted terms are case-insensitive substrings. Quoted terms match the
// whole commodity name, still case-insensitive.
type GroupTerm struct {
	Text  string `json:"text"`
	Exact bool   `json:"exact"`
}

// CommoditySort selects a commodity-table column and direction.
type CommoditySort struct {
	Key  string `json:"key"`
	Desc bool   `json:"desc"`
}

// CommodityGroup is the subset of a session or trade run matched by one expression.
type CommodityGroup struct {
	Expr        string         `json:"expr"`
	MatchCount  int            `json:"match_count"`
	Cost        int64          `json:"cost"`
	Sale        int64          `json:"sale"`
	Profit      int64          `json:"profit"`
	Margin      float64        `json:"margin"`
	BuySCU      float64        `json:"buy_scu"`
	SellSCU     float64        `json:"sell_scu"`
	AUECPerHour float64        `json:"auec_per_hour"`
	Commodities []PnLCommodity `json:"commodities"`
}

// SessionGroups is the grouped view of one session.
type SessionGroups struct {
	SessionID   string           `json:"session_id"`
	Day         string           `json:"day,omitempty"`
	DurationSec int64            `json:"duration_sec"`
	Expr        string           `json:"expr"`
	Group       CommodityGroup   `json:"group"`
	Ungrouped   CommodityGroup   `json:"ungrouped"`
	Groups      []CommodityGroup `json:"groups,omitempty"`
}

// ParseGroupExpr splits an expression such as `Medical + Food` or `"Fresh Food"`.
// Terms are separated by +. A term wrapped in double quotes is an exact name match.
func ParseGroupExpr(expr string) ([]GroupTerm, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil, fmt.Errorf("group expression is empty")
	}
	var terms []GroupTerm
	var b strings.Builder
	inQuote := false
	quoted := false
	flush := func() error {
		text := strings.TrimSpace(b.String())
		b.Reset()
		wasQuoted := quoted
		quoted = false
		if text == "" {
			return fmt.Errorf("group expression has an empty term")
		}
		terms = append(terms, GroupTerm{Text: text, Exact: wasQuoted})
		return nil
	}
	for _, r := range expr {
		switch {
		case r == '"':
			inQuote = !inQuote
			if inQuote {
				quoted = true
			}
		case r == '+' && !inQuote:
			if err := flush(); err != nil {
				return nil, err
			}
		default:
			b.WriteRune(r)
		}
	}
	if inQuote {
		return nil, fmt.Errorf("group expression has an unclosed quote")
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return terms, nil
}

// MatchCommodity reports whether name matches any term in the expression.
func MatchCommodity(name string, terms []GroupTerm) bool {
	lower := strings.ToLower(name)
	for _, term := range terms {
		want := strings.ToLower(term.Text)
		if term.Exact {
			if lower == want {
				return true
			}
			continue
		}
		if strings.Contains(lower, want) {
			return true
		}
	}
	return false
}

// IsCryptokey reports whether a commodity name contains "cryptokey".
func IsCryptokey(name string) bool {
	return strings.Contains(strings.ToLower(name), "cryptokey")
}

// SortCommodities returns a sorted copy. The default commodity sort keeps
// cryptokeys together after the other names. Any other column is a plain sort.
// Total rows are not part of this list.
func SortCommodities(rows []PnLCommodity, spec CommoditySort) []PnLCommodity {
	out := append([]PnLCommodity(nil), rows...)
	key := spec.Key
	if key == "" {
		key = "commodity"
	}
	sort.SliceStable(out, func(i, j int) bool {
		if key == "commodity" {
			ci, cj := IsCryptokey(out[i].Commodity), IsCryptokey(out[j].Commodity)
			if ci != cj {
				return !ci
			}
		}
		cmp := compareCommodity(out[i], out[j], key)
		if cmp == 0 {
			cmp = strings.Compare(strings.ToLower(out[i].Commodity), strings.ToLower(out[j].Commodity))
		}
		if spec.Desc {
			return cmp > 0
		}
		return cmp < 0
	})
	return out
}

func compareCommodity(a, b PnLCommodity, key string) int {
	switch key {
	case "buy_scu":
		return cmpCommodityFloat(a.BuySCU, b.BuySCU)
	case "cost":
		return cmpCommodityInt(a.Cost, b.Cost)
	case "sell_scu":
		return cmpCommodityFloat(a.SellSCU, b.SellSCU)
	case "sale":
		return cmpCommodityInt(a.Sale, b.Sale)
	case "profit":
		return cmpCommodityInt(a.Profit, b.Profit)
	case "margin":
		return cmpCommodityFloat(a.Margin, b.Margin)
	case "profit_per_scu":
		return cmpCommodityFloat(a.ProfitPerSCU, b.ProfitPerSCU)
	case "auec_per_hour":
		return cmpCommodityFloat(a.AUECPerHour, b.AUECPerHour)
	default:
		return strings.Compare(strings.ToLower(a.Commodity), strings.ToLower(b.Commodity))
	}
}

func cmpCommodityInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpCommodityFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// CommodityTotals sums commodity rows and rates profit over durationSec.
func CommodityTotals(rows []PnLCommodity, durationSec int64) CommodityGroup {
	var g CommodityGroup
	g.Commodities = append([]PnLCommodity(nil), rows...)
	g.MatchCount = len(rows)
	for _, row := range rows {
		g.Cost += row.Cost
		g.Sale += row.Sale
		g.BuySCU += row.BuySCU
		g.SellSCU += row.SellSCU
	}
	g.Profit = g.Sale - g.Cost
	if g.Cost > 0 {
		g.Margin = float64(g.Profit) / float64(g.Cost)
	}
	if durationSec > 0 {
		g.AUECPerHour = float64(g.Profit) / (float64(durationSec) / 3600.0)
	}
	return g
}

// AssignGroups partitions rows by expression. A row belongs to the first group that matches.
func AssignGroups(rows []PnLCommodity, exprs []string, durationSec int64, sortSpec CommoditySort) (ungrouped CommodityGroup, groups []CommodityGroup, err error) {
	parsed := make([][]GroupTerm, len(exprs))
	for i, expr := range exprs {
		terms, perr := ParseGroupExpr(expr)
		if perr != nil {
			return CommodityGroup{}, nil, perr
		}
		parsed[i] = terms
	}
	buckets := make([][]PnLCommodity, len(exprs))
	var rest []PnLCommodity
	for _, row := range rows {
		placed := false
		for i, terms := range parsed {
			if MatchCommodity(row.Commodity, terms) {
				buckets[i] = append(buckets[i], row)
				placed = true
				break
			}
		}
		if !placed {
			rest = append(rest, row)
		}
	}
	ungrouped = CommodityTotals(SortCommodities(rest, sortSpec), durationSec)
	for i, expr := range exprs {
		g := CommodityTotals(SortCommodities(buckets[i], sortSpec), durationSec)
		g.Expr = strings.TrimSpace(expr)
		groups = append(groups, g)
	}
	return ungrouped, groups, nil
}

// SessionGroupViews applies one expression to each session.
func SessionGroupViews(sessions []PnLGroup, expr string) ([]SessionGroups, error) {
	if _, err := ParseGroupExpr(expr); err != nil {
		return nil, err
	}
	out := make([]SessionGroups, 0, len(sessions))
	for _, s := range sessions {
		ungrouped, groups, err := AssignGroups(s.Commodities, []string{expr}, s.DurationSec, CommoditySort{Key: "commodity"})
		if err != nil {
			return nil, err
		}
		var group CommodityGroup
		if len(groups) > 0 {
			group = groups[0]
		}
		out = append(out, SessionGroups{
			SessionID:   s.SessionID,
			Day:         s.Day,
			DurationSec: s.DurationSec,
			Expr:        strings.TrimSpace(expr),
			Group:       group,
			Ungrouped:   ungrouped,
			Groups:      groups,
		})
	}
	return out, nil
}

// ValidSortKey reports whether key is a commodity-table column.
func ValidSortKey(key string) bool {
	switch key {
	case "", "commodity", "buy_scu", "cost", "sell_scu", "sale", "profit", "margin", "profit_per_scu", "auec_per_hour":
		return true
	default:
		return false
	}
}
