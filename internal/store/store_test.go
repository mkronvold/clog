package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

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
