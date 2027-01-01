package parser

import (
	"fmt"
	"strings"
	"unicode"
)

// ShardDisplay returns a friendly server label. The raw shard id is unchanged.
// If the id does not parse, the raw name is returned.
func ShardDisplay(shard string) string {
	display, _ := ParseShardName(shard)
	return display
}

// ShardVersion returns the build/version parsed from a shard id, or "" when none parses.
func ShardVersion(shard string) string {
	_, version := ParseShardName(shard)
	return version
}

// ParseShardName turns ids such as pub_euw1b_10724199_230 into
// "PU EU West 230 (ver. 10724199)" and the version "10724199".
func ParseShardName(shard string) (display, version string) {
	parts := strings.Split(shard, "_")
	if len(parts) < 4 {
		return shard, ""
	}
	env := shardEnv(parts[0])
	region := shardRegion(parts[1])
	if env == "" || region == "" {
		return shard, ""
	}
	i := 2
	if i+1 < len(parts) && parts[i] == "sc" && parts[i+1] == "alpha" {
		i += 2
	}
	buildAt := -1
	for j := i; j < len(parts); j++ {
		if isBuildID(parts[j]) {
			buildAt = j
			break
		}
	}
	if buildAt < 0 {
		return shard, ""
	}
	shardNum := ""
	for j := i; j < buildAt; j++ {
		if isDigits(parts[j]) {
			shardNum = parts[j]
			break
		}
	}
	ver := []string{parts[buildAt]}
	j := buildAt + 1
	for j < len(parts) && !isDigits(parts[j]) {
		ver = append(ver, parts[j])
		j++
	}
	version = strings.Join(ver, "_")
	if shardNum == "" {
		// Simple form: build first, trailing integer is the shard.
		if j >= len(parts) || !isDigits(parts[len(parts)-1]) {
			return shard, ""
		}
		shardNum = parts[len(parts)-1]
	}
	return fmt.Sprintf("%s %s %s (ver. %s)", env, region, shardNum, version), version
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
	// Strip a trailing zone digit and letter, e.g. use1b -> use, apse2b -> apse.
	trimmed := strings.TrimRightFunc(code, func(r rune) bool {
		return unicode.IsDigit(r) || (r >= 'a' && r <= 'z')
	})
	// TrimRightFunc stops at the first non-matching rune from the right, so
	// use1b loses b then 1 and leaves use. A token that is only letters stays.
	if trimmed == "" {
		trimmed = code
	}
	// If the token had no zone suffix, TrimRightFunc still strips trailing letters.
	// Recompute from the cloud-region prefix instead.
	base := code
	for len(base) > 0 {
		r := rune(base[len(base)-1])
		if unicode.IsDigit(r) || (r >= 'a' && r <= 'z' && len(base) > 0 && hasDigitBeforeSuffix(base)) {
			base = base[:len(base)-1]
			continue
		}
		break
	}
	switch {
	case strings.HasPrefix(base, "apse") || base == "apse":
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
	// use1b: trailing letter is a zone suffix only when a digit precedes it.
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
