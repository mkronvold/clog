package parser

import (
	"fmt"
	"time"
)

// InLocal converts t to the machine's local timezone.
func InLocal(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	return t.In(time.Local)
}

// LocalDay returns YYYY-MM-DD in the machine's local timezone.
func LocalDay(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format("2006-01-02")
}

// FormatLocal formats t as a local wall-clock stamp.
func FormatLocal(t time.Time) string {
	return FormatDisplay(t, false, true)
}

// FormatLocalShort formats t as local date and HH:MM.
func FormatLocalShort(t time.Time) string {
	return FormatDisplay(t, false, false)
}

// FormatDisplay formats t in local time. hour12 selects a 12-hour clock.
// seconds includes seconds when true.
func FormatDisplay(t time.Time, hour12, seconds bool) string {
	if t.IsZero() {
		return ""
	}
	local := t.In(time.Local)
	date := local.Format("2006-01-02")
	if !hour12 {
		if seconds {
			return date + " " + local.Format("15:04:05")
		}
		return date + " " + local.Format("15:04")
	}
	hour := local.Hour()
	suffix := "AM"
	if hour >= 12 {
		suffix = "PM"
	}
	hour = hour % 12
	if hour == 0 {
		hour = 12
	}
	if seconds {
		return fmt.Sprintf("%s %d:%02d:%02d %s", date, hour, local.Minute(), local.Second(), suffix)
	}
	return fmt.Sprintf("%s %d:%02d %s", date, hour, local.Minute(), suffix)
}

// FormatClock formats only the local clock portion.
func FormatClock(t time.Time, hour12, seconds bool) string {
	stamp := FormatDisplay(t, hour12, seconds)
	if stamp == "" {
		return ""
	}
	if len(stamp) > 11 {
		return stamp[11:]
	}
	return stamp
}

// JSONTime is RFC3339 with the local offset, or empty when t is zero.
func JSONTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format(time.RFC3339Nano)
}
