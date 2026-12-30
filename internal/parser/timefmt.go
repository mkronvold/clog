package parser

import "time"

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
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format("2006-01-02 15:04:05")
}

// FormatLocalShort formats t as local date and HH:MM.
func FormatLocalShort(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format("2006-01-02 15:04")
}

// JSONTime is RFC3339 with the local offset, or empty when t is zero.
func JSONTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format(time.RFC3339Nano)
}
