package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/query"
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

func TestImportedShardsHaveLogServerFPS(t *testing.T) {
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
	withFPS := 0
	joins := 0
	for _, s := range sessions {
		for _, sh := range s.Shards {
			joins++
			if sh.ServerFPS.Samples > 0 {
				withFPS++
				if sh.ServerFPS.Source != "log" && sh.ServerFPS.Source != "telemetry" {
					t.Fatalf("unexpected fps source %q on %s", sh.ServerFPS.Source, sh.Shard)
				}
			}
		}
	}
	if joins == 0 {
		t.Fatal("no shard joins imported")
	}
	if withFPS == 0 {
		t.Fatal("historical shard joins have no server FPS from backup logs")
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
	if sh.ServerFPS.Source != "telemetry" && sh.ServerFPS.Source != "mixed" {
		t.Fatalf("source %s", sh.ServerFPS.Source)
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
