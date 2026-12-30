package webui

import (
	"fmt"
	"strings"

	"github.com/mkronvold/clog/internal/config"
)

// IndexHTML returns the UI document with the saved scale applied before first paint.
func IndexHTML(scale int) ([]byte, error) {
	raw, err := FS.ReadFile("static/index.html")
	if err != nil {
		return nil, err
	}
	scale = config.ClampUIScale(scale)
	boot := fmt.Sprintf(`<style id="ui-scale-boot">html{--ui-zoom:%g;zoom:%g}</style>`, float64(scale)/100, float64(scale)/100)
	html := strings.Replace(string(raw), "</head>", boot+"\n</head>", 1)
	return []byte(html), nil
}
