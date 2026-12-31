package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/wallet"
)

// RecordUEC stores one telemetry wallet sample and rematches contract costs and payouts.
// It does not touch import fingerprints.
func (s *Store) RecordUEC(sessionID string, at time.Time, balance int64) error {
	if sessionID == "" {
		return nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if _, err := s.db.Exec(`INSERT INTO uec_samples (session_id, at, balance) VALUES (?,?,?)`,
		sessionID, fmtTime(at.UTC()), balance); err != nil {
		return err
	}
	return s.ApplyWallet(sessionID)
}

// ApplyWallet rematches mission cost and payout from stored uec samples and log moves.
func (s *Store) ApplyWallet(sessionID string) error {
	sess, err := s.GetSession(sessionID)
	if err != nil || sess == nil {
		return err
	}
	samples, err := s.uecSamples(sessionID)
	if err != nil {
		return err
	}
	moves, err := s.walletMoves(sessionID)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if n := len(samples); n > 0 && samples[n-1].At.After(now) {
		now = samples[n-1].At
	}
	for i := range sess.Missions {
		m := &sess.Missions[i]
		cost := wallet.MatchCost(samples, m.AcceptedAt, m.ID, moves, wallet.SettleWindow, now)
		m.ContractCostAUEC = cost.Amount
		m.CostSource = cost.Source
		var pay wallet.Outcome
		if m.Status == "completed" && !m.EndedAt.IsZero() {
			award := m.RewardAUEC
			pay = wallet.MatchPayout(samples, m.EndedAt, m.ID, moves, wallet.SettleWindow, now, award, award > 0)
		} else if m.RewardAUEC > 0 {
			pay = wallet.Outcome{Amount: ptr(m.RewardAUEC), Source: "log"}
		} else {
			pay = wallet.Outcome{Source: "no api"}
		}
		m.PayoutAUEC = pay.Amount
		m.PayoutSource = pay.Source
		m.PayoutAPIAUEC = pay.APIAmount
		m.PayoutMismatch = pay.Mismatch
		m.NetAUEC = nil
		if m.ContractCostAUEC != nil && m.PayoutAUEC != nil {
			n := *m.PayoutAUEC - *m.ContractCostAUEC
			m.NetAUEC = &n
		}
		if err := s.saveMissionMoney(sessionID, m); err != nil {
			return err
		}
	}
	return nil
}

func ptr(v int64) *int64 { return &v }

func (s *Store) saveMissionMoney(sessionID string, m *parser.Mission) error {
	_, err := s.db.Exec(`UPDATE missions SET contract_cost_auec=?, payout_auec=?, net_auec=?, cost_source=?, payout_source=?, payout_api_auec=?, payout_mismatch=?
		WHERE session_id=? AND mission_id=?`,
		nullInt(m.ContractCostAUEC), nullInt(m.PayoutAUEC), nullInt(m.NetAUEC), m.CostSource, m.PayoutSource, nullInt(m.PayoutAPIAUEC), boolToInt(m.PayoutMismatch),
		sessionID, m.ID)
	return err
}

func nullInt(v *int64) any {
	if v == nil {
		return nil
	}
	return *v
}

func (s *Store) uecSamples(sessionID string) ([]wallet.Sample, error) {
	rows, err := s.db.Query(`SELECT at, balance FROM uec_samples WHERE session_id=? ORDER BY at, id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []wallet.Sample
	for rows.Next() {
		var at string
		var bal int64
		if err := rows.Scan(&at, &bal); err != nil {
			return nil, err
		}
		out = append(out, wallet.Sample{At: parseTime(at), Balance: bal})
	}
	return out, rows.Err()
}

func (s *Store) walletMoves(sessionID string) ([]wallet.Move, error) {
	rows, err := s.db.Query(`SELECT at, kind, mission_id, delta, known, award FROM wallet_moves WHERE session_id=? ORDER BY at, id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []wallet.Move
	for rows.Next() {
		var at, kind, mid sql.NullString
		var delta, award int64
		var known int
		if err := rows.Scan(&at, &kind, &mid, &delta, &known, &award); err != nil {
			return nil, err
		}
		out = append(out, wallet.Move{
			At: parseTime(at.String), Kind: kind.String, MissionID: mid.String,
			Delta: delta, Known: known == 1, Award: award,
		})
	}
	return out, rows.Err()
}

// ContractPick is one mission cost or payout the user added to trade P&L.
type ContractPick struct {
	MissionID string `json:"mission_id"`
	Kind      string `json:"kind"`
}

func (s *Store) AddContractPnL(missionID, kind string) error {
	if kind != "cost" && kind != "payout" {
		return fmt.Errorf("kind must be cost or payout")
	}
	m, _, err := s.findMission(missionID)
	if err != nil {
		return err
	}
	if kind == "cost" && (m.ContractCostAUEC == nil || m.CostSource == "ambiguous" || m.CostSource == "no api") {
		return fmt.Errorf("mission %s has no known contract cost", missionID)
	}
	if kind == "payout" && (m.PayoutAUEC == nil || m.PayoutSource == "ambiguous" || m.PayoutSource == "no api") {
		return fmt.Errorf("mission %s has no known payout", missionID)
	}
	_, err = s.db.Exec(`INSERT INTO contract_pnl (mission_id, kind, added_at) VALUES (?,?,?)
		ON CONFLICT(mission_id, kind) DO NOTHING`, missionID, kind, time.Now().UTC().Format(time.RFC3339))
	return err
}

func (s *Store) RemoveContractPnL(missionID, kind string) error {
	if kind != "cost" && kind != "payout" {
		return fmt.Errorf("kind must be cost or payout")
	}
	_, err := s.db.Exec(`DELETE FROM contract_pnl WHERE mission_id=? AND kind=?`, missionID, kind)
	return err
}

func (s *Store) ContractPicks() (map[string]bool, error) {
	rows, err := s.db.Query(`SELECT mission_id, kind FROM contract_pnl`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id, kind string
		if err := rows.Scan(&id, &kind); err != nil {
			return nil, err
		}
		out[id+"\x00"+kind] = true
	}
	return out, rows.Err()
}

func (s *Store) findMission(missionID string) (parser.Mission, string, error) {
	row := s.db.QueryRow(`SELECT session_id FROM missions WHERE mission_id=? ORDER BY accepted_at LIMIT 1`, missionID)
	var sid string
	if err := row.Scan(&sid); err != nil {
		return parser.Mission{}, "", fmt.Errorf("mission %s not found", missionID)
	}
	sess, err := s.GetSession(sid)
	if err != nil {
		return parser.Mission{}, "", err
	}
	for _, m := range sess.Missions {
		if m.ID == missionID {
			return m, sid, nil
		}
	}
	return parser.Mission{}, "", fmt.Errorf("mission %s not found", missionID)
}

// AttachContractPnL adds saved virtual contract trades to the sessions they belong to.
// Costs go to the session where the mission was accepted; payouts go to the session where it completed.
func AttachContractPnL(sessions []parser.Session, picks map[string]bool) []parser.Session {
	type loc struct {
		sess int
		m    parser.Mission
	}
	accepted := map[string]loc{}
	completed := map[string]loc{}
	for i, s := range sessions {
		for _, m := range s.Missions {
			if _, ok := accepted[m.ID]; !ok {
				accepted[m.ID] = loc{i, m}
			}
			if m.Status == "completed" {
				completed[m.ID] = loc{i, m}
			}
		}
	}
	for key := range picks {
		id, kind, ok := splitPick(key)
		if !ok {
			continue
		}
		if kind == "cost" {
			hit, ok := accepted[id]
			if !ok || hit.m.ContractCostAUEC == nil {
				continue
			}
			sessions[hit.sess].Trades = append(sessions[hit.sess].Trades, parser.Trade{
				At: hit.m.AcceptedAt, Side: "buy", Commodity: "Contract", AUEC: *hit.m.ContractCostAUEC,
				Location: hit.m.Title, Virtual: true, MissionID: id, Kind: "cost",
			})
			continue
		}
		hit, ok := completed[id]
		if !ok {
			hit, ok = accepted[id]
		}
		if !ok || hit.m.PayoutAUEC == nil {
			continue
		}
		at := hit.m.EndedAt
		if at.IsZero() {
			at = hit.m.AcceptedAt
		}
		sessions[hit.sess].Trades = append(sessions[hit.sess].Trades, parser.Trade{
			At: at, Side: "sell", Commodity: "Contract", AUEC: *hit.m.PayoutAUEC,
			Location: hit.m.Title, Virtual: true, MissionID: id, Kind: "payout",
		})
	}
	return sessions
}

func splitPick(key string) (string, string, bool) {
	for i := 0; i < len(key); i++ {
		if key[i] == 0 {
			return key[:i], key[i+1:], true
		}
	}
	return "", "", false
}
