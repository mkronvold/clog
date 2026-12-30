package telemetry

import (
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mkronvold/clog/internal/parser"
)

var (
	reAttrPass = regexp.MustCompile(`(?i)GameTelemetryPassphrase[^A-Za-z0-9]*([!-~]{4,128})`)
	reCfgPass  = regexp.MustCompile(`(?i)server\.game\.telemetry\.passphrase\s*=\s*(\S+)`)
)

type FoundPassphrase struct {
	Value  string `json:"-"`
	Source string `json:"source,omitempty"`
	Found  bool   `json:"found"`
}

// FindPassphrase reads the game profile and user.cfg without writing anything.
// Manual entry remains the override for connecting to another system.
func FindPassphrase(gameDir string) FoundPassphrase {
	if gameDir == "" {
		return FoundPassphrase{}
	}
	candidates := []string{
		filepath.Join(gameDir, "USER", "Client", "0", "Profiles", "default", "attributes.xml"),
		filepath.Join(gameDir, "user", "client", "0", "Profiles", "default", "attributes.xml"),
		filepath.Join(gameDir, "user.cfg"),
	}
	for _, p := range candidates {
		data, err := readShared(p)
		if err != nil {
			continue
		}
		text := string(data)
		if m := reCfgPass.FindStringSubmatch(text); m != nil {
			v := strings.Trim(m[1], `"'`)
			if v != "" {
				return FoundPassphrase{Value: v, Source: p, Found: true}
			}
		}
		if v := extractAttr(text); v != "" {
			return FoundPassphrase{Value: v, Source: p, Found: true}
		}
	}
	return FoundPassphrase{}
}

func extractAttr(text string) string {
	// attributes.xml stores options as name="GameTelemetryPassphrase" value="..."
	low := strings.ToLower(text)
	idx := strings.Index(low, "gametelemetrypassphrase")
	if idx < 0 {
		return ""
	}
	rest := text[idx:]
	if i := strings.Index(strings.ToLower(rest), "value=\""); i >= 0 {
		rest = rest[i+7:]
		if j := strings.Index(rest, "\""); j > 0 {
			return rest[:j]
		}
	}
	if m := reAttrPass.FindStringSubmatch(text); m != nil {
		return m[1]
	}
	return ""
}

func readShared(path string) ([]byte, error) {
	f, err := parser.OpenReadOnly(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
