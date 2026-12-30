package query

import "testing"

func TestSortServersMissingLast(t *testing.T) {
	named := "majestic_galaxy"
	rows := []ServerRow{
		{Shard: "b", ShardNameSource: "no api", Joins: 1},
		{Shard: "a", ShardName: &named, ShardNameSource: "telemetry", Joins: 3},
		{Shard: "c", ShardNameSource: "no api", Joins: 2},
	}
	SortServers(rows, "name", false)
	if rows[0].Shard != "a" || rows[1].Shard != "b" || rows[2].Shard != "c" {
		t.Fatalf("asc name order %+v", rows)
	}
	SortServers(rows, "name", true)
	if rows[0].Shard != "a" || rows[1].ShardNameSource != "no api" || rows[2].ShardNameSource != "no api" {
		t.Fatalf("no api should stay last on desc: %+v", rows)
	}
}
