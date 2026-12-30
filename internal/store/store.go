package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"sclog/internal/parser"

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
  perf_json TEXT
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
  reuse_count INTEGER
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
  imported_at TEXT
);
CREATE INDEX IF NOT EXISTS idx_sessions_started ON sessions(started_at);
CREATE INDEX IF NOT EXISTS idx_shards_session ON shards(session_id);
CREATE INDEX IF NOT EXISTS idx_trades_session ON trades(session_id);
CREATE INDEX IF NOT EXISTS idx_missions_session ON missions(session_id);
`)
	return err
}

func (s *Store) UpsertSession(sess *parser.Session) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	sys, _ := json.Marshal(sess.System)
	perf, _ := json.Marshal(sess.Perf)
	_, err = tx.Exec(`INSERT INTO sessions (
		id, source_path, source_name, session_uuid, started_at, ended_at, duration_sec, local_offset_sec,
		build, version, branch, channel, ended, quit_reason, player, system_json, perf_json
	) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET
		source_path=excluded.source_path, source_name=excluded.source_name, session_uuid=excluded.session_uuid,
		started_at=excluded.started_at, ended_at=excluded.ended_at, duration_sec=excluded.duration_sec,
		local_offset_sec=excluded.local_offset_sec, build=excluded.build, version=excluded.version,
		branch=excluded.branch, channel=excluded.channel, ended=excluded.ended, quit_reason=excluded.quit_reason,
		player=excluded.player, system_json=excluded.system_json, perf_json=excluded.perf_json
	`, sess.ID, sess.SourcePath, sess.SourceName, sess.SessionUUID, fmtTime(sess.StartedAt), fmtTime(sess.EndedAt),
		sess.DurationSec, sess.LocalOffset, sess.Build, sess.Version, sess.Branch, sess.Channel, sess.Ended,
		sess.QuitReason, sess.Player, string(sys), string(perf))
	if err != nil {
		return err
	}
	for _, table := range []string{"shards", "disconnects", "trades", "missions", "awards"} {
		if _, err := tx.Exec("DELETE FROM "+table+" WHERE session_id=?", sess.ID); err != nil {
			return err
		}
	}
	for _, sh := range sess.Shards {
		if _, err := tx.Exec(`INSERT INTO shards (session_id, shard, region, region_name, joined_at, left_at, duration_sec, address, port, again, reuse_count)
			VALUES (?,?,?,?,?,?,?,?,?,?,?)`, sess.ID, sh.Shard, sh.Region, sh.RegionName, fmtTime(sh.JoinedAt), fmtTime(sh.LeftAt),
			sh.DurationSec, sh.Address, sh.Port, boolToInt(sh.Again), sh.ReuseCount); err != nil {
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
	if _, err := tx.Exec(`INSERT INTO imports (path, session_id, imported_at) VALUES (?,?,?)
		ON CONFLICT(path) DO UPDATE SET session_id=excluded.session_id, imported_at=excluded.imported_at`,
		sess.SourcePath, sess.ID, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.recomputeReuse()
}

func (s *Store) recomputeReuse() error {
	rows, err := s.db.Query(`SELECT shards.id, shards.shard, shards.joined_at FROM shards ORDER BY shards.joined_at, shards.id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct {
		id     int64
		shard  string
		joined string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.shard, &r.joined); err != nil {
			return err
		}
		all = append(all, r)
	}
	counts := map[string]int{}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range all {
		counts[r.shard]++
		again := 0
		if counts[r.shard] > 1 {
			again = 1
		}
		if _, err := tx.Exec(`UPDATE shards SET reuse_count=?, again=? WHERE id=?`, counts[r.shard], again, r.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type SessionFilter struct {
	Since   time.Time
	Until   time.Time
	Day     string // local YYYY-MM-DD
	Channel string
}

func (s *Store) ListSessions(f SessionFilter) ([]parser.Session, error) {
	rows, err := s.db.Query(`SELECT id, source_path, source_name, session_uuid, started_at, ended_at, duration_sec, local_offset_sec,
		build, version, branch, channel, ended, quit_reason, player, system_json, perf_json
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
		build, version, branch, channel, ended, quit_reason, player, system_json, perf_json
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
	list, err := s.ListSessions(SessionFilter{})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, sql.ErrNoRows
	}
	return &list[0], nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSession(sc scanner) (parser.Session, error) {
	var sess parser.Session
	var started, ended, sys, perf sql.NullString
	err := sc.Scan(&sess.ID, &sess.SourcePath, &sess.SourceName, &sess.SessionUUID, &started, &ended, &sess.DurationSec, &sess.LocalOffset,
		&sess.Build, &sess.Version, &sess.Branch, &sess.Channel, &sess.Ended, &sess.QuitReason, &sess.Player, &sys, &perf)
	if err != nil {
		return sess, err
	}
	sess.StartedAt = parseTime(started.String)
	sess.EndedAt = parseTime(ended.String)
	_ = json.Unmarshal([]byte(sys.String), &sess.System)
	_ = json.Unmarshal([]byte(perf.String), &sess.Perf)
	return sess, nil
}

func (s *Store) loadChildren(sess *parser.Session) error {
	rows, err := s.db.Query(`SELECT shard, region, region_name, joined_at, left_at, duration_sec, address, port, again, reuse_count
		FROM shards WHERE session_id=? ORDER BY joined_at`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var sh parser.ShardJoin
		var joined, left sql.NullString
		var again int
		if err := rows.Scan(&sh.Shard, &sh.Region, &sh.RegionName, &joined, &left, &sh.DurationSec, &sh.Address, &sh.Port, &again, &sh.ReuseCount); err != nil {
			rows.Close()
			return err
		}
		sh.JoinedAt = parseTime(joined.String)
		sh.LeftAt = parseTime(left.String)
		sh.Again = again == 1
		sess.Shards = append(sess.Shards, sh)
	}
	rows.Close()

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
		sess.Trades = append(sess.Trades, t)
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT mission_id, title_raw, title, status, accepted_at, ended_at, reward_auec, xp FROM missions WHERE session_id=? ORDER BY accepted_at`, sess.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var m parser.Mission
		var acc, end sql.NullString
		if err := rows.Scan(&m.ID, &m.TitleRaw, &m.Title, &m.Status, &acc, &end, &m.RewardAUEC, &m.XP); err != nil {
			rows.Close()
			return err
		}
		m.AcceptedAt = parseTime(acc.String)
		m.EndedAt = parseTime(end.String)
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
	return nil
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
		local := parser.LocalTime(sess.StartedAt, sess.LocalOffset)
		if local.Format("2006-01-02") != f.Day {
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

func ImportPath(st *Store, path string) (int, error) {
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
	n := 0
	for _, f := range files {
		sess, err := parser.ParseFile(f)
		if err != nil {
			return n, fmt.Errorf("%s: %w", f, err)
		}
		if sess.StartedAt.IsZero() {
			continue
		}
		if err := st.UpsertSession(sess); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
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
	// Direct Game.log
	gameLog := filepath.Join(root, "Game.log")
	if st, err := os.Stat(gameLog); err == nil && !st.IsDir() {
		add(gameLog)
	}
	backups := filepath.Join(root, "logbackups")
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			base := info.Name()
			if base == "Data" || base == "Bin64" || base == "USER" {
				return filepath.SkipDir
			}
			return nil
		}
		name := info.Name()
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, ".log") {
			add(path)
		}
		return nil
	})
	_ = backups
	return out, nil
}
