package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/parser"
	"github.com/mkronvold/clog/internal/store"
	"github.com/mkronvold/clog/internal/telemetry"
)

func TestUECObservationRecordsSnapshotOnce(t *testing.T) {
	snap := telemetry.Snapshot{HasUEC: true, UEC: 50000, UpdatedAt: "2026-12-30T04:00:05Z"}
	at, key, ok := uecObservation(snap, "")
	if !ok || key != snap.UpdatedAt || !at.Equal(time.Date(2026, 12, 30, 4, 0, 5, 0, time.UTC)) {
		t.Fatalf("first observation %v %s %v", at, key, ok)
	}
	if _, _, ok := uecObservation(snap, key); ok {
		t.Fatal("stalled snapshot recorded again")
	}
	next := snap
	next.UpdatedAt = "2026-12-30T04:00:06Z"
	next.UEC = 49000
	at, _, ok = uecObservation(next, key)
	if !ok || !at.Equal(time.Date(2026, 12, 30, 4, 0, 6, 0, time.UTC)) {
		t.Fatalf("next frame %v %v", at, ok)
	}
}

func TestStatusUsesLiveFPSAfterShardSwitch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	t.Setenv("LOCALAPPDATA", dir)

	st, err := store.Open(filepath.Join(dir, "clog.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	sess, err := parser.ParseFile(filepath.Join("..", "..", "testdata", "logs", "backup_build13486822_2026-12-26_140831_2f41.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(sess.Shards) < 2 {
		t.Fatalf("need a shard switch, got %d shards", len(sess.Shards))
	}
	shardA := sess.Shards[0].Shard
	shardB := sess.Shards[len(sess.Shards)-1].Shard
	if shardA == shardB {
		t.Fatalf("fixture stayed on %s", shardA)
	}

	var aFPS parser.FPSStats
	aFPS.AddFrame(28, 40, 1)
	aFPS.AddFrame(26, 50, 2)
	sess.Shards[0].ServerFPS = aFPS
	sess.ServerFPS = aFPS
	for i := 1; i < len(sess.Shards); i++ {
		sess.Shards[i].ServerFPS = parser.FPSStats{Source: "no api"}
	}
	if err := st.UpsertSession(sess); err != nil {
		t.Fatal(err)
	}

	a := &App{Store: st, Tele: telemetry.New("", "")}

	stNoLive := a.Status()
	if stNoLive.CurrentShard != shardB {
		t.Fatalf("current shard %q, want %q", stNoLive.CurrentShard, shardB)
	}
	if stNoLive.ServerFPS.Samples != 0 || stNoLive.ServerFPS.Avg == aFPS.Avg {
		t.Fatalf("empty shard B kept shard A fps: %+v", stNoLive.ServerFPS)
	}
	if stNoLive.ServerFPS.Source != "no api" {
		t.Fatalf("source %q", stNoLive.ServerFPS.Source)
	}

	a.Tele.ReplaceSnapshot(telemetry.Snapshot{ServerFPS: 22, HasServer: true, Shard: shardB})
	stLive := a.Status()
	if stLive.CurrentShard != shardB {
		t.Fatalf("current shard %q, want %q", stLive.CurrentShard, shardB)
	}
	if stLive.ServerFPS.Avg != 22 || stLive.ServerFPS.Source != "telemetry" || stLive.ServerFPS.Samples != 1 {
		t.Fatalf("live fallback did not supply shard B: %+v", stLive.ServerFPS)
	}
	if stLive.ServerFPS.Avg == aFPS.Avg {
		t.Fatalf("reported shard A fps with current shard B: %+v", stLive.ServerFPS)
	}
}
