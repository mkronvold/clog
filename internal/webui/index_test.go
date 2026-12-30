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
