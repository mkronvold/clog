// Package wallet matches telemetry uec_balance samples to contract accepts and payouts.
package wallet

import "time"

// SettleWindow is how long after an accept or completion clog waits for the
// wallet to move. Tests pass this explicitly; production uses this default.
const SettleWindow = 10 * time.Second

// BaselineMaxAge is the oldest pre-event sample that still counts as continuous
// telemetry. A larger gap means the wallet before the event is unknown.
const BaselineMaxAge = 3 * time.Second

// Sample is one persisted uec_balance reading.
type Sample struct {
	At      time.Time
	Balance int64
}

// Move is a log event that can change the wallet or mark a contract boundary.
type Move struct {
	At        time.Time
	Kind      string // accept, complete, trade, shop, insurance, award
	MissionID string
	Delta     int64 // signed wallet change when Known: spend negative, income positive
	Known     bool
	Award     int64
}

// Outcome is the matched cost or payout for one mission event.
type Outcome struct {
	Amount    *int64
	Source    string // api, log, no api, ambiguous
	APIAmount *int64
	Mismatch  bool
}

func i64(v int64) *int64 { return &v }

func noAPI() Outcome { return Outcome{Source: "no api"} }

func ambiguous() Outcome { return Outcome{Source: "ambiguous"} }

// MatchCost attributes a contract accept to a wallet drop inside the settle window.
func MatchCost(samples []Sample, at time.Time, missionID string, moves []Move, window time.Duration, now time.Time) Outcome {
	return match(samples, at, missionID, moves, window, false, 0, false)
}

// MatchPayout attributes a completion to a wallet rise. An Awarded amount in the
// window wins over the API delta; a disagreement is kept on the log value.
func MatchPayout(samples []Sample, at time.Time, missionID string, moves []Move, window time.Duration, now time.Time, award int64, hasAward bool) Outcome {
	return match(samples, at, missionID, moves, window, true, award, hasAward)
}

func match(samples []Sample, at time.Time, missionID string, moves []Move, window time.Duration, payout bool, award int64, hasAward bool) Outcome {
	if window <= 0 {
		window = SettleWindow
	}
	api := apiDelta(samples, at, missionID, moves, window, payout)
	if payout && hasAward {
		out := Outcome{Amount: i64(award), Source: "log"}
		if api.Source == "api" && api.Amount != nil {
			out.APIAmount = api.Amount
			if *api.Amount != award {
				out.Mismatch = true
			}
		}
		return out
	}
	return api
}

func apiDelta(samples []Sample, at time.Time, missionID string, moves []Move, window time.Duration, payout bool) Outcome {
	if len(samples) == 0 || at.IsZero() {
		return noAPI()
	}
	base, ok := balanceBefore(samples, at)
	if !ok {
		return noAPI()
	}
	end := at.Add(window)
	// Coverage comes only from a sample that reaches the window endpoint.
	// Wall-clock time is not a substitute for an observation.
	if !windowCovered(samples, end) {
		return noAPI()
	}
	settled, ok := balanceThrough(samples, at, end, base)
	if !ok {
		return noAPI()
	}
	adjust, blocked := interferers(moves, at, end, missionID, payout)
	if blocked {
		return ambiguous()
	}
	observed := settled - base
	adjusted := observed - adjust
	if payout {
		if adjusted > 0 {
			return Outcome{Amount: i64(adjusted), Source: "api", APIAmount: i64(adjusted)}
		}
		if adjusted == 0 {
			return Outcome{Amount: i64(0), Source: "api", APIAmount: i64(0)}
		}
		return ambiguous()
	}
	if adjusted < 0 {
		return Outcome{Amount: i64(-adjusted), Source: "api"}
	}
	if adjusted == 0 {
		return Outcome{Amount: i64(0), Source: "api"}
	}
	return ambiguous()
}

func balanceBefore(samples []Sample, at time.Time) (int64, bool) {
	var bal int64
	var seen time.Time
	found := false
	for _, s := range samples {
		if s.At.After(at) {
			break
		}
		bal = s.Balance
		seen = s.At
		found = true
	}
	if !found || at.Sub(seen) > BaselineMaxAge {
		return 0, false
	}
	return bal, true
}

func windowCovered(samples []Sample, end time.Time) bool {
	for _, s := range samples {
		if s.At.Before(end) {
			continue
		}
		// The sample must land on the endpoint or shortly after it, not after a later reconnect.
		if s.At.Sub(end) <= BaselineMaxAge {
			return true
		}
	}
	return false
}

// balanceThrough returns the settled balance at the window end: the last sample
// after the event and at or before end. A later sample only proves coverage.
func balanceThrough(samples []Sample, at, end time.Time, base int64) (int64, bool) {
	bal := base
	for _, s := range samples {
		if !s.At.After(at) {
			continue
		}
		if s.At.After(end) {
			break
		}
		bal = s.Balance
	}
	return bal, true
}

// interferers returns the signed wallet change to subtract. blocked means an
// overlapping event has no exact amount, so the delta must not be guessed.
func interferers(moves []Move, at, end time.Time, missionID string, payout bool) (adjust int64, blocked bool) {
	for _, m := range moves {
		if !m.At.After(at) || m.At.After(end) {
			continue
		}
		switch m.Kind {
		case "accept", "complete":
			if m.MissionID != "" && m.MissionID == missionID {
				continue
			}
			return 0, true
		case "award":
			// The payout's own award is the amount being checked, not an offset.
			if payout && m.MissionID != "" && m.MissionID == missionID {
				continue
			}
			adjust += m.Award
		case "trade", "shop", "insurance":
			if !m.Known {
				return 0, true
			}
			adjust += m.Delta
		}
	}
	return adjust, false
}

// WindowEnd is the settle deadline for an event.
func WindowEnd(at time.Time, window time.Duration) time.Time {
	if window <= 0 {
		window = SettleWindow
	}
	return at.Add(window)
}
