package query

import (
	"sort"
	"time"

	"github.com/mkronvold/clog/internal/parser"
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
	StartedAt   string         `json:"started_at,omitempty"`
	EndedAt     string         `json:"ended_at,omitempty"`
	DurationSec int64          `json:"duration_sec"`
	Cost        int64          `json:"cost"`
	Sale        int64          `json:"sale"`
	Profit      int64          `json:"profit"`
	Margin      float64        `json:"margin"`
	BuySCU      float64        `json:"buy_scu"`
	SellSCU     float64        `json:"sell_scu"`
	AUECPerHour float64        `json:"auec_per_hour"`
	Locations   []string       `json:"locations,omitempty"`
	Commodities []PnLCommodity `json:"commodities"`
}

type MissionRow struct {
	parser.Mission
	SessionID   string `json:"session_id"`
	Day         string `json:"day"`
	LocalAt     string `json:"local_at,omitempty"`
	CostInPnL   bool   `json:"cost_in_pnl,omitempty"`
	PayoutInPnL bool   `json:"payout_in_pnl,omitempty"`
	Hidden      bool   `json:"hidden,omitempty"`
}

type ServerRow struct {
	Shard           string          `json:"shard"`
	ShardDisplay    string          `json:"shard_display"`
	Build           string          `json:"build,omitempty"`
	Version         string          `json:"version,omitempty"`
	BuildFromName   string          `json:"build_from_name,omitempty"`
	Region          string          `json:"region"`
	RegionName      string          `json:"region_name"`
	RegionShort     string          `json:"region_short,omitempty"`
	Joins           int             `json:"joins"`
	TotalSec        int64           `json:"total_sec"`
	LastJoined      string          `json:"last_joined"`
	ServerFPS       parser.FPSStats `json:"server_fps,omitempty"`
	ShardName       *string         `json:"shard_name"`
	ShardNameSource string          `json:"shard_name_source"`
}

type RegionRow struct {
	Region      string          `json:"region"`
	RegionName  string          `json:"region_name"`
	RegionShort string          `json:"region_short,omitempty"`
	Joins       int             `json:"joins"`
	TotalSec    int64           `json:"total_sec"`
	ServerFPS   parser.FPSStats `json:"server_fps,omitempty"`
}

type TradeRun struct {
	SessionID   string         `json:"session_id"`
	Day         string         `json:"day"`
	StartedAt   string         `json:"started_at"`
	EndedAt     string         `json:"ended_at"`
	DurationSec int64          `json:"duration_sec"`
	Cost        int64          `json:"cost"`
	Sale        int64          `json:"sale"`
	Profit      int64          `json:"profit"`
	Margin      float64        `json:"margin"`
	BuySCU      float64        `json:"buy_scu"`
	SellSCU     float64        `json:"sell_scu"`
	AUECPerHour float64        `json:"auec_per_hour"`
	Locations   []string       `json:"locations,omitempty"`
	Commodities []PnLCommodity `json:"commodities"`
}

func SessionDay(s parser.Session) string {
	return parser.LocalDay(s.StartedAt)
}

func Trades(sessions []parser.Session) []TradeRow {
	var out []TradeRow
	for _, s := range sessions {
		for _, t := range s.Trades {
			out = append(out, TradeRow{
				Trade:     t,
				SessionID: s.ID,
				Day:       parser.LocalDay(t.At),
				LocalAt:   parser.FormatLocal(t.At),
			})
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
			localAt := ""
			if !m.AcceptedAt.IsZero() {
				day = parser.LocalDay(m.AcceptedAt)
				localAt = parser.FormatLocal(m.AcceptedAt)
			}
			out = append(out, MissionRow{Mission: m, SessionID: s.ID, Day: day, LocalAt: localAt})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AcceptedAt.After(out[j].AcceptedAt) })
	return out
}

// MarkMissionHidden flags missions hidden in the Missions view.
func MarkMissionHidden(rows []MissionRow, hidden map[string]bool) {
	for i := range rows {
		rows[i].Hidden = MissionHidden(hidden, rows[i].SessionID, rows[i].ID)
	}
}

// MarkMissionPicks flags missions whose cost or payout is already in trade P&L.
func MarkMissionPicks(rows []MissionRow, picks map[string]bool) {
	for i := range rows {
		rows[i].CostInPnL = picks[rows[i].ID+"\x00cost"]
		rows[i].PayoutInPnL = picks[rows[i].ID+"\x00payout"]
	}
}

func Servers(sessions []parser.Session) []ServerRow {
	type agg struct {
		row     ServerRow
		last    time.Time
		fps     parser.FPSStats
		name    string
		namedAt time.Time
	}
	m := map[string]*agg{}
	for _, s := range sessions {
		for _, sh := range s.Shards {
			a := m[sh.Shard]
			if a == nil {
				build, ver, fromName := sh.Build, sh.Version, sh.BuildFromName
				if build == "" {
					build = s.Build
				}
				if build == "" {
					build = parser.ShardBuild(sh.Shard)
				}
				if ver == "" {
					ver = parser.DisplayVersion(&s)
				}
				if ver == "" {
					ver = parser.ShardVersion(sh.Shard)
				}
				if fromName == "" {
					fromName = parser.ShardBuild(sh.Shard)
				}
				if s.Build != "" && fromName == s.Build {
					fromName = ""
				}
				a = &agg{row: ServerRow{
					Shard: sh.Shard, ShardDisplay: parser.ShardDisplay(sh.Shard),
					Build: build, Version: ver, BuildFromName: fromName,
					Region: parser.RegionShort(sh.Region), RegionName: sh.RegionName,
					RegionShort: parser.RegionShort(sh.Region),
				}}
				m[sh.Shard] = a
			}
			a.row.Joins++
			a.row.TotalSec += sh.DurationSec
			if sh.JoinedAt.After(a.last) {
				a.last = sh.JoinedAt
				a.row.LastJoined = parser.JSONTime(sh.JoinedAt)
			}
			mergeFPS(&a.fps, sh.ServerFPS)
			if sh.ShardName != "" && sh.ShardNameSource != "no api" && (a.name == "" || sh.JoinedAt.After(a.namedAt)) {
				a.name = sh.ShardName
				a.namedAt = sh.JoinedAt
			}
		}
	}
	out := make([]ServerRow, 0, len(m))
	for _, a := range m {
		a.row.ServerFPS = a.fps
		if a.row.ServerFPS.Samples == 0 {
			a.row.ServerFPS.Source = "no api"
		}
		if a.name != "" {
			n := a.name
			a.row.ShardName = &n
			a.row.ShardNameSource = "telemetry"
		} else {
			a.row.ShardNameSource = "no api"
		}
		out = append(out, a.row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Joins > out[j].Joins })
	return out
}

func Regions(sessions []parser.Session) []RegionRow {
	type agg struct {
		row RegionRow
		fps parser.FPSStats
	}
	m := map[string]*agg{}
	for _, s := range sessions {
		for _, sh := range s.Shards {
			short := parser.RegionShort(sh.Region)
			key := short
			if key == "" {
				key = sh.RegionName
			}
			a := m[key]
			if a == nil {
				a = &agg{row: RegionRow{
					Region: short, RegionName: sh.RegionName,
					RegionShort: short,
				}}
				m[key] = a
			}
			a.row.Joins++
			a.row.TotalSec += sh.DurationSec
			mergeFPS(&a.fps, sh.ServerFPS)
		}
	}
	out := make([]RegionRow, 0, len(m))
	for _, a := range m {
		a.row.ServerFPS = a.fps
		if a.row.ServerFPS.Samples == 0 {
			a.row.ServerFPS.Source = "no api"
		}
		out = append(out, a.row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Joins > out[j].Joins })
	return out
}

func mergeFPS(dst *parser.FPSStats, src parser.FPSStats) {
	if src.Samples == 0 || src.Source != "telemetry" {
		return
	}
	if dst.Samples == 0 || src.Min < dst.Min {
		dst.Min = src.Min
	}
	if src.Max > dst.Max {
		dst.Max = src.Max
	}
	total := dst.Avg*float64(dst.Samples) + src.Avg*float64(src.Samples)
	dst.Samples += src.Samples
	dst.Avg = total / float64(dst.Samples)
	if dst.Source == "" {
		dst.Source = src.Source
	} else if src.Source != "" && dst.Source != src.Source {
		dst.Source = "mixed"
	}
	if src.Target > 0 {
		dst.Target = src.Target
	}
	if src.WorstFrameMS > dst.WorstFrameMS {
		dst.WorstFrameMS = src.WorstFrameMS
	}
	dst.Overruns += src.Overruns
	dst.FrameSamples += src.FrameSamples
}

func PnLBySession(sessions []parser.Session) []PnLGroup {
	var out []PnLGroup
	for _, s := range sessions {
		g := pnlFromTrades(s.Trades, s.DurationSec)
		if g.Cost == 0 && g.Sale == 0 && !hasVirtual(s.Trades) {
			continue
		}
		g.Key = s.ID
		g.SessionID = s.ID
		g.Day = SessionDay(s)
		g.StartedAt = parser.JSONTime(s.StartedAt)
		g.EndedAt = parser.JSONTime(s.EndedAt)
		g.Locations = uniqueLocations(s.Trades)
		out = append(out, g)
	}
	return out
}

func PnLBySessionHour(sessions []parser.Session) []PnLGroup {
	return PnLBySession(sessions)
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
		if g.Cost == 0 && g.Sale == 0 && !hasVirtual(b.trades) {
			continue
		}
		g.Key = day
		g.Day = day
		out = append(out, g)
	}
	return out
}

// TradeRuns groups buys and the matching sells of those goods into round trips.
// A run starts at the first buy after the previous run closed and ends at the
// last sell that clears the bought commodities.
func TradeRuns(sessions []parser.Session) []TradeRun {
	var out []TradeRun
	for _, s := range sessions {
		out = append(out, runsForSession(s)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt > out[j].StartedAt })
	return out
}

func runsForSession(s parser.Session) []TradeRun {
	trades := append([]parser.Trade(nil), s.Trades...)
	sort.Slice(trades, func(i, j int) bool { return trades[i].At.Before(trades[j].At) })
	var out []TradeRun
	var cur []parser.Trade
	held := map[string]float64{}
	flush := func() {
		if len(cur) == 0 {
			return
		}
		start, end := cur[0].At, cur[len(cur)-1].At
		dur := int64(end.Sub(start).Seconds())
		if dur < 1 {
			dur = 1
		}
		g := pnlFromTrades(cur, dur)
		out = append(out, TradeRun{
			SessionID:   s.ID,
			Day:         parser.LocalDay(start),
			StartedAt:   parser.JSONTime(start),
			EndedAt:     parser.JSONTime(end),
			DurationSec: dur,
			Cost:        g.Cost,
			Sale:        g.Sale,
			Profit:      g.Profit,
			Margin:      g.Margin,
			BuySCU:      g.BuySCU,
			SellSCU:     g.SellSCU,
			AUECPerHour: g.AUECPerHour,
			Locations:   uniqueLocations(cur),
			Commodities: g.Commodities,
		})
		cur = nil
		held = map[string]float64{}
	}
	for _, t := range trades {
		if t.Side == "buy" {
			if len(cur) > 0 && allSold(held) {
				flush()
			}
			cur = append(cur, t)
			held[t.Commodity] += t.SCU
			continue
		}
		if len(cur) == 0 {
			if t.Virtual {
				cur = append(cur, t)
				flush()
			}
			continue
		}
		cur = append(cur, t)
		held[t.Commodity] -= t.SCU
		if allSold(held) {
			flush()
		}
	}
	flush()
	return out
}

func allSold(held map[string]float64) bool {
	for _, v := range held {
		if v > 0.05 {
			return false
		}
	}
	return len(held) > 0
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
	if g.Cost > 0 {
		g.Margin = float64(g.Profit) / float64(g.Cost)
	}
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

func hasVirtual(trades []parser.Trade) bool {
	for _, t := range trades {
		if t.Virtual {
			return true
		}
	}
	return false
}

func SessionPnL(s parser.Session) PnLGroup {
	g := pnlFromTrades(s.Trades, s.DurationSec)
	g.Key = s.ID
	g.SessionID = s.ID
	g.Day = SessionDay(s)
	return g
}

// NormalizeBy maps profit-view names onto the two supported modes.
// session-hour and trade-hour remain accepted aliases.
func NormalizeBy(by string) string {
	switch by {
	case "trade", "trade-hour":
		return "trade"
	default:
		return "session"
	}
}

func PnLView(sessions []parser.Session, by string) any {
	if NormalizeBy(by) == "trade" {
		return TradeRuns(sessions)
	}
	return PnLBySession(sessions)
}

func uniqueLocations(trades []parser.Trade) []string {
	ordered := append([]parser.Trade(nil), trades...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].At.Before(ordered[j].At) })
	seen := map[string]bool{}
	var out []string
	for _, t := range ordered {
		loc := t.Location
		if loc == "" {
			continue
		}
		if seen[loc] {
			continue
		}
		seen[loc] = true
		out = append(out, loc)
	}
	return out
}
