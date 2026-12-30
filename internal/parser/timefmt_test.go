package parser

import (
	"testing"
	"time"
)

func TestFormatDisplay(t *testing.T) {
	loc := time.FixedZone("test", 0)
	prev := time.Local
	time.Local = loc
	defer func() { time.Local = prev }()

	midnight := time.Date(2026, 12, 30, 0, 0, 5, 0, loc)
	noon := time.Date(2026, 12, 30, 12, 0, 0, 0, loc)
	afternoon := time.Date(2026, 12, 30, 13, 5, 9, 0, loc)

	cases := []struct {
		t       time.Time
		hour12  bool
		seconds bool
		want    string
	}{
		{midnight, false, true, "2026-12-30 00:00:05"},
		{midnight, false, false, "2026-12-30 00:00"},
		{midnight, true, true, "2026-12-30 12:00:05 AM"},
		{midnight, true, false, "2026-12-30 12:00 AM"},
		{noon, false, true, "2026-12-30 12:00:00"},
		{noon, false, false, "2026-12-30 12:00"},
		{noon, true, true, "2026-12-30 12:00:00 PM"},
		{noon, true, false, "2026-12-30 12:00 PM"},
		{afternoon, false, true, "2026-12-30 13:05:09"},
		{afternoon, true, true, "2026-12-30 1:05:09 PM"},
		{afternoon, true, false, "2026-12-30 1:05 PM"},
	}
	for _, tc := range cases {
		if got := FormatDisplay(tc.t, tc.hour12, tc.seconds); got != tc.want {
			t.Fatalf("FormatDisplay(%v, %v, %v)=%q want %q", tc.t, tc.hour12, tc.seconds, got, tc.want)
		}
	}
	if FormatDisplay(time.Time{}, true, true) != "" {
		t.Fatal("zero time should format empty")
	}
}
