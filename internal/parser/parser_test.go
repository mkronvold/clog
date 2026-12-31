package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if loc, err := time.LoadLocation("America/Chicago"); err == nil {
		time.Local = loc
	}
	os.Exit(m.Run())
}

func testdata(t *testing.T, name string) string {
	t.Helper()
	p := filepath.Join("..", "..", "testdata", "logs", name)
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDec29EveningTrades(t *testing.T) {
	sess, err := ParseFile(testdata(t, "Game_24df.log"))
	if err != nil {
		t.Fatal(err)
	}
	if sess.Build != "13486822" {
		t.Fatalf("build %s", sess.Build)
	}
	if sess.Channel != "LIVE" {
		t.Fatalf("channel %s", sess.Channel)
	}
	if DisplayVersion(sess) != "5.0.0" && sess.Version == "" {
		t.Fatalf("version missing")
	}
	if sess.LocalOffset != -6*3600 {
		t.Fatalf("local offset %d", sess.LocalOffset)
	}
	if InLocal(sess.StartedAt).Format("2006-01-02 15:04") != "2026-12-29 22:30" {
		t.Fatalf("local start %s", InLocal(sess.StartedAt))
	}
	if len(sess.Shards) != 1 || sess.Shards[0].Shard != "pub_euw1b_13459838_270" {
		t.Fatalf("shards %+v", sess.Shards)
	}
	if sess.Shards[0].RegionName != "EU West" {
		t.Fatalf("region %s", sess.Shards[0].RegionName)
	}
	if sess.Ended != "normal" {
		t.Fatalf("ended %s", sess.Ended)
	}

	var buySCU, sellSCU float64
	var cost, sale int64
	by := map[string]struct{ buy, cost, sell, sale float64 }{}
	for _, tr := range sess.Trades {
		row := by[tr.Commodity]
		if tr.Side == "buy" {
			buySCU += tr.SCU
			cost += tr.AUEC
			row.buy += tr.SCU
			row.cost += float64(tr.AUEC)
		} else {
			sellSCU += tr.SCU
			sale += tr.AUEC
			row.sell += tr.SCU
			row.sale += float64(tr.AUEC)
		}
		by[tr.Commodity] = row
		if strings.Contains(tr.Location, "ht delta") || strings.Contains(tr.Location, "Admin lt") {
			t.Fatalf("mangled location %q", tr.Location)
		}
	}
	if cost != 2987354 {
		t.Fatalf("cost %d", cost)
	}
	if buySCU != 513 {
		t.Fatalf("buy scu %v", buySCU)
	}
	if sale != 4011597 {
		t.Fatalf("sale %d", sale)
	}
	if sale-cost != 1024243 {
		t.Fatalf("profit %d", sale-cost)
	}
	if sess.Trades[0].Location != "Rayari Deltana Research Outpost" {
		t.Fatalf("buy location %q", sess.Trades[0].Location)
	}
	foundAdmin := false
	for _, tr := range sess.Trades {
		if tr.Side == "sell" && strings.Contains(tr.Shop, "Admin_lt_base_g") {
			foundAdmin = true
			if !strings.Contains(tr.Location, "Admin") {
				t.Fatalf("admin location %q", tr.Location)
			}
		}
	}
	if !foundAdmin {
		t.Fatal("missing admin sell")
	}
}

func TestDisconnectsAndQuit(t *testing.T) {
	sess, err := ParseFile(testdata(t, "Game_24df.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Disconnects) < 2 {
		t.Fatalf("disconnects %d", len(sess.Disconnects))
	}
}

func TestMorningMissions(t *testing.T) {
	sess, err := ParseFile(testdata(t, "backup_build13486822_2026-12-29_101126_9c4e.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Missions) < 2 {
		t.Fatalf("missions %+v", sess.Missions)
	}
}

func TestBackupFilenameAndGameBuildName(t *testing.T) {
	sess, err := ParseFile(testdata(t, "backup_build13468618_2026-12-18_193800_8a19.log"))
	if err != nil {
		t.Fatal(err)
	}
	if sess.Build != "13468618" {
		t.Fatalf("build %s", sess.Build)
	}
}

func TestAllSamplesParse(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "logs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		sess, err := ParseFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		if sess.StartedAt.IsZero() {
			t.Fatalf("%s: no start", e.Name())
		}
		n++
	}
	if n != 11 {
		t.Fatalf("parsed %d", n)
	}
}

func TestFormatDuration(t *testing.T) {
	if FormatDuration(2*3600+60) != "2 h 01 min" {
		t.Fatal(FormatDuration(2*3600 + 60))
	}
}

func TestRegionLabels(t *testing.T) {
	code, name := RegionFromShard("pub_ape1a_13459838_020")
	if name != "Asia Pacific East" || RegionShort(code) != "AP East" {
		t.Fatalf("ape %s %s %s", code, name, RegionShort(code))
	}
	code, name = RegionFromShard("pub_apse2a_13459838_040")
	if name != "Australia" || RegionShort(code) != "AU" {
		t.Fatalf("apse %s %s %s", code, name, RegionShort(code))
	}
	_, name = RegionFromShard("pub_use1b_13459838_160")
	if name != "US East" {
		t.Fatalf("use %s", name)
	}
	_, name = RegionFromShard("pub_euw1b_13459838_270")
	if name != "EU West" {
		t.Fatalf("euw %s", name)
	}
}

func TestServerFPSAveragingFromLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Game.log")
	log := `<2026-12-30T04:30:05.412Z> Local time is 22:30:05 12/29/26, system running for 1 minutes
<2026-12-30T04:30:05.412Z> [Trace] @session:      '00000000-0000-4000-8000-000000000099'
<2026-12-30T04:30:48.756Z> [Notice] <Join PU> address[203.0.113.1] port[64301] shard[pub_euw1b_13459838_270] locationId[1] [Team_GameServices][GIM][Matchmaking]
<2026-12-30T04:30:50.000Z> [Notice] <Population Manager Stats> NPCs 0/1000 (atCap=0) players=1 fps=60.0/20 pressure=0.00 requests=0 deniedCap=0 deniedFPS=0 despawns=0 despawnDenied=0 despawnSubsumption=0 destroys=0 despawnqueue=0 v2=1 [Team_CoreAI][AI][Telemetry]
<2026-12-30T04:31:10.000Z> [Notice] <Population Manager Stats> NPCs 0/1000 (atCap=0) players=1 fps=48.0/20 pressure=0.00 requests=0 deniedCap=0 deniedFPS=0 despawns=0 despawnDenied=0 despawnSubsumption=0 destroys=0 despawnqueue=0 v2=1 [Team_CoreAI][AI][Telemetry]
<2026-12-30T04:31:30.000Z> [Notice] <Population Manager Stats> NPCs 0/1000 (atCap=0) players=1 fps=42.0/20 pressure=0.00 requests=0 deniedCap=0 deniedFPS=0 despawns=0 despawnDenied=0 despawnSubsumption=0 destroys=0 despawnqueue=0 v2=1 [Team_CoreAI][AI][Telemetry]
<2026-12-30T04:32:00.000Z> [Notice] <SystemQuit> CSystem::Quit invoked with - cause=30016, reason=Quit via console command, exitCode=0, thread id=1, main thread id=1 [Team_Unknown][System]
`
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	sess, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if sess.ServerFPS.Samples != 0 || sess.ServerFPS.Source != "no api" {
		t.Fatalf("population manager fps must not be server fps: %+v", sess.ServerFPS)
	}
	if sess.PopMgrFPS.Samples != 3 {
		t.Fatalf("popmgr samples %d", sess.PopMgrFPS.Samples)
	}
	if sess.PopMgrFPS.Min != 42 {
		t.Fatalf("min %v", sess.PopMgrFPS.Min)
	}
	avg := (60.0 + 48.0 + 42.0) / 3
	if sess.PopMgrFPS.Avg < avg-0.01 || sess.PopMgrFPS.Avg > avg+0.01 {
		t.Fatalf("avg %v want %v", sess.PopMgrFPS.Avg, avg)
	}
	if len(sess.Shards) != 1 || sess.Shards[0].PopMgrFPS.Samples != 3 {
		t.Fatalf("shard popmgr %+v", sess.Shards)
	}
	if sess.Shards[0].ServerFPS.Samples != 0 || sess.Shards[0].ServerFPS.Source != "no api" {
		t.Fatalf("shard server fps %+v", sess.Shards[0].ServerFPS)
	}
}

func TestServerFPSBeforeJoinAttachesToShard(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Game.log")
	log := `<2026-12-29T16:11:40.000Z> [Trace] @session:      '00000000-0000-4000-8000-000000000077'
<2026-12-29T16:11:59.933Z> [Notice] <Population Manager Stats> NPCs 0/1000 (atCap=0) players=1 fps=60.0/20 pressure=0.00 requests=0 deniedCap=0 deniedFPS=0 despawns=0 despawnDenied=0 despawnSubsumption=0 destroys=0 despawnqueue=0 v2=1 [Team_CoreAI][AI][Telemetry]
<2026-12-29T16:12:20.294Z> [Notice] <Population Manager Stats> NPCs 0/1000 (atCap=0) players=1 fps=48.0/20 pressure=0.00 requests=0 deniedCap=0 deniedFPS=0 despawns=0 despawnDenied=0 despawnSubsumption=0 destroys=0 despawnqueue=0 v2=1 [Team_CoreAI][AI][Telemetry]
<2026-12-29T16:14:37.104Z> [Notice] <Join PU> address[203.0.113.5] port[64327] shard[pub_use1b_13459838_160] locationId[-281470681677823] [Team_GameServices][GIM][Matchmaking]
<2026-12-29T16:20:00.000Z> [Notice] <SystemQuit> CSystem::Quit invoked with - cause=30016, reason=Quit via console command, exitCode=0, thread id=1, main thread id=1 [Team_Unknown][System]
`
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	sess, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Shards) != 1 {
		t.Fatalf("shards %d", len(sess.Shards))
	}
	sh := sess.Shards[0]
	if sh.PopMgrFPS.Samples != 2 {
		t.Fatalf("pre-join samples not attached: %+v", sh.PopMgrFPS)
	}
	if sh.ServerFPS.Samples != 0 || sh.ServerFPS.Source != "no api" {
		t.Fatalf("server fps %+v", sh.ServerFPS)
	}
	if sh.PopMgrFPS.Min != 48 {
		t.Fatalf("min %v", sh.PopMgrFPS.Min)
	}
}

func TestBackupLogShardFPS(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "logs", "backup_build13486822_2026-12-29_101126_9c4e.log")
	sess, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Shards) == 0 {
		t.Fatal("expected shard join")
	}
	if sess.Shards[0].PopMgrFPS.Samples == 0 {
		t.Fatalf("historical shard missing population manager fps: %+v", sess.Shards[0])
	}
	if sess.Shards[0].ServerFPS.Samples != 0 || sess.Shards[0].ServerFPS.Source != "no api" {
		t.Fatalf("server fps %+v", sess.Shards[0].ServerFPS)
	}
}

func TestDeactivateMissionStatus(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Game.log")
	log := `<2026-12-30T04:30:05.412Z> [Trace] @session:      '00000000-0000-4000-8000-000000000088'
<2026-12-30T04:31:00.000Z> [Notice] <EndMission> Ending mission for player. MissionId[00000000-0000-4000-8000-000000000001] Player[TestPilot] PlayerId[100000000001] CompletionType[Deactivate] Reason[Mission Ended] [Team_MissionFeatures][Missions]
`
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	sess, err := ParseFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Missions) != 1 || sess.Missions[0].Status != "deactivated" {
		t.Fatalf("missions %+v", sess.Missions)
	}
}
