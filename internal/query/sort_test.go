package query

import (
	"testing"

	"github.com/mkronvold/clog/internal/parser"
)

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

func TestSortServersLastJoinedUsesInstants(t *testing.T) {
	rows := []ServerRow{
		{Shard: "newer", LastJoined: "2026-11-01T01:10:00-05:00"},
		{Shard: "older", LastJoined: "2026-11-01T01:50:00-04:00"},
	}
	SortServers(rows, "last", true)
	if rows[0].Shard != "newer" {
		t.Fatalf("dst order %+v", rows)
	}
}

func TestSortServersBuildAndVersionNumeric(t *testing.T) {
	rows := []ServerRow{
		{Shard: "short", Build: "9999999", Version: "4.9.0"},
		{Shard: "long", Build: "10724199_glow", Version: "4.10.1"},
	}
	SortServers(rows, "build", false)
	if rows[0].Shard != "short" || rows[1].Shard != "long" {
		t.Fatalf("build order %+v", rows)
	}
	SortServers(rows, "version", false)
	if rows[0].Shard != "short" || rows[1].Shard != "long" {
		t.Fatalf("version order %+v", rows)
	}
}

func TestSortServersDefaultLastJoined(t *testing.T) {
	rows := []ServerRow{
		{Shard: "old", LastJoined: "2026-12-01T00:00:00Z"},
		{Shard: "new", LastJoined: "2026-12-30T00:00:00Z"},
	}
	SortServers(rows, "", false)
	if rows[0].Shard != "new" {
		t.Fatalf("default order %+v", rows)
	}
}

func TestSortServersVersionMissingLast(t *testing.T) {
	rows := []ServerRow{
		{Shard: "none"},
		{Shard: "built", Version: "5.0.0"},
	}
	SortServers(rows, "version", false)
	if rows[0].Shard != "built" || rows[1].Version != "" {
		t.Fatalf("version asc %+v", rows)
	}
	SortServers(rows, "version", true)
	if rows[0].Shard != "built" || rows[1].Version != "" {
		t.Fatalf("version desc %+v", rows)
	}
}

func TestSortServersNoAPILast(t *testing.T) {
	var tele parser.FPSStats
	tele.AddFrame(24, 40, 1)
	tele.AddFrame(22, 50, 2)
	rows := []ServerRow{
		{Shard: "missing", ServerFPS: parser.FPSStats{Source: "no api"}, Joins: 1},
		{Shard: "live", ServerFPS: tele, Joins: 2},
		{Shard: "empty", ServerFPS: parser.FPSStats{}, Joins: 3},
	}
	for _, col := range []string{"source", "fps", "frame"} {
		for _, desc := range []bool{false, true} {
			cp := append([]ServerRow(nil), rows...)
			SortServers(cp, col, desc)
			if cp[0].Shard != "live" {
				t.Fatalf("%s desc=%v first=%s want live: %+v", col, desc, cp[0].Shard, cp)
			}
			if cp[1].ServerFPS.Samples != 0 || cp[2].ServerFPS.Samples != 0 {
				t.Fatalf("%s desc=%v missing rows not last: %+v", col, desc, cp)
			}
		}
	}
}
