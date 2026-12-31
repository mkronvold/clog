package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/query"
	_ "modernc.org/sqlite"
)

func TestMain(m *testing.M) {
	if loc, err := time.LoadLocation("America/Chicago"); err == nil {
		time.Local = loc
	}
	os.Exit(m.Run())
}

func TestImportSamplesAndConsecutiveAgain(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	n, err := ImportPath(st, filepath.Join("..", "..", "testdata", "logs"))
	if err != nil {
		t.Fatal(err)
	}
	if n != 11 {
		t.Fatalf("imported %d", n)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 11 {
		t.Fatalf("sessions %d", len(sessions))
	}
	foundSameSession := false
	foundAcrossSessions := false
	for _, s := range sessions {
		if len(s.Shards) >= 2 && s.Shards[0].Shard == s.Shards[1].Shard && s.Shards[1].Again {
			foundSameSession = true
		}
		if s.SourceName == "backup_build13486822_2026-12-26_175004_35c0.log" {
			if len(s.Shards) == 1 && s.Shards[0].Again {
				foundAcrossSessions = true
			}
		}
	}
	if !foundSameSession {
		t.Fatal("expected consecutive same-shard join in one session tagged again")
	}
	if !foundAcrossSessions {
		t.Fatal("expected consecutive same-shard join across sessions tagged again")
	}
	day := query.PnLByDay(sessions)
	var found bool
	for _, g := range day {
		if g.Day == "2026-12-29" {
			found = true
			if g.Cost != 2987354 || g.Sale != 4011597 || g.Profit != 1024243 {
				t.Fatalf("day pnl %+v", g)
			}
		}
	}
	if !found {
		t.Fatalf("missing Dec 29 pnl: %+v", day)
	}
}

func TestIncrementalImportSkipsUnchanged(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	src := filepath.Join("..", "..", "testdata", "logs")
	n1, err := ImportPath(st, src)
	if err != nil {
		t.Fatal(err)
	}
	n2, err := ImportPath(st, src)
	if err != nil {
		t.Fatal(err)
	}
	if n1 != 11 {
		t.Fatalf("first import %d", n1)
	}
	if n2 != 0 {
		t.Fatalf("second import should skip unchanged files, got %d", n2)
	}
}

func TestImportedShardsDoNotTreatLogFPSAsServerFPS(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := ImportPath(st, filepath.Join("..", "..", "testdata", "logs")); err != nil {
		t.Fatal(err)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	withPop := 0
	joins := 0
	for _, s := range sessions {
		if s.ServerFPS.Samples != 0 || s.ServerFPS.Source != "no api" {
			t.Fatalf("session server fps %+v", s.ServerFPS)
		}
		for _, sh := range s.Shards {
			joins++
			if sh.ServerFPS.Samples != 0 || sh.ServerFPS.Source != "no api" {
				t.Fatalf("log fps stored as server fps on %s: %+v", sh.Shard, sh.ServerFPS)
			}
			if sh.PopMgrFPS.Samples > 0 {
				withPop++
			}
		}
	}
	if joins == 0 {
		t.Fatal("no shard joins imported")
	}
	if withPop == 0 {
		t.Fatal("historical shard joins have no population manager fps")
	}
	for _, s := range sessions {
		for _, sh := range s.Shards {
			if sh.ShardNameSource != "no api" || sh.ShardName != "" {
				t.Fatalf("log-only join should be no api: %+v", sh)
			}
			if sh.DisplayShardName() != "no api" {
				t.Fatalf("display %s", sh.DisplayShardName())
			}
		}
	}
}

func TestCachedLogServerFPSIsNotShown(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clog.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPath(st, filepath.Join("..", "..", "testdata", "logs", "Game_24df.log")); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE sessions SET server_fps_json=?`, `{"avg":50,"min":48,"max":60,"samples":3,"source":"log"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE shards SET server_fps_json=?`, `{"avg":50,"min":48,"max":60,"samples":3,"source":"log"}`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	st, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions %+v err %v", sessions, err)
	}
	if sessions[0].ServerFPS.Samples != 0 || sessions[0].ServerFPS.Source != "no api" {
		t.Fatalf("cached log fps still shown: %+v", sessions[0].ServerFPS)
	}
	for _, sh := range sessions[0].Shards {
		if sh.ServerFPS.Samples != 0 || sh.ServerFPS.Source != "no api" {
			t.Fatalf("cached shard log fps still shown: %+v", sh.ServerFPS)
		}
	}
}

func TestTelemetryShardNameAndFrameStats(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := ImportPath(st, filepath.Join("..", "..", "testdata", "logs", "Game_24df.log")); err != nil {
		t.Fatal(err)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil || len(sessions) != 1 || len(sessions[0].Shards) == 0 {
		t.Fatalf("sessions %+v err %v", sessions, err)
	}
	shard := sessions[0].Shards[len(sessions[0].Shards)-1].Shard
	id := sessions[0].ID
	if err := st.RecordTelemetry(id, shard, "majestic_galaxy", 54, 80, 10, true); err != nil {
		t.Fatal(err)
	}
	if err := st.RecordTelemetry(id, shard, "majestic_galaxy", 48, 120, 13, true); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetSession(id)
	if err != nil {
		t.Fatal(err)
	}
	sh := got.Shards[len(got.Shards)-1]
	if sh.ShardName != "majestic_galaxy" || sh.ShardNameSource != "telemetry" {
		t.Fatalf("name %+v", sh)
	}
	if sh.ServerFPS.Source != "telemetry" {
		t.Fatalf("source %s", sh.ServerFPS.Source)
	}
	if sh.ServerFPS.Avg != 51 {
		t.Fatalf("avg %v", sh.ServerFPS.Avg)
	}
	if sh.ServerFPS.Min != 48 || sh.ServerFPS.Max != 54 {
		t.Fatalf("min/max %+v", sh.ServerFPS)
	}
	if sh.ServerFPS.WorstFrameMS != 120 {
		t.Fatalf("worst %v", sh.ServerFPS.WorstFrameMS)
	}
	if sh.ServerFPS.Overruns != 3 {
		t.Fatalf("overruns %d", sh.ServerFPS.Overruns)
	}
	if sh.ServerFPS.FrameSamples != 2 {
		t.Fatalf("frame samples %d", sh.ServerFPS.FrameSamples)
	}
}

func TestTelemetryWritePreservesImportMetadata(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Game.log")
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "logs", "Game_24df.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "clog.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPath(st, src); err != nil {
		t.Fatal(err)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions %+v err %v", sessions, err)
	}
	if sessions[0].PopMgrFPS.Samples == 0 {
		t.Fatal("import did not store popmgr_fps")
	}
	id := sessions[0].ID
	shard := sessions[0].Shards[len(sessions[0].Shards)-1].Shard
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var size, mtime, rev int64
	if err := db.QueryRow(`SELECT size, mtime, parser_rev FROM imports WHERE path=?`, src).Scan(&size, &mtime, &rev); err != nil {
		t.Fatal(err)
	}
	if rev != 4 {
		t.Fatalf("parser_rev after import %d", rev)
	}
	if _, err := db.Exec(`UPDATE sessions SET popmgr_fps_json=?`, `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE shards SET popmgr_fps_json=?`, `{}`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE imports SET parser_rev=2`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.RecordTelemetry(id, shard, "majestic_galaxy", 24, 40, 1, true); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var size2, mtime2, rev2 int64
	if err := db.QueryRow(`SELECT size, mtime, parser_rev FROM imports WHERE path=?`, src).Scan(&size2, &mtime2, &rev2); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if rev2 != 2 || size2 != size || mtime2 != mtime {
		t.Fatalf("telemetry stamped import metadata: rev %d size %d mtime %d", rev2, size2, mtime2)
	}

	st, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	n, err := ImportPath(st, src)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("reimport count %d, telemetry write skipped the log", n)
	}
	got, err := st.GetSession(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.PopMgrFPS.Samples == 0 {
		t.Fatal("reimport left popmgr_fps empty")
	}
}

func TestContractPnLPersistsAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "clog.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPath(st, filepath.Join("..", "..", "testdata", "logs", "backup_build13486822_2026-12-29_101126_9c4e.log")); err != nil {
		t.Fatal(err)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil || len(sessions) != 1 || len(sessions[0].Missions) == 0 {
		t.Fatalf("sessions %+v err %v", sessions, err)
	}
	id := sessions[0].Missions[0].ID
	sid := sessions[0].ID
	cost := int64(15000)
	if _, err := st.db.Exec(`UPDATE missions SET contract_cost_auec=?, cost_source=? WHERE session_id=? AND mission_id=?`, cost, "api", sid, id); err != nil {
		t.Fatal(err)
	}
	if err := st.AddContractPnL(id, "cost"); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	picks, err := st.ContractPicks()
	if err != nil || !picks[id+"\x00cost"] {
		t.Fatalf("pick lost %+v %v", picks, err)
	}
	sessions, err = st.ListSessions(SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	sessions = AttachContractPnL(sessions, picks)
	found := false
	for _, tr := range sessions[0].Trades {
		if tr.Virtual && tr.MissionID == id && tr.Kind == "cost" && tr.AUEC == cost {
			found = true
		}
	}
	if !found {
		t.Fatalf("virtual cost missing: %+v", sessions[0].Trades)
	}
	if err := st.RemoveContractPnL(id, "cost"); err != nil {
		t.Fatal(err)
	}
	picks, err = st.ContractPicks()
	if err != nil || picks[id+"\x00cost"] {
		t.Fatalf("pick remained %+v %v", picks, err)
	}
}

func TestRecordUECPreservesImportMetadata(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Game.log")
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "logs", "Game_24df.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "clog.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPath(st, src); err != nil {
		t.Fatal(err)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions %+v %v", sessions, err)
	}
	sid := sessions[0].ID
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE imports SET parser_rev=2`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	st, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.RecordUEC(sid, time.Now().UTC(), 123456); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var rev int64
	if err := db.QueryRow(`SELECT parser_rev FROM imports WHERE path=?`, src).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if rev != 2 {
		t.Fatalf("uec write stamped parser_rev %d", rev)
	}
}

func TestPendingWalletRematchSettlesCost(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	accept := time.Date(2026, 12, 30, 4, 0, 5, 0, time.UTC)
	sess := &parser.Session{
		ID: "sess-wallet", StartedAt: accept.Add(-time.Minute), EndedAt: accept.Add(time.Minute),
		Missions: []parser.Mission{{
			ID: "m-wallet", Title: "Salvage", Status: "accepted", AcceptedAt: accept, CostSource: "no api", PayoutSource: "no api",
		}},
		WalletMoves: []parser.WalletMove{{At: accept, Kind: "accept", MissionID: "m-wallet"}},
	}
	if err := st.UpsertSession(sess); err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		sec int
		bal int64
	}{{4, 100000}, {6, 85000}, {15, 85000}, {20, 85000}} {
		at := time.Date(2026, 12, 30, 4, 0, sample.sec, 0, time.UTC)
		if err := st.RecordUEC(sess.ID, at, sample.bal); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.GetSession(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Missions) != 1 || got.Missions[0].ContractCostAUEC == nil || *got.Missions[0].ContractCostAUEC != 15000 {
		t.Fatalf("cost %+v", got.Missions)
	}
	if got.Missions[0].CostSource != "api" {
		t.Fatalf("source %s", got.Missions[0].CostSource)
	}
}

func TestCrossSessionContractCostUsesAcceptance(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	accept := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	done := accept.Add(2 * time.Hour)
	first := &parser.Session{
		ID: "sess-accept", StartedAt: accept, EndedAt: accept.Add(time.Hour),
		Missions: []parser.Mission{{ID: "m-cross", Title: "Cross haul", Status: "accepted", AcceptedAt: accept}},
	}
	second := &parser.Session{
		ID: "sess-done", StartedAt: done, EndedAt: done.Add(time.Minute),
		Missions: []parser.Mission{{ID: "m-cross", Title: "m-cross", Status: "completed", EndedAt: done}},
	}
	if err := st.UpsertSession(first); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertSession(second); err != nil {
		t.Fatal(err)
	}
	cost := int64(15000)
	payout := int64(40000)
	if _, err := st.db.Exec(`UPDATE missions SET contract_cost_auec=?, cost_source='api' WHERE session_id=? AND mission_id=?`, cost, first.ID, "m-cross"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE missions SET payout_auec=?, payout_source='log' WHERE session_id=? AND mission_id=?`, payout, second.ID, "m-cross"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddContractPnL("m-cross", "cost"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddContractPnL("m-cross", "payout"); err != nil {
		t.Fatal(err)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	picks, err := st.ContractPicks()
	if err != nil {
		t.Fatal(err)
	}
	sessions = AttachContractPnL(sessions, picks)
	var costSess, paySess string
	for _, s := range sessions {
		for _, tr := range s.Trades {
			if tr.Virtual && tr.Kind == "cost" {
				costSess = s.ID
			}
			if tr.Virtual && tr.Kind == "payout" {
				paySess = s.ID
			}
		}
	}
	if costSess != first.ID {
		t.Fatalf("cost attached to %s", costSess)
	}
	if paySess != second.ID {
		t.Fatalf("payout attached to %s", paySess)
	}
}

func TestManualCostSurvivesReparseAndUpdatesPnL(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "Game.log")
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "logs", "backup_build13486822_2026-12-29_101126_9c4e.log"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "clog.db")
	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPath(st, src); err != nil {
		t.Fatal(err)
	}
	sessions, err := st.ListSessions(SessionFilter{})
	if err != nil || len(sessions) != 1 || len(sessions[0].Missions) == 0 {
		t.Fatalf("sessions %+v %v", sessions, err)
	}
	id := sessions[0].Missions[0].ID
	sid := sessions[0].ID
	if err := st.SetManualCost(id, 15000); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetSession(sid)
	if err != nil {
		t.Fatal(err)
	}
	m := missionByID(got, id)
	if m.ContractCostAUEC == nil || *m.ContractCostAUEC != 15000 || m.CostSource != "manual" {
		t.Fatalf("manual %+v", m)
	}
	if err := st.AddContractPnL(id, "cost"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetManualCost(id, 18000); err != nil {
		t.Fatal(err)
	}
	// A later rematch must not replace the manual amount.
	if _, err := st.db.Exec(`UPDATE missions SET contract_cost_auec=999, cost_source='api' WHERE session_id=? AND mission_id=?`, sid, id); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyWallet(sid); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE imports SET parser_rev=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPath(st, src); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetSession(sid)
	if err != nil {
		t.Fatal(err)
	}
	m = missionByID(got, id)
	if m.ContractCostAUEC == nil || *m.ContractCostAUEC != 18000 || m.CostSource != "manual" {
		t.Fatalf("reparse lost manual cost %+v", m)
	}
	picks, err := st.ContractPicks()
	if err != nil {
		t.Fatal(err)
	}
	sessions, err = st.ListSessions(SessionFilter{})
	if err != nil {
		t.Fatal(err)
	}
	sessions = AttachContractPnL(sessions, picks)
	found := false
	for _, tr := range sessions[0].Trades {
		if tr.Virtual && tr.MissionID == id && tr.Kind == "cost" && tr.AUEC == 18000 {
			found = true
		}
	}
	if !found {
		t.Fatalf("pnl entry not updated: %+v", sessions[0].Trades)
	}
	if err := st.ClearManualCost(id); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetSession(sid)
	if err != nil {
		t.Fatal(err)
	}
	m = missionByID(got, id)
	if m.CostSource == "manual" {
		t.Fatalf("clear left manual %+v", m)
	}
	picks, err = st.ContractPicks()
	if err != nil {
		t.Fatal(err)
	}
	if picks[id+"\x00cost"] {
		t.Fatal("clear left the P&L entry")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSetManualCostKeepsConcurrentPayout(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	accept := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	sess := &parser.Session{
		ID: "sess-manual", StartedAt: accept, EndedAt: accept.Add(time.Hour),
		Missions: []parser.Mission{{
			ID: "m-manual", Title: "Salvage", Status: "completed", AcceptedAt: accept, EndedAt: accept.Add(time.Minute),
		}},
	}
	if err := st.UpsertSession(sess); err != nil {
		t.Fatal(err)
	}
	// Telemetry settles the payout after a caller would have read the old row.
	if _, err := st.db.Exec(`UPDATE missions SET payout_auec=40000, payout_source='api', payout_api_auec=40000, payout_mismatch=0 WHERE session_id=? AND mission_id=?`, sess.ID, "m-manual"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetManualCost("m-manual", 15000); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetSession(sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	m := missionByID(got, "m-manual")
	if m.PayoutAUEC == nil || *m.PayoutAUEC != 40000 || m.PayoutSource != "api" {
		t.Fatalf("payout overwritten: %+v", m)
	}
	if m.ContractCostAUEC == nil || *m.ContractCostAUEC != 15000 || m.CostSource != "manual" {
		t.Fatalf("cost %+v", m)
	}
	if m.NetAUEC == nil || *m.NetAUEC != 25000 {
		t.Fatalf("net %+v", m)
	}
}

func TestManualCostSkipsCompletionOnlyRow(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	accept := time.Date(2026, 12, 30, 4, 0, 0, 0, time.UTC)
	done := accept.Add(2 * time.Hour)
	first := &parser.Session{
		ID: "sess-accept-manual", StartedAt: accept, EndedAt: accept.Add(time.Hour),
		Missions: []parser.Mission{{ID: "m-split", Title: "Cross haul", Status: "accepted", AcceptedAt: accept}},
	}
	second := &parser.Session{
		ID: "sess-done-manual", StartedAt: done, EndedAt: done.Add(time.Minute),
		Missions: []parser.Mission{{ID: "m-split", Title: "m-split", Status: "completed", EndedAt: done}},
	}
	if err := st.UpsertSession(first); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertSession(second); err != nil {
		t.Fatal(err)
	}
	if err := st.SetManualCost("m-split", 15000); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyWallet(second.ID); err != nil {
		t.Fatal(err)
	}
	doneSess, err := st.GetSession(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	doneMission := missionByID(doneSess, "m-split")
	if doneMission.CostSource == "manual" || doneMission.ContractCostAUEC != nil {
		t.Fatalf("completion row took manual cost: %+v", doneMission)
	}
	acceptSess, err := st.GetSession(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	acceptMission := missionByID(acceptSess, "m-split")
	if acceptMission.ContractCostAUEC == nil || *acceptMission.ContractCostAUEC != 15000 || acceptMission.CostSource != "manual" {
		t.Fatalf("acceptance row %+v", acceptMission)
	}
	if err := st.SetManualCost("m-split", 18000); err != nil {
		t.Fatal(err)
	}
	doneSess, err = st.GetSession(second.ID)
	if err != nil {
		t.Fatal(err)
	}
	doneMission = missionByID(doneSess, "m-split")
	if doneMission.ContractCostAUEC != nil {
		t.Fatalf("edit left a stale completion cost: %+v", doneMission)
	}
}

func missionByID(sess *parser.Session, id string) parser.Mission {
	for _, m := range sess.Missions {
		if m.ID == id {
			return m
		}
	}
	return parser.Mission{}
}
