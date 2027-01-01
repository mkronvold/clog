package webui

import (
	"os/exec"
	"strings"
	"testing"
)

func TestIndexHTMLAppliesScaleBeforePaint(t *testing.T) {
	html, err := IndexHTML(150)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	if !strings.Contains(text, `html{--ui-zoom:1.5;zoom:1.5}`) {
		t.Fatalf("missing boot scale: %s", text)
	}
	if strings.Index(text, "ui-scale-boot") > strings.Index(text, "</head>") {
		t.Fatal("scale boot style must be in the document head")
	}
}

func TestFormatRangeDropsEndDate(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping formatRange JavaScript test")
	}
	raw, err := FS.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)
	start := strings.Index(js, "let timePrefs")
	end := strings.Index(js, "function auec(")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("time helpers missing")
	}
	script := js[start:end] + `
timePrefs = { hour12: false, seconds: true };
const got = formatRange("2026-12-30T04:30:05", "2026-12-31T01:02:03");
if (!got.startsWith("2026-12-30 ") || !got.endsWith("01:02:03") || got.includes("2026-12-31")) {
  console.error(got);
  process.exit(1);
}
timePrefs = { hour12: true, seconds: false };
const ampm = formatRange("2026-12-30T04:30:05", "2026-12-30T16:05:00");
if (!ampm.endsWith("4:05 PM") || ampm.includes("2026-12-30 4:05")) {
  console.error(ampm);
  process.exit(1);
}
timePrefs = { hour12: false, seconds: true };
const later = missionSessionRange([
  { accepted_at: "2026-12-30T04:00:00", ended_at: "2026-12-30T05:00:00" },
  { accepted_at: "2026-12-30T06:00:00", ended_at: "" },
], "2026-12-30T06:30:00");
if (!later.startsWith("2026-12-30 04:00:00") || !later.endsWith("06:30:00")) {
  console.error(later);
  process.exit(1);
}
`
	cmd := exec.Command(node, "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("formatRange: %v\n%s", err, out)
	}
}

func TestCostEditorOnlyOnAcceptanceRows(t *testing.T) {
	raw, err := FS.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(raw)
	if !strings.Contains(js, "function hasAcceptance(m)") {
		t.Fatal("missing acceptance check")
	}
	start := strings.Index(js, "function costEditable(m)")
	if start < 0 {
		t.Fatal("missing costEditable")
	}
	fn := js[start:]
	if end := strings.Index(fn, "\nfunction "); end > 0 {
		fn = fn[:end]
	}
	if !strings.Contains(fn, "hasAcceptance(m)") {
		t.Fatalf("cost editor is not limited to acceptance rows: %s", fn)
	}
}
