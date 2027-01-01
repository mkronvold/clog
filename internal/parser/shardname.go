package parser

import (
	"fmt"
	"strings"
	"unicode"
)

// ShardParts is the parsed form of a shard id.
type ShardParts struct {
	Display string
	Build   string
	Version string
	Shard   string
	OK      bool
}

// ShardDisplay returns env, region, and the trailing shard number.
// If the id does not parse, the raw name is returned.
func ShardDisplay(shard string) string {
	p := ParseShardName(shard)
	if !p.OK {
		return shard
	}
	return p.Display
}

// ShardBuild returns the build parsed from a shard id, or "" when none parses.
func ShardBuild(shard string) string {
	return ParseShardName(shard).Build
}

// ShardVersion returns the sc_alpha release parsed from a shard id, or "" when none parses.
func ShardVersion(shard string) string {
	return ParseShardName(shard).Version
}

// ParseShardName reads ids such as pub_euw1b_10724199_230.
// The final trailing integer is always the shard number.
func ParseShardName(shard string) ShardParts {
	parts := strings.Split(shard, "_")
	if len(parts) < 4 {
		return ShardParts{Display: shard}
	}
	env := shardEnv(parts[0])
	region := shardRegion(parts[1])
	if env == "" || region == "" || !isDigits(parts[len(parts)-1]) {
		return ShardParts{Display: shard}
	}
	shardNum := parts[len(parts)-1]
	i := 2
	version := ""
	if i+1 < len(parts)-1 && parts[i] == "sc" && parts[i+1] == "alpha" {
		i += 2
		if i < len(parts)-1 && isDigits(parts[i]) {
			version = releaseVersion(parts[i])
			i++
		}
	}
	build := ""
	for j := i; j < len(parts)-1; j++ {
		if !isBuildID(parts[j]) {
			continue
		}
		toks := []string{parts[j]}
		for k := j + 1; k < len(parts)-1 && !isDigits(parts[k]); k++ {
			toks = append(toks, parts[k])
		}
		build = strings.Join(toks, "_")
		break
	}
	return ShardParts{
		Display: fmt.Sprintf("%s %s %s", env, region, shardNum),
		Build:   build,
		Version: version,
		Shard:   shardNum,
		OK:      true,
	}
}

// releaseVersion turns sc_alpha digits into a dotted release.
// Three digits are X.Y.Z. Four digits stay raw because 4101 could be 4.10.1 or 41.0.1.
func releaseVersion(digits string) string {
	if len(digits) == 3 {
		return fmt.Sprintf("%c.%c.%c", digits[0], digits[1], digits[2])
	}
	return digits
}

func shardEnv(prefix string) string {
	switch strings.ToLower(prefix) {
	case "pub":
		return "PU"
	case "ptu":
		return "PTU"
	case "eptu":
		return "EPTU"
	case "tech", "techpreview", "tech-preview":
		return "TECH"
	case "hotfix":
		return "HOTFIX"
	case "":
		return ""
	default:
		return strings.ToUpper(prefix)
	}
}

func shardRegion(token string) string {
	code := strings.ToLower(token)
	base := code
	for len(base) > 0 {
		r := rune(base[len(base)-1])
		if unicode.IsDigit(r) || (r >= 'a' && r <= 'z' && hasDigitBeforeSuffix(base)) {
			base = base[:len(base)-1]
			continue
		}
		break
	}
	switch {
	case strings.HasPrefix(base, "apse"):
		return "AU"
	case strings.HasPrefix(base, "ape"):
		return "AP East"
	case strings.HasPrefix(base, "use"):
		return "US East"
	case strings.HasPrefix(base, "usw"):
		return "US West"
	case strings.HasPrefix(base, "euw"):
		return "EU West"
	case strings.HasPrefix(base, "euc"):
		return "EU Central"
	default:
		return ""
	}
}

func hasDigitBeforeSuffix(base string) bool {
	if len(base) < 2 {
		return false
	}
	last := rune(base[len(base)-1])
	if last >= 'a' && last <= 'z' {
		return unicode.IsDigit(rune(base[len(base)-2]))
	}
	return true
}

func isBuildID(s string) bool {
	return len(s) >= 7 && isDigits(s)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ApplyShardLabels fills display, build, and version on each join.
// Log or API values win; a conflicting name-derived build is kept as build_from_name.
func ApplyShardLabels(s *Session) {
	if s == nil {
		return
	}
	logVersion := DisplayVersion(s)
	for i := range s.Shards {
		sh := &s.Shards[i]
		parts := ParseShardName(sh.Shard)
		sh.ShardDisplay = ShardDisplay(sh.Shard)
		sh.BuildFromName = parts.Build
		if s.Build != "" {
			sh.Build = s.Build
		} else {
			sh.Build = parts.Build
		}
		if logVersion != "" {
			sh.Version = logVersion
		} else {
			sh.Version = parts.Version
		}
	}
}
