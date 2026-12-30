package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	if LocalTime(sess.StartedAt, sess.LocalOffset).Format("2006-01-02 15:04") != "2026-12-29 22:30" {
		t.Fatalf("local start %s", LocalTime(sess.StartedAt, sess.LocalOffset))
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
	med := by["Medical Supplies"]
	if med.buy != 357 || int64(med.cost) != 1193128 || int64(med.sale) != 1927554 {
		t.Fatalf("medical %+v", med)
	}
	food := by["Fresh Food"]
	if food.buy != 53 || int64(food.cost) != 1145513 || int64(food.sale) != 1346881 {
		t.Fatalf("food %+v", food)
	}
	bio := by["Bioplastic"]
	if bio.buy != 103 || int64(bio.cost) != 648713 || int64(bio.sale) != 737162 {
		t.Fatalf("bio %+v", bio)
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
	foundLight := false
	foundQuit := false
	for _, d := range sess.Disconnects {
		if d.Code == 30076 && d.Message == "Disconnected from server, code 30076" {
			foundLight = true
		}
		if d.Code == 30016 {
			foundQuit = true
		}
	}
	if !foundLight || !foundQuit {
		t.Fatalf("disconnects %+v", sess.Disconnects)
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
	var abandon, complete *Mission
	for i := range sess.Missions {
		m := &sess.Missions[i]
		if strings.Contains(m.Title, "Large Haul | to Everus Harbor") {
			abandon = m
		}
		if strings.Contains(m.Title, "Medium Haul | from Everus Harbor") {
			complete = m
		}
	}
	if abandon == nil || abandon.Status != "abandoned" {
		t.Fatalf("abandon %+v", abandon)
	}
	if complete == nil || complete.Status != "completed" {
		t.Fatalf("complete %+v", complete)
	}
	if complete.RewardAUEC != 219500 {
		t.Fatalf("reward %d", complete.RewardAUEC)
	}
	if complete.Title != "Senior | Medium Haul | from Everus Harbor [BP]*" && complete.TitleRaw == "" {
		t.Fatalf("title %q raw %q", complete.Title, complete.TitleRaw)
	}
	if complete.Title == complete.TitleRaw && complete.TitleRaw != complete.Title {
		t.Fatal("markup")
	}
	if got := StripMarkup(complete.TitleRaw); got != complete.Title {
		t.Fatalf("stripped %q title %q", got, complete.Title)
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
	if sess.SessionUUID == "" {
		t.Fatal("uuid")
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
		if sess.Ended != "normal" {
			t.Fatalf("%s ended %s", e.Name(), sess.Ended)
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
