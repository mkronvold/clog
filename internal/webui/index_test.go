package webui

import (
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
