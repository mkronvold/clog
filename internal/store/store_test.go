package store

import (
	"path/filepath"
	"testing"

	"sclog/internal/query"
)

func TestImportSamplesAndReuse(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "sclog.db"))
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
	again := 0
	for _, s := range sessions {
		for _, sh := range s.Shards {
			if sh.Again {
				again++
			}
		}
	}
	if again == 0 {
		t.Fatal("expected shard reuse tagged again")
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
