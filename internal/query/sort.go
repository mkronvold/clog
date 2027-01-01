package query

import (
	"sort"
	"strings"
)

// SortServers orders shard rows. Missing values ("no api", no FPS, no frame stats)
// always sort last, regardless of direction. Unknown columns fall back to joins.
func SortServers(rows []ServerRow, column string, desc bool) {
	col := strings.ToLower(strings.TrimSpace(column))
	if col == "" {
		col = "last"
		desc = true
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		am, bm := serverMissing(a, col), serverMissing(b, col)
		if am != bm {
			return !am && bm
		}
		cmp := compareServer(a, b, col)
		if cmp == 0 {
			return a.Shard < b.Shard
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
}

func serverMissing(r ServerRow, col string) bool {
	switch col {
	case "name", "shard_name":
		return r.ShardName == nil || *r.ShardName == "" || r.ShardNameSource == "no api"
	case "fps", "server_fps":
		return r.ServerFPS.Samples == 0
	case "frame", "frame_time", "worst", "worst_frame_ms":
		return r.ServerFPS.FrameSamples == 0
	case "overruns", "overrun":
		return r.ServerFPS.FrameSamples == 0
	case "last", "last_joined":
		return r.LastJoined == ""
	case "source":
		return r.ServerFPS.Source == "" || r.ServerFPS.Source == "no api" || r.ServerFPS.Samples == 0
	case "version":
		return r.Version == ""
	case "build":
		return r.Build == ""
	default:
		return false
	}
}

func compareServer(a, b ServerRow, col string) int {
	switch col {
	case "shard":
		return strings.Compare(strings.ToLower(a.Shard), strings.ToLower(b.Shard))
	case "name", "shard_name":
		an, bn := "", ""
		if a.ShardName != nil {
			an = *a.ShardName
		}
		if b.ShardName != nil {
			bn = *b.ShardName
		}
		return strings.Compare(strings.ToLower(an), strings.ToLower(bn))
	case "region":
		return strings.Compare(strings.ToLower(a.Region), strings.ToLower(b.Region))
	case "joins":
		return cmpInt(a.Joins, b.Joins)
	case "time", "duration":
		return cmpInt64(a.TotalSec, b.TotalSec)
	case "last", "last_joined":
		return strings.Compare(a.LastJoined, b.LastJoined)
	case "fps", "server_fps":
		return cmpFloat(a.ServerFPS.Avg, b.ServerFPS.Avg)
	case "frame", "frame_time", "worst", "worst_frame_ms":
		return cmpFloat(a.ServerFPS.WorstFrameMS, b.ServerFPS.WorstFrameMS)
	case "overruns", "overrun":
		return cmpInt(a.ServerFPS.Overruns, b.ServerFPS.Overruns)
	case "source":
		return strings.Compare(a.ServerFPS.Source, b.ServerFPS.Source)
	case "version":
		return strings.Compare(a.Version, b.Version)
	case "build":
		return strings.Compare(a.Build, b.Build)
	default:
		return cmpInt(a.Joins, b.Joins)
	}
}

// SortMissions orders mission rows. Missing cost, payout, or net always sort last.
func SortMissions(rows []MissionRow, column string, desc bool) {
	col := strings.ToLower(strings.TrimSpace(column))
	if col == "" {
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		am, bm := missionMissing(a, col), missionMissing(b, col)
		if am != bm {
			return !am && bm
		}
		if am && bm {
			return a.ID < b.ID
		}
		cmp := compareMission(a, b, col)
		if cmp == 0 {
			return a.ID < b.ID
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
}

func missionMissing(r MissionRow, col string) bool {
	switch col {
	case "cost":
		return r.ContractCostAUEC == nil
	case "payout", "reward":
		return r.PayoutAUEC == nil
	case "net":
		return r.NetAUEC == nil
	default:
		return false
	}
}

func compareMission(a, b MissionRow, col string) int {
	switch col {
	case "cost":
		return cmpInt64(*a.ContractCostAUEC, *b.ContractCostAUEC)
	case "payout", "reward":
		return cmpInt64(*a.PayoutAUEC, *b.PayoutAUEC)
	case "net":
		return cmpInt64(*a.NetAUEC, *b.NetAUEC)
	case "status":
		return strings.Compare(a.Status, b.Status)
	case "title":
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	default:
		return 0
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}
