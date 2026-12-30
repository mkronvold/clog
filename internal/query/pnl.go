package query

import (
	"sort"
	"time"

	"sclog/internal/parser"
)

type TradeRow struct {
	parser.Trade
	SessionID string `json:"session_id"`
	Day       string `json:"day"`
	LocalAt   string `json:"local_at"`
}

type PnLCommodity struct {
	Commodity    string  `json:"commodity"`
	BuySCU       float64 `json:"buy_scu"`
	SellSCU      float64 `json:"sell_scu"`
	Cost         int64   `json:"cost"`
	Sale         int64   `json:"sale"`
	Profit       int64   `json:"profit"`
	Margin       float64 `json:"margin"`
	ProfitPerSCU float64 `json:"profit_per_scu"`
	AUECPerHour  float64 `json:"auec_per_hour"`
}

type PnLGroup struct {
	Key         string         `json:"key"`
	SessionID   string         `json:"session_id,omitempty"`
	Day         string         `json:"day,omitempty"`
	DurationSec int64          `json:"duration_sec"`
	Cost        int64          `json:"cost"`
	Sale        int64          `json:"sale"`
	Profit      int64          `json:"profit"`
	BuySCU      float64        `json:"buy_scu"`
	SellSCU     float64        `json:"sell_scu"`
	AUECPerHour float64        `json:"auec_per_hour"`
	Commodities []PnLCommodity `json:"commodities"`
}

type MissionRow struct {
	parser.Mission
	SessionID string `json:"session_id"`
	Day       string `json:"day"`
}

type ServerRow struct {
	Shard      string `json:"shard"`
	Region     string `json:"region"`
	RegionName string `json:"region_name"`
	Joins      int    `json:"joins"`
	ReuseCount int    `json:"reuse_count"`
	TotalSec   int64  `json:"total_sec"`
	LastJoined string `json:"last_joined"`
}

type RegionRow struct {
	Region     string `json:"region"`
	RegionName string `json:"region_name"`
	Joins      int    `json:"joins"`
	ReuseCount int    `json:"reuse_count"`
	TotalSec   int64  `json:"total_sec"`
}

func SessionDay(s parser.Session) string {
	return parser.LocalTime(s.StartedAt, s.LocalOffset).Format("2006-01-02")
}

func Trades(sessions []parser.Session) []TradeRow {
	var out []TradeRow
	for _, s := range sessions {
		day := SessionDay(s)
		for _, t := range s.Trades {
			local := parser.LocalTime(t.At, s.LocalOffset)
			out = append(out, TradeRow{Trade: t, SessionID: s.ID, Day: local.Format("2006-01-02"), LocalAt: local.Format("2006-01-02 15:04:05")})
			_ = day
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

func Missions(sessions []parser.Session, status string) []MissionRow {
	var out []MissionRow
	for _, s := range sessions {
		for _, m := range s.Missions {
			if status != "" && m.Status != status {
				continue
			}
			day := SessionDay(s)
			if !m.AcceptedAt.IsZero() {
				day = parser.LocalTime(m.AcceptedAt, s.LocalOffset).Format("2006-01-02")
			}
			out = append(out, MissionRow{Mission: m, SessionID: s.ID, Day: day})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AcceptedAt.After(out[j].AcceptedAt) })
	return out
}

func Servers(sessions []parser.Session) []ServerRow {
	type agg struct {
		row  ServerRow
		last time.Time
	}
	m := map[string]*agg{}
	for _, s := range sessions {
		for _, sh := range s.Shards {
			a := m[sh.Shard]
			if a == nil {
				a = &agg{row: ServerRow{Shard: sh.Shard, Region: sh.Region, RegionName: sh.RegionName}}
				m[sh.Shard] = a
			}
			a.row.Joins++
			a.row.TotalSec += sh.DurationSec
			if sh.JoinedAt.After(a.last) {
				a.last = sh.JoinedAt
				a.row.LastJoined = sh.JoinedAt.UTC().Format(time.RFC3339)
			}
			if sh.ReuseCount > a.row.ReuseCount {
				a.row.ReuseCount = sh.ReuseCount
			}
		}
	}
	out := make([]ServerRow, 0, len(m))
	for _, a := range m {
		if a.row.ReuseCount == 0 {
			a.row.ReuseCount = a.row.Joins
		}
		out = append(out, a.row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Joins > out[j].Joins })
	return out
}

func Regions(sessions []parser.Session) []RegionRow {
	type agg struct {
		row RegionRow
	}
	m := map[string]*agg{}
	for _, s := range sessions {
		for _, sh := range s.Shards {
			key := sh.Region
			if key == "" {
				key = sh.RegionName
			}
			a := m[key]
			if a == nil {
				a = &agg{row: RegionRow{Region: sh.Region, RegionName: sh.RegionName}}
				m[key] = a
			}
			a.row.Joins++
			a.row.TotalSec += sh.DurationSec
		}
	}
	out := make([]RegionRow, 0, len(m))
	for _, a := range m {
		a.row.ReuseCount = a.row.Joins
		out = append(out, a.row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Joins > out[j].Joins })
	return out
}

func PnLBySession(sessions []parser.Session) []PnLGroup {
	var out []PnLGroup
	for _, s := range sessions {
		g := pnlFromTrades(s.Trades, s.DurationSec)
		if g.Cost == 0 && g.Sale == 0 {
			continue
		}
		g.Key = s.ID
		g.SessionID = s.ID
		g.Day = SessionDay(s)
		out = append(out, g)
	}
	return out
}

func PnLByDay(sessions []parser.Session) []PnLGroup {
	type bucket struct {
		trades []parser.Trade
		dur    int64
	}
	days := map[string]*bucket{}
	var order []string
	for _, s := range sessions {
		day := SessionDay(s)
		b := days[day]
		if b == nil {
			b = &bucket{}
			days[day] = b
			order = append(order, day)
		}
		b.trades = append(b.trades, s.Trades...)
		b.dur += s.DurationSec
	}
	sort.Sort(sort.Reverse(sort.StringSlice(order)))
	var out []PnLGroup
	for _, day := range order {
		b := days[day]
		g := pnlFromTrades(b.trades, b.dur)
		if g.Cost == 0 && g.Sale == 0 {
			continue
		}
		g.Key = day
		g.Day = day
		out = append(out, g)
	}
	return out
}

func pnlFromTrades(trades []parser.Trade, durationSec int64) PnLGroup {
	type acc struct {
		buySCU, sellSCU float64
		cost, sale      int64
	}
	m := map[string]*acc{}
	var g PnLGroup
	g.DurationSec = durationSec
	for _, t := range trades {
		a := m[t.Commodity]
		if a == nil {
			a = &acc{}
			m[t.Commodity] = a
		}
		if t.Side == "buy" {
			a.buySCU += t.SCU
			a.cost += t.AUEC
			g.Cost += t.AUEC
			g.BuySCU += t.SCU
		} else {
			a.sellSCU += t.SCU
			a.sale += t.AUEC
			g.Sale += t.AUEC
			g.SellSCU += t.SCU
		}
	}
	g.Profit = g.Sale - g.Cost
	hours := float64(durationSec) / 3600.0
	if hours > 0 {
		g.AUECPerHour = float64(g.Profit) / hours
	}
	for name, a := range m {
		row := PnLCommodity{
			Commodity: name,
			BuySCU:    a.buySCU,
			SellSCU:   a.sellSCU,
			Cost:      a.cost,
			Sale:      a.sale,
			Profit:    a.sale - a.cost,
		}
		if a.cost > 0 {
			row.Margin = float64(row.Profit) / float64(a.cost)
		}
		scu := a.sellSCU
		if scu == 0 {
			scu = a.buySCU
		}
		if scu > 0 {
			row.ProfitPerSCU = float64(row.Profit) / scu
		}
		if hours > 0 {
			row.AUECPerHour = float64(row.Profit) / hours
		}
		g.Commodities = append(g.Commodities, row)
	}
	sort.Slice(g.Commodities, func(i, j int) bool { return g.Commodities[i].Commodity < g.Commodities[j].Commodity })
	return g
}

func SessionPnL(s parser.Session) PnLGroup {
	g := pnlFromTrades(s.Trades, s.DurationSec)
	g.Key = s.ID
	g.SessionID = s.ID
	g.Day = SessionDay(s)
	return g
}
