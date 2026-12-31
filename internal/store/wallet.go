package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/wallet"
)

// RecordUEC stores one telemetry wallet sample and rematches only pending contract windows.
// It does not touch import fingerprints.
func (s *Store) RecordUEC(sessionID string, at time.Time, balance int64) error {
	if sessionID == "" {
		return nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	at = at.UTC()
	prev, err := s.latestSampleAt(sessionID)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`INSERT INTO uec_samples (session_id, at, balance) VALUES (?,?,?)`,
		sessionID, fmtTime(at), balance); err != nil {
		return err
	}
	return s.rematchPending(sessionID, prev, at)
}

func (s *Store) latestSampleAt(sessionID string) (time.Time, error) {
	var at sql.NullString
	err := s.db.QueryRow(`SELECT at FROM uec_samples WHERE session_id=? ORDER BY at DESC, id DESC LIMIT 1`, sessionID).Scan(&at)
	if err == sql.ErrNoRows {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	return parseTime(at.String), nil
}

// ApplyWallet rematches every mission. Used after a parser write, when stored amounts were reset.
func (s *Store) ApplyWallet(sessionID string) error {
	latest, err := s.latestSampleAt(sessionID)
	if err != nil {
		return err
	}
	return s.rematch(sessionID, time.Time{}, latest, false)
}

// rematchPending updates missions whose settle window is still open, or that this sample just closed.
func (s *Store) rematchPending(sessionID string, prev, latest time.Time) error {
	return s.rematch(sessionID, prev, latest, true)
}

func (s *Store) rematch(sessionID string, prev, latest time.Time, pendingOnly bool) error {
	missions, err := s.missionMoney(sessionID)
	if err != nil {
		return err
	}
	var todo []parser.Mission
	for _, m := range missions {
		if !pendingOnly || missionPending(m, prev, latest) {
			todo = append(todo, m)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	from, to := sampleRange(todo)
	var samples []wallet.Sample
	if !from.IsZero() && !to.IsZero() {
		samples, err = s.uecSamplesBetween(sessionID, from, to)
	}
	if err != nil {
		return err
	}
	moves, err := s.walletMoves(sessionID)
	if err != nil {
		return err
	}
	for i := range todo {
		m := todo[i]
		applyMissionMatch(&m, samples, moves)
		if err := s.overlayManual(&m); err != nil {
			return err
		}
		if err := s.saveMissionMoney(sessionID, &m); err != nil {
			return err
		}
	}
	return nil
}

func missionPending(m parser.Mission, prev, latest time.Time) bool {
	if costPending(m, prev, latest) {
		return true
	}
	return payoutPending(m, prev, latest)
}

func costPending(m parser.Mission, prev, latest time.Time) bool {
	if m.AcceptedAt.IsZero() {
		return false
	}
	if m.CostSource == "api" || m.CostSource == "ambiguous" || m.CostSource == "manual" {
		return false
	}
	end := wallet.WindowEnd(m.AcceptedAt, wallet.SettleWindow)
	if latest.Before(end) {
		return true
	}
	// Rematch once when a sample first reaches the window end.
	return prev.IsZero() || prev.Before(end)
}

func payoutPending(m parser.Mission, prev, latest time.Time) bool {
	if m.Status != "completed" || m.EndedAt.IsZero() {
		return false
	}
	if m.PayoutSource == "log" || m.PayoutSource == "api" || m.PayoutSource == "ambiguous" {
		return false
	}
	end := wallet.WindowEnd(m.EndedAt, wallet.SettleWindow)
	if latest.Before(end) {
		return true
	}
	return prev.IsZero() || prev.Before(end)
}

func sampleRange(missions []parser.Mission) (time.Time, time.Time) {
	var from, to time.Time
	note := func(at time.Time) {
		if at.IsZero() {
			return
		}
		start := at.Add(-wallet.BaselineMaxAge)
		end := wallet.WindowEnd(at, wallet.SettleWindow).Add(wallet.BaselineMaxAge)
		if from.IsZero() || start.Before(from) {
			from = start
		}
		if to.IsZero() || end.After(to) {
			to = end
		}
	}
	for _, m := range missions {
		note(m.AcceptedAt)
		if m.Status == "completed" {
			note(m.EndedAt)
		}
	}
	return from, to
}

func applyMissionMatch(m *parser.Mission, samples []wallet.Sample, moves []wallet.Move) {
	cost := wallet.MatchCost(samples, m.AcceptedAt, m.ID, moves, wallet.SettleWindow, time.Time{})
	m.ContractCostAUEC = cost.Amount
	m.CostSource = cost.Source
	var pay wallet.Outcome
	if m.Status == "completed" && !m.EndedAt.IsZero() {
		award := m.RewardAUEC
		pay = wallet.MatchPayout(samples, m.EndedAt, m.ID, moves, wallet.SettleWindow, time.Time{}, award, award > 0)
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
}

func (s *Store) missionMoney(sessionID string) ([]parser.Mission, error) {
	rows, err := s.db.Query(`SELECT mission_id, status, accepted_at, ended_at, reward_auec, cost_source, payout_source
		FROM missions WHERE session_id=?`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []parser.Mission
	for rows.Next() {
		var m parser.Mission
		var acc, end, costSrc, paySrc sql.NullString
		if err := rows.Scan(&m.ID, &m.Status, &acc, &end, &m.RewardAUEC, &costSrc, &paySrc); err != nil {
			return nil, err
		}
		m.AcceptedAt = parseTime(acc.String)
		m.EndedAt = parseTime(end.String)
		m.CostSource = costSrc.String
		m.PayoutSource = paySrc.String
		out = append(out, m)
	}
	return out, rows.Err()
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

func (s *Store) uecSamplesBetween(sessionID string, from, to time.Time) ([]wallet.Sample, error) {
	rows, err := s.db.Query(`SELECT at, balance FROM uec_samples WHERE session_id=? AND at>=? AND at<=? ORDER BY at, id`,
		sessionID, fmtTime(from), fmtTime(to))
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
	m, _, err := s.findMission(missionID, kind)
	if err != nil {
		return err
	}
	if kind == "cost" && (m.ContractCostAUEC == nil || m.CostSource == "ambiguous" || m.CostSource == "no api" || m.CostSource == "") {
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

func (s *Store) findMission(missionID, kind string) (parser.Mission, string, error) {
	var sid string
	var err error
	if kind == "payout" {
		err = s.db.QueryRow(`SELECT session_id FROM missions WHERE mission_id=? AND status='completed' AND ended_at IS NOT NULL AND ended_at != ''
			ORDER BY ended_at DESC LIMIT 1`, missionID).Scan(&sid)
	} else {
		err = s.db.QueryRow(`SELECT session_id FROM missions WHERE mission_id=? AND accepted_at IS NOT NULL AND accepted_at != ''
			ORDER BY accepted_at ASC LIMIT 1`, missionID).Scan(&sid)
	}
	if err != nil {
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
			if !m.AcceptedAt.IsZero() {
				prev, ok := accepted[m.ID]
				if !ok || m.AcceptedAt.Before(prev.m.AcceptedAt) {
					accepted[m.ID] = loc{i, m}
				}
			}
			if m.Status == "completed" && !m.EndedAt.IsZero() {
				prev, ok := completed[m.ID]
				if !ok || m.EndedAt.After(prev.m.EndedAt) {
					completed[m.ID] = loc{i, m}
				}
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

func (s *Store) overlayManual(m *parser.Mission) error {
	// Completion-only rows have no acceptance time. The manual cost belongs on the acceptance row.
	if m.AcceptedAt.IsZero() {
		return nil
	}
	var amount int64
	err := s.db.QueryRow(`SELECT amount FROM manual_costs WHERE mission_id=?`, m.ID).Scan(&amount)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	m.ContractCostAUEC = &amount
	m.CostSource = "manual"
	m.NetAUEC = nil
	if m.PayoutAUEC != nil {
		n := *m.PayoutAUEC - amount
		m.NetAUEC = &n
	}
	return nil
}

// SetManualCost stores a user-entered contract cost on the acceptance row.
// A later wallet rematch does not replace it.
func (s *Store) SetManualCost(missionID string, amount int64) error {
	if missionID == "" {
		return fmt.Errorf("mission id is required")
	}
	if amount < 0 {
		return fmt.Errorf("amount must be zero or more")
	}
	_, sid, err := s.findMission(missionID, "cost")
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO manual_costs (mission_id, amount, updated_at) VALUES (?,?,?)
		ON CONFLICT(mission_id) DO UPDATE SET amount=excluded.amount, updated_at=excluded.updated_at`,
		missionID, amount, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	// Touch only cost fields. Net uses the payout currently stored, so a concurrent
	// telemetry match cannot be overwritten by a stale snapshot.
	if _, err := tx.Exec(`UPDATE missions SET contract_cost_auec=?, cost_source='manual',
		net_auec=CASE WHEN payout_auec IS NULL THEN NULL ELSE payout_auec - ? END
		WHERE session_id=? AND mission_id=? AND accepted_at IS NOT NULL AND accepted_at != ''`,
		amount, amount, sid, missionID); err != nil {
		return err
	}
	return tx.Commit()
}

// ClearManualCost removes a manual cost and restores the matched or unknown value.
// If that cost was in trade P&L and the restored value is unknown, the P&L entry is removed.
func (s *Store) ClearManualCost(missionID string) error {
	if _, err := s.db.Exec(`DELETE FROM manual_costs WHERE mission_id=?`, missionID); err != nil {
		return err
	}
	_, sid, err := s.findMission(missionID, "cost")
	if err != nil {
		return err
	}
	if err := s.ApplyWallet(sid); err != nil {
		return err
	}
	m, _, err := s.findMission(missionID, "cost")
	if err != nil {
		return err
	}
	if m.ContractCostAUEC == nil || m.CostSource == "ambiguous" || m.CostSource == "no api" || m.CostSource == "" {
		return s.RemoveContractPnL(missionID, "cost")
	}
	return nil
}

func splitPick(key string) (string, string, bool) {
	for i := 0; i < len(key); i++ {
		if key[i] == 0 {
			return key[:i], key[i+1:], true
		}
	}
	return "", "", false
}
