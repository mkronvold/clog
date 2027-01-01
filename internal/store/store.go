package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/mkronvold/clog/internal/parser"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	_, err := s.db.Exec(`
CREATE TABLE IF NOT EXISTS sessions (
  id TEXT PRIMARY KEY,
  source_path TEXT,
  source_name TEXT,
  session_uuid TEXT,
  started_at TEXT,
  ended_at TEXT,
  duration_sec INTEGER,
  local_offset_sec INTEGER,
  build TEXT,
  version TEXT,
  branch TEXT,
  channel TEXT,
  ended TEXT,
  quit_reason TEXT,
  player TEXT,
  system_json TEXT,
  perf_json TEXT,
  server_fps_json TEXT
);
CREATE TABLE IF NOT EXISTS shards (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT,
  shard TEXT,
  region TEXT,
  region_name TEXT,
  joined_at TEXT,
  left_at TEXT,
  duration_sec INTEGER,
  address TEXT,
  port INTEGER,
  again INTEGER,
  reuse_count INTEGER,
  server_fps_json TEXT
);
CREATE TABLE IF NOT EXISTS disconnects (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT,
  at TEXT,
  code INTEGER,
  reason TEXT,
  gamerules TEXT,
  remote INTEGER,
  message TEXT
);
CREATE TABLE IF NOT EXISTS trades (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT,
  at TEXT,
  side TEXT,
  commodity TEXT,
  guid TEXT,
  scu REAL,
  auec INTEGER,
  shop TEXT,
  location TEXT
);
CREATE TABLE IF NOT EXISTS missions (
  session_id TEXT,
  mission_id TEXT,
  title_raw TEXT,
  title TEXT,
  status TEXT,
  accepted_at TEXT,
  ended_at TEXT,
  reward_auec INTEGER,
  xp INTEGER,
  PRIMARY KEY (session_id, mission_id)
);
CREATE TABLE IF NOT EXISTS awards (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT,
  at TEXT,
  auec INTEGER,
  mission_id TEXT
);
CREATE TABLE IF NOT EXISTS imports (
  path TEXT PRIMARY KEY,
  session_id TEXT,
  imported_at TEXT,
  size INTEGER,
  mtime INTEGER,
  byte_offset INTEGER
);
CREATE INDEX IF NOT EXISTS idx_sessions_started ON sessions(started_at);
CREATE INDEX IF NOT EXISTS idx_shards_session ON shards(session_id);
CREATE INDEX IF NOT EXISTS idx_trades_session ON trades(session_id);
CREATE INDEX IF NOT EXISTS idx_missions_session ON missions(session_id);
`)
	if err != nil {
		return err
	}
	s.addColumn("sessions", "server_fps_json", "TEXT")
	s.addColumn("sessions", "popmgr_fps_json", "TEXT")
	s.addColumn("shards", "server_fps_json", "TEXT")
	s.addColumn("shards", "popmgr_fps_json", "TEXT")
	s.addColumn("shards", "shard_name", "TEXT")
	s.addColumn("shards", "shard_name_source", "TEXT")
	s.addColumn("imports", "size", "INTEGER")
	s.addColumn("imports", "mtime", "INTEGER")
	s.addColumn("imports", "byte_offset", "INTEGER")
	s.addColumn("imports", "parser_rev", "INTEGER")
	s.addColumn("missions", "contract_cost_auec", "INTEGER")
	s.addColumn("missions", "payout_auec", "INTEGER")
	s.addColumn("missions", "net_auec", "INTEGER")
	s.addColumn("missions", "cost_source", "TEXT")
	s.addColumn("missions", "payout_source", "TEXT")
	s.addColumn("missions", "payout_api_auec", "INTEGER")
	s.addColumn("missions", "payout_mismatch", "INTEGER")
	_, err = s.db.Exec(`
CREATE TABLE IF NOT EXISTS uec_samples (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT,
  at TEXT,
  balance INTEGER
);
CREATE INDEX IF NOT EXISTS idx_uec_session ON uec_samples(session_id, at);
CREATE TABLE IF NOT EXISTS wallet_moves (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT,
  at TEXT,
  kind TEXT,
  mission_id TEXT,
  delta INTEGER,
  known INTEGER,
  award INTEGER
);
CREATE INDEX IF NOT EXISTS idx_wallet_session ON wallet_moves(session_id, at);
CREATE TABLE IF NOT EXISTS contract_pnl (
  mission_id TEXT,
  kind TEXT,
  added_at TEXT,
  PRIMARY KEY (mission_id, kind)
);
CREATE TABLE IF NOT EXISTS manual_costs (
  mission_id TEXT PRIMARY KEY,
  amount INTEGER NOT NULL,
  updated_at TEXT
);
CREATE TABLE IF NOT EXISTS hidden_rows (
  id TEXT PRIMARY KEY,
  hidden_at TEXT
);`)
	return err
}

// parserRev bumps when stored session/shard fields change in a way that
// requires reparsing unchanged log files (for example shard server FPS).
const parserRev = 4

func (s *Store) addColumn(table, col, typ string) {
	_, _ = s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " " + typ)
}

func (s *Store) UpsertSession(sess *parser.Session) error {
	return s.upsertSession(sess, true, true)
}

func (s *Store) upsertSession(sess *parser.Session, recompute, stampImport bool) error {
	s.mergeTelemetryFPS(sess)
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	sys, _ := json.Marshal(sess.System)
	perf, _ := json.Marshal(sess.Perf)
	sfps, _ := json.Marshal(sess.ServerFPS)
	pop, _ := json.Marshal(sess.PopMgrFPS)
	_, err = tx.Exec(`INSERT INTO sessions (
		id, source_path, source_name, session_uuid, started_at, ended_at, duration_sec, local_offset_sec,
		build, version, branch, channel, ended, quit_reason, player, system_json, perf_json, server_fps_json, popmgr_fps_json
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET
		source_path=excluded.source_path, source_name=excluded.source_name, session_uuid=excluded.session_uuid,
		started_at=excluded.started_at, ended_at=excluded.ended_at, duration_sec=excluded.duration_sec,
		local_offset_sec=excluded.local_offset_sec, build=excluded.build, version=excluded.version,
		branch=excluded.branch, channel=excluded.channel, ended=excluded.ended, quit_reason=excluded.quit_reason,
		player=excluded.player, system_json=excluded.system_json, perf_json=excluded.perf_json,
		server_fps_json=excluded.server_fps_json, popmgr_fps_json=excluded.popmgr_fps_json
	`, sess.ID, sess.SourcePath, sess.SourceName, sess.SessionUUID, fmtTime(sess.StartedAt), fmtTime(sess.EndedAt),
		sess.DurationSec, sess.LocalOffset, sess.Build, sess.Version, sess.Branch, sess.Channel, sess.Ended,
		sess.QuitReason, sess.Player, string(sys), string(perf), string(sfps), string(pop))
	if err != nil {
		return err
	}
	for _, table := range []string{"shards", "disconnects", "trades", "missions", "awards", "wallet_moves"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE session_id=?", sess.ID); err != nil {
			return err
		}
	}
	for _, sh := range sess.Shards {
		shFPS, _ := json.Marshal(sh.ServerFPS)
		shPop, _ := json.Marshal(sh.PopMgrFPS)
		nameSource := sh.ShardNameSource
		if sh.ShardName == "" || nameSource == "" || nameSource == "no api" {
			nameSource = "no api"
			sh.ShardName = ""
		}
		if _, err := tx.Exec(`INSERT INTO shards (session_id, shard, region, region_name, joined_at, left_at, duration_sec, address, port, again, reuse_count, server_fps_json, popmgr_fps_json, shard_name, shard_name_source)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, sess.ID, sh.Shard, sh.Region, sh.RegionName, fmtTime(sh.JoinedAt), fmtTime(sh.LeftAt),
			sh.DurationSec, sh.Address, sh.Port, boolToInt(sh.Again), 0, string(shFPS), string(shPop), sh.ShardName, nameSource); err != nil {
			return err
		}
	}
	for _, d := range sess.Disconnects {
		if _, err := tx.Exec(`INSERT INTO disconnects (session_id, at, code, reason, gamerules, remote, message)
			VALUES (?,?,?,?,?,?,?)`, sess.ID, fmtTime(d.At), d.Code, d.Reason, d.GameRules, boolToInt(d.Remote), d.Message); err != nil {
			return err
		}
	}
	for _, t := range sess.Trades {
		if _, err := tx.Exec(`INSERT INTO trades (session_id, at, side, commodity, guid, scu, auec, shop, location)
			VALUES (?,?,?,?,?,?,?,?,?)`, sess.ID, fmtTime(t.At), t.Side, t.Commodity, t.GUID, t.SCU, t.AUEC, t.Shop, t.Location); err != nil {
			return err
		}
	}
	for _, m := range sess.Missions {
		if _, err := tx.Exec(`INSERT INTO missions (session_id, mission_id, title_raw, title, status, accepted_at, ended_at, reward_auec, xp)
			VALUES (?,?,?,?,?,?,?,?,?)`, sess.ID, m.ID, m.TitleRaw, m.Title, m.Status, fmtTime(m.AcceptedAt), fmtTime(m.EndedAt), m.RewardAUEC, m.XP); err != nil {
			return err
		}
	}
	for _, a := range sess.Awards {
		if _, err := tx.Exec(`INSERT INTO awards (session_id, at, auec, mission_id) VALUES (?,?,?,?)`,
			sess.ID, fmtTime(a.At), a.AUEC, a.MissionID); err != nil {
			return err
		}
	}
	for _, mv := range sess.WalletMoves {
		if _, err := tx.Exec(`INSERT INTO wallet_moves (session_id, at, kind, mission_id, delta, known, award) VALUES (?,?,?,?,?,?,?)`,
			sess.ID, fmtTime(mv.At), mv.Kind, mv.MissionID, mv.Delta, boolToInt(mv.Known), mv.Award); err != nil {
			return err
		}
	}
	// Import metadata advances only after a parser-driven write. Telemetry
	// updates must leave size, mtime, and parser_rev alone so ImportPath still
	// reparses logs whose stored fields are behind the current parser.
	if stampImport {
		size, mtime := fileFingerprint(sess.SourcePath)
		if _, err := tx.Exec(`INSERT INTO imports (path, session_id, imported_at, size, mtime, byte_offset, parser_rev) VALUES (?,?,?,?,?,?,?)
			ON CONFLICT(path) DO UPDATE SET session_id=excluded.session_id, imported_at=excluded.imported_at,
			size=excluded.size, mtime=excluded.mtime, byte_offset=excluded.byte_offset, parser_rev=excluded.parser_rev`,
			sess.SourcePath, sess.ID, time.Now().UTC().Format(time.RFC3339), size, mtime, size, parserRev); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := s.ApplyWallet(sess.ID); err != nil {
		return err
	}
	if recompute {
		return s.recomputeAgain()
	}
	return nil
}

func (s *Store) mergeTelemetryFPS(sess *parser.Session) {
	prev, err := s.GetSession(sess.ID)
	if err != nil || prev == nil {
		return
	}
	if sess.PopMgrFPS.Samples == 0 && prev.PopMgrFPS.Samples > 0 {
		sess.PopMgrFPS = prev.PopMgrFPS
	}
	if keepPrevFPS(prev.ServerFPS, sess.ServerFPS) {
		sess.ServerFPS = prev.ServerFPS
	}
	for i := range sess.Shards {
		for _, old := range prev.Shards {
			if old.Shard == sess.Shards[i].Shard && old.JoinedAt.Equal(sess.Shards[i].JoinedAt) {
				if keepPrevFPS(old.ServerFPS, sess.Shards[i].ServerFPS) {
					sess.Shards[i].ServerFPS = old.ServerFPS
				}
				if sess.Shards[i].PopMgrFPS.Samples == 0 && old.PopMgrFPS.Samples > 0 {
					sess.Shards[i].PopMgrFPS = old.PopMgrFPS
				}
				if old.ShardName != "" && old.ShardNameSource == "telemetry" {
					sess.Shards[i].ShardName = old.ShardName
					sess.Shards[i].ShardNameSource = "telemetry"
				}
				break
			}
		}
	}
}

// keepPrevFPS preserves stored telemetry stats when a log reparse arrives with
// only log samples. A newer telemetry write is kept.
func keepPrevFPS(prev, next parser.FPSStats) bool {
	prevTele := prev.Source == "telemetry"
	nextTele := next.Source == "telemetry"
	if !prevTele {
		return false
	}
	if !nextTele {
		return true
	}
	return prev.Samples > next.Samples || prev.FrameSamples > next.FrameSamples
}

// RecordServerFPS folds a telemetry server-FPS sample into the latest session and its open shard.
func (s *Store) RecordServerFPS(sessionID, shard string, fps float64) error {
	return s.RecordTelemetry(sessionID, shard, "", fps, 0, 0, false)
}

// RecordTelemetry records a shard display name and, when hasServer is set, one server-frame sample.
func (s *Store) RecordTelemetry(sessionID, shard, shardName string, fps, maxFrameMS float64, hitch uint32, hasServer bool) error {
	if sessionID == "" {
		return nil
	}
	sess, err := s.GetSession(sessionID)
	if err != nil {
		return err
	}
	sess.ServerFPS = telemetryOnlyFPS(sess.ServerFPS)
	if hasServer && fps > 0 {
		sess.ServerFPS.AddFrame(fps, maxFrameMS, hitch)
	}
	for i := range sess.Shards {
		if shard != "" && sess.Shards[i].Shard != shard {
			continue
		}
		if sess.Shards[i].LeftAt.IsZero() || i == len(sess.Shards)-1 {
			if shardName != "" && sess.Shards[i].ShardName == "" {
				sess.Shards[i].ShardName = shardName
				sess.Shards[i].ShardNameSource = "telemetry"
			}
			sess.Shards[i].ServerFPS = telemetryOnlyFPS(sess.Shards[i].ServerFPS)
			if hasServer && fps > 0 {
				sess.Shards[i].ServerFPS.AddFrame(fps, maxFrameMS, hitch)
			}
			break
		}
	}
	return s.upsertSession(sess, false, false)
}

func (s *Store) recomputeAgain() error {
	rows, err := s.db.Query(`SELECT shards.id, shards.shard FROM shards ORDER BY shards.joined_at, shards.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		id    int64
		shard string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.shard); err != nil {
			return err
		}
		all = append(all, r)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	prev := ""
	for _, r := range all {
		again := 0
		if prev != "" && r.shard == prev {
			again = 1
		}
		if _, err := tx.Exec(`UPDATE shards SET again=?, reuse_count=0 WHERE id=?`, again, r.id); err != nil {
			return err
		}
		prev = r.shard
	}
	return tx.Commit()
}

type SessionFilter struct {
	Since   time.Time
	Until   time.Time
	Day     string // local YYYY-MM-DD of session start
	Channel string
}

func (s *Store) ListSessions(f SessionFilter) ([]parser.Session, error) {
	rows, err := s.db.Query(`SELECT id, source_path, source_name, session_uuid, started_at, ended_at, duration_sec, local_offset_sec,
		build, version, branch, channel, ended, quit_reason, player, system_json, perf_json, server_fps_json, popmgr_fps_json
		FROM sessions ORDER BY started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []parser.Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		if !sessionMatches(sess, f) {
			continue
		}
		if err := s.loadChildren(&sess); err != nil {
			return nil, err
		}
		out = append(out, sess)
	}
	return out, rows.Err()
}

func (s *Store) GetSession(id string) (*parser.Session, error) {
	row := s.db.QueryRow(`SELECT id, source_path, source_name, session_uuid, started_at, ended_at, duration_sec, local_offset_sec,
		build, version, branch, channel, ended, quit_reason, player, system_json, perf_json, server_fps_json, popmgr_fps_json
		FROM sessions WHERE id=?`, id)
	sess, err := scanSession(row)
	if err != nil {
		return nil, err
	}
	if err := s.loadChildren(&sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

func (s *Store) LatestSession() (*parser.Session, error) {
	row := s.db.QueryRow(`SELECT id, source_path, source_name, session_uuid, started_at, ended_at, duration_sec, local_offset_sec,
		build, version, branch, channel, ended, quit_reason, player, system_json, perf_json, server_fps_json, popmgr_fps_json
		FROM sessions ORDER BY started_at DESC LIMIT 1`)
	sess, err := scanSession(row)
	if err != nil {
		return nil, err
	}
	if err := s.loadChildren(&sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSession(sc scanner) (parser.Session, error) {
	var sess parser.Session
	var started, ended, sys, perf, sfps, pop sql.NullString
	err := sc.Scan(&sess.ID, &sess.SourcePath, &sess.SourceName, &sess.SessionUUID, &started, &ended, &sess.DurationSec, &sess.LocalOffset,
		&sess.Build, &sess.Version, &sess.Branch, &sess.Channel, &sess.Ended, &sess.QuitReason, &sess.Player, &sys, &perf, &sfps, &pop)
	if err != nil {
		return sess, err
	}
	sess.StartedAt = parseTime(started.String)
	sess.EndedAt = parseTime(ended.String)
	_ = json.Unmarshal([]byte(sys.String), &sess.System)
	_ = json.Unmarshal([]byte(perf.String), &sess.Perf)
	_ = json.Unmarshal([]byte(sfps.String), &sess.ServerFPS)
	_ = json.Unmarshal([]byte(pop.String), &sess.PopMgrFPS)
	sess.ServerFPS = telemetryOnlyFPS(sess.ServerFPS)
	return sess, nil
}

// telemetryOnlyFPS drops cached log or mixed server FPS. Population Manager
// values are not server FPS, so a cache without telemetry samples is "no api".
func telemetryOnlyFPS(s parser.FPSStats) parser.FPSStats {
	if s.Source == "telemetry" && s.Samples > 0 {
		return s
	}
	return parser.FPSStats{Source: "no api"}
}

func (s *Store) loadChildren(sess *parser.Session) error {
	rows, err := s.db.Query(`SELECT shard, region, region_name, joined_at, left_at, duration_sec, address, port, again, server_fps_json, popmgr_fps_json, shard_name, shard_name_source
		FROM shards WHERE session_id=? ORDER BY joined_at`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sh parser.ShardJoin
		var joined, left, sfps, pop, sname, ssrc sql.NullString
		var again int
		if err := rows.Scan(&sh.Shard, &sh.Region, &sh.RegionName, &joined, &left, &sh.DurationSec, &sh.Address, &sh.Port, &again, &sfps, &pop, &sname, &ssrc); err != nil {
			rows.Close()
			return err
		}
		sh.ShardName = sname.String
		sh.ShardNameSource = ssrc.String
		if sh.ShardName == "" || sh.ShardNameSource != "telemetry" {
			sh.ShardName = ""
			sh.ShardNameSource = "no api"
		}
		sh.JoinedAt = parseTime(joined.String)
		sh.LeftAt = parseTime(left.String)
		sh.Again = again == 1
		_ = json.Unmarshal([]byte(sfps.String), &sh.ServerFPS)
		_ = json.Unmarshal([]byte(pop.String), &sh.PopMgrFPS)
		sh.ServerFPS = telemetryOnlyFPS(sh.ServerFPS)
		if sh.RegionName == "" || sh.RegionName == sh.Region {
			_, sh.RegionName = parser.RegionFromShard(sh.Shard)
		}
		sh.RegionShort = parser.RegionShort(sh.Region)
		sess.Shards = append(sess.Shards, sh)
	}
	rows.Close()
	if len(sess.Shards) == 1 && sess.Shards[0].ServerFPS.Samples == 0 && sess.ServerFPS.Source == "telemetry" && sess.ServerFPS.Samples > 0 {
		sess.Shards[0].ServerFPS = sess.ServerFPS
	}

	rows, err = s.db.Query(`SELECT at, code, reason, gamerules, remote, message FROM disconnects WHERE session_id=? ORDER BY at`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var d parser.Disconnect
		var at sql.NullString
		var remote int
		if err := rows.Scan(&at, &d.Code, &d.Reason, &d.GameRules, &remote, &d.Message); err != nil {
			rows.Close()
			return err
		}
		d.At = parseTime(at.String)
		d.Remote = remote == 1
		sess.Disconnects = append(sess.Disconnects, d)
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT at, side, commodity, guid, scu, auec, shop, location FROM trades WHERE session_id=? ORDER BY at`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var t parser.Trade
		var at sql.NullString
		if err := rows.Scan(&at, &t.Side, &t.Commodity, &t.GUID, &t.SCU, &t.AUEC, &t.Shop, &t.Location); err != nil {
			rows.Close()
			return err
		}
		t.At = parseTime(at.String)
		if t.Location == "" || looksMangled(t.Location) {
			t.Location = parser.PrettyShop(t.Shop, "")
		}
		sess.Trades = append(sess.Trades, t)
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT mission_id, title_raw, title, status, accepted_at, ended_at, reward_auec, xp,
		contract_cost_auec, payout_auec, net_auec, cost_source, payout_source, payout_api_auec, payout_mismatch
		FROM missions WHERE session_id=? ORDER BY accepted_at`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var m parser.Mission
		var acc, end sql.NullString
		var cost, payout, net, api sql.NullInt64
		var costSrc, paySrc sql.NullString
		var mismatch sql.NullInt64
		if err := rows.Scan(&m.ID, &m.TitleRaw, &m.Title, &m.Status, &acc, &end, &m.RewardAUEC, &m.XP,
			&cost, &payout, &net, &costSrc, &paySrc, &api, &mismatch); err != nil {
			rows.Close()
			return err
		}
		m.AcceptedAt = parseTime(acc.String)
		m.EndedAt = parseTime(end.String)
		if m.Status == "deactivate" {
			m.Status = "deactivated"
		}
		if cost.Valid {
			v := cost.Int64
			m.ContractCostAUEC = &v
		}
		if payout.Valid {
			v := payout.Int64
			m.PayoutAUEC = &v
		}
		if net.Valid {
			v := net.Int64
			m.NetAUEC = &v
		}
		m.CostSource = costSrc.String
		if m.CostSource == "" {
			m.CostSource = "no api"
		}
		m.PayoutSource = paySrc.String
		if m.PayoutSource == "" {
			m.PayoutSource = "no api"
		}
		if api.Valid {
			v := api.Int64
			m.PayoutAPIAUEC = &v
		}
		m.PayoutMismatch = mismatch.Int64 == 1
		sess.Missions = append(sess.Missions, m)
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT at, auec, mission_id FROM awards WHERE session_id=? ORDER BY at`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var a parser.Award
		var at sql.NullString
		if err := rows.Scan(&at, &a.AUEC, &a.MissionID); err != nil {
			rows.Close()
			return err
		}
		a.At = parseTime(at.String)
		sess.Awards = append(sess.Awards, a)
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT at, kind, mission_id, delta, known, award FROM wallet_moves WHERE session_id=? ORDER BY at, id`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var mv parser.WalletMove
		var at sql.NullString
		var known int
		if err := rows.Scan(&at, &mv.Kind, &mv.MissionID, &mv.Delta, &known, &mv.Award); err != nil {
			rows.Close()
			return err
		}
		mv.At = parseTime(at.String)
		mv.Known = known == 1
		sess.WalletMoves = append(sess.WalletMoves, mv)
	}
	rows.Close()
	parser.ApplyShardLabels(sess)
	return nil
}

func looksMangled(loc string) bool {
	return strings.Contains(loc, "ht delta") || strings.Contains(loc, "Admin lt") || strings.Contains(loc, "admin lt")
}

func sessionMatches(sess parser.Session, f SessionFilter) bool {
	if f.Channel != "" && !strings.EqualFold(sess.Channel, f.Channel) {
		return false
	}
	if !f.Since.IsZero() && sess.StartedAt.Before(f.Since) {
		return false
	}
	if !f.Until.IsZero() && sess.StartedAt.After(f.Until) {
		return false
	}
	if f.Day != "" {
		if parser.LocalDay(sess.StartedAt) != f.Day {
			return false
		}
	}
	return true
}

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t, _ = time.Parse(time.RFC3339, s)
	}
	return t
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (s *Store) CountSessions() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n)
	return n, err
}

type ImportProgress struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Skipped int    `json:"skipped"`
	Current string `json:"current,omitempty"`
}

func ImportPath(st *Store, path string) (int, error) {
	return ImportPathProgress(st, path, nil)
}

func ImportPathProgress(st *Store, path string, progress func(ImportProgress)) (int, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	var files []string
	if info.IsDir() {
		files, err = FindLogFiles(path)
		if err != nil {
			return 0, err
		}
	} else {
		files = []string{path}
	}
	return importFiles(st, files, progress)
}

func importFiles(st *Store, files []string, progress func(ImportProgress)) (int, error) {
	type job struct {
		path string
		sess *parser.Session
		err  error
		skip bool
	}
	nFiles := len(files)
	jobs := make([]job, nFiles)
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	ch := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				p := files[i]
				if st.unchanged(p) {
					jobs[i] = job{path: p, skip: true}
					continue
				}
				sess, err := parser.ParseFile(p)
				jobs[i] = job{path: p, sess: sess, err: err}
			}
		}()
	}
	for i := range files {
		ch <- i
	}
	close(ch)
	wg.Wait()

	n := 0
	skipped := 0
	for i, j := range jobs {
		if progress != nil {
			progress(ImportProgress{Done: i + 1, Total: nFiles, Skipped: skipped, Current: j.path})
		}
		if j.skip {
			skipped++
			continue
		}
		if j.err != nil {
			return n, fmt.Errorf("%s: %w", j.path, j.err)
		}
		if j.sess == nil || j.sess.StartedAt.IsZero() {
			continue
		}
		if err := st.upsertSession(j.sess, false, true); err != nil {
			return n, err
		}
		n++
	}
	if err := st.recomputeAgain(); err != nil {
		return n, err
	}
	return n, nil
}

func (s *Store) unchanged(path string) bool {
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	var size, mtime, rev sql.NullInt64
	err = s.db.QueryRow(`SELECT size, mtime, parser_rev FROM imports WHERE path=?`, path).Scan(&size, &mtime, &rev)
	if err != nil {
		return false
	}
	if !size.Valid || !mtime.Valid {
		return false
	}
	if !rev.Valid || rev.Int64 != parserRev {
		return false
	}
	if size.Int64 != st.Size() || mtime.Int64 != st.ModTime().UnixNano() {
		return false
	}
	return true
}

func fileFingerprint(path string) (int64, int64) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, 0
	}
	return st.Size(), st.ModTime().UnixNano()
}

func FindLogFiles(root string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	gameLog := filepath.Join(root, "Game.log")
	if st, err := os.Stat(gameLog); err == nil && !st.IsDir() {
		add(gameLog)
	}
	backups := filepath.Join(root, "logbackups")
	if st, err := os.Stat(backups); err == nil && st.IsDir() {
		entries, err := os.ReadDir(backups)
		if err == nil {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if strings.HasSuffix(strings.ToLower(e.Name()), ".log") {
					add(filepath.Join(backups, e.Name()))
				}
			}
		}
	}
	// A dump of logs (testdata) — only the directory itself, never the 160 GB channel tree.
	entries, err := os.ReadDir(root)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			if strings.HasSuffix(strings.ToLower(name), ".log") {
				add(filepath.Join(root, name))
			}
		}
	}
	return out, nil
}
