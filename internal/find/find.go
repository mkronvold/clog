package find

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type Install struct {
	Path       string `json:"path"`
	RealPath   string `json:"real_path"`
	Channel    string `json:"channel"`
	HasGameLog bool   `json:"has_game_log"`
	HasBackups bool   `json:"has_backups"`
	Source     string `json:"source,omitempty"`
}

// Resolve returns the channel folder for a user-selected path.
// The path may be the channel itself, StarCitizen, or Roberts Space Industries.
func Resolve(dir string) (Install, error) {
	if inst, err := Validate(dir); err == nil {
		return inst, nil
	}
	real, err := RealPath(dir)
	if err != nil {
		real = dir
	}
	var found []Install
	for _, p := range channelDirs(real) {
		if inst, err := Validate(p); err == nil {
			found = append(found, inst)
		}
	}
	if len(found) == 0 {
		return Install{Path: dir, RealPath: real}, os.ErrNotExist
	}
	for _, inst := range found {
		if inst.Channel == "LIVE" {
			return inst, nil
		}
	}
	return found[0], nil
}

func Validate(dir string) (Install, error) {
	real, err := RealPath(dir)
	if err != nil {
		real = dir
	}
	inst := Install{Path: dir, RealPath: real, Channel: channelName(real)}
	if st, err := os.Stat(filepath.Join(real, "Game.log")); err == nil && !st.IsDir() {
		inst.HasGameLog = true
	}
	if st, err := os.Stat(filepath.Join(real, "logbackups")); err == nil && st.IsDir() {
		inst.HasBackups = true
	}
	if !inst.HasGameLog && !inst.HasBackups {
		return inst, os.ErrNotExist
	}
	return inst, nil
}

func RealPath(p string) (string, error) {
	if p == "" {
		return "", os.ErrInvalid
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return abs, err
	}
	return resolved, nil
}

func Search() []Install {
	var candidates []string
	if runtime.GOOS == "windows" {
		candidates = append(candidates, windowsCandidates()...)
	} else {
		candidates = append(candidates, linuxCandidates()...)
	}
	return dedupe(candidates)
}

func windowsCandidates() []string {
	var out []string
	for _, drive := range windowsDrives() {
		roots := []string{
			filepath.Join(drive, "Program Files", "Roberts Space Industries"),
			filepath.Join(drive, "Program Files (x86)", "Roberts Space Industries"),
			filepath.Join(drive, "Games", "Roberts Space Industries"),
			filepath.Join(drive, "Games"),
			filepath.Join(drive, "Roberts Space Industries"),
			filepath.Join(drive, "StarCitizen"),
		}
		for _, r := range roots {
			out = append(out, channelDirs(r)...)
		}
		out = append(out, boundedSearch(drive, 5)...)
	}
	return out
}

func linuxCandidates() []string {
	home, _ := os.UserHomeDir()
	var out []string
	prefixes := []string{
		filepath.Join(home, ".wine"),
		filepath.Join(home, ".local", "share", "wineprefixes"),
		filepath.Join(home, "Games"),
		filepath.Join(home, ".lutris"),
		filepath.Join(home, "Games", "star-citizen"),
	}
	// Lutris prefixes
	lutris := filepath.Join(home, "Games")
	_ = filepath.Walk(lutris, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || !info.IsDir() {
			return nil
		}
		if info.Name() == "drive_c" {
			prefixes = append(prefixes, filepath.Dir(path))
			return filepath.SkipDir
		}
		return nil
	})
	// Steam / Proton
	steam := []string{
		filepath.Join(home, ".steam", "steam", "steamapps", "compatdata"),
		filepath.Join(home, ".local", "share", "Steam", "steamapps", "compatdata"),
	}
	for _, s := range steam {
		entries, _ := os.ReadDir(s)
		for _, e := range entries {
			if e.IsDir() {
				prefixes = append(prefixes, filepath.Join(s, e.Name(), "pfx"))
			}
		}
	}
	for _, p := range prefixes {
		driveC := filepath.Join(p, "drive_c")
		if st, err := os.Stat(driveC); err != nil || !st.IsDir() {
			// maybe p itself is a game folder
			out = append(out, channelDirs(p)...)
			continue
		}
		out = append(out, channelDirs(filepath.Join(driveC, "Program Files", "Roberts Space Industries"))...)
		out = append(out, channelDirs(filepath.Join(driveC, "Program Files (x86)", "Roberts Space Industries"))...)
		out = append(out, boundedSearch(driveC, 6)...)
	}
	return out
}

func channelDirs(root string) []string {
	var out []string
	// root may be RSI folder, StarCitizen folder, or channel folder
	candidates := []string{
		root,
		filepath.Join(root, "StarCitizen"),
		filepath.Join(root, "Roberts Space Industries", "StarCitizen"),
	}
	for _, c := range candidates {
		for _, ch := range []string{"LIVE", "PTU", "EPTU", "HOTFIX", "TECH-PREVIEW"} {
			p := filepath.Join(c, ch)
			if isChannel(p) {
				out = append(out, p)
			}
		}
		if isChannel(c) {
			out = append(out, c)
		}
	}
	return out
}

func boundedSearch(root string, maxDepth int) []string {
	var out []string
	root = filepath.Clean(root)
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		depth := 0
		if rel != "." {
			depth = strings.Count(rel, string(os.PathSeparator)) + 1
		}
		if info.IsDir() {
			name := info.Name()
			if skipDir(name) {
				return filepath.SkipDir
			}
			if depth > maxDepth {
				return filepath.SkipDir
			}
			if isChannel(path) {
				out = append(out, path)
				return filepath.SkipDir
			}
		}
		return nil
	})
	return out
}

func skipDir(name string) bool {
	switch strings.ToLower(name) {
	case "windows", "winsxs", "$recycle.bin", "system volume information", "data", "bin64",
		"node_modules", ".git", "programdata", "appdata", "recovery":
		return true
	}
	return false
}

func isChannel(path string) bool {
	base := strings.ToUpper(filepath.Base(path))
	switch base {
	case "LIVE", "PTU", "EPTU", "HOTFIX", "TECH-PREVIEW":
	default:
		return false
	}
	if st, err := os.Stat(filepath.Join(path, "Game.log")); err == nil && !st.IsDir() {
		return true
	}
	if st, err := os.Stat(filepath.Join(path, "logbackups")); err == nil && st.IsDir() {
		return true
	}
	return false
}

func channelName(path string) string {
	return strings.ToUpper(filepath.Base(path))
}

func dedupe(paths []string) []Install {
	byReal := map[string]Install{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		real, err := RealPath(p)
		if err != nil {
			real = p
		}
		if !isChannel(real) && !isChannel(p) {
			continue
		}
		inst, err := Validate(real)
		if err != nil {
			continue
		}
		// Prefer the real path as the displayed path so a junctioned folder collapses to the resolved location.
		inst.Path = real
		inst.RealPath = real
		key := strings.ToLower(real)
		if _, ok := byReal[key]; !ok {
			byReal[key] = inst
		}
	}
	out := make([]Install, 0, len(byReal))
	for _, v := range byReal {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Channel != out[j].Channel {
			return out[i].Channel < out[j].Channel
		}
		return out[i].RealPath < out[j].RealPath
	})
	return out
}

func windowsDrives() []string {
	var drives []string
	for c := 'A'; c <= 'Z'; c++ {
		d := string(c) + `:\`
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			drives = append(drives, string(c)+`:`)
		}
	}
	if len(drives) == 0 {
		// Not on Windows; still allow tests to call this.
		return nil
	}
	return drives
}

type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
}

func Browse(path string) (current string, parent string, entries []DirEntry, err error) {
	if path == "" {
		if runtime.GOOS == "windows" {
			for _, d := range windowsDrives() {
				entries = append(entries, DirEntry{Name: d + `\`, Path: d + `\`, IsDir: true})
			}
			return "", "", entries, nil
		}
		path = "/"
	}
	real, err := RealPath(path)
	if err != nil {
		real = path
	}
	current = real
	parent = filepath.Dir(real)
	if parent == real {
		parent = ""
	}
	list, err := os.ReadDir(real)
	if err != nil {
		return current, parent, nil, err
	}
	for _, e := range list {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		entries = append(entries, DirEntry{
			Name:  name,
			Path:  filepath.Join(real, name),
			IsDir: true,
		})
	}
	sort.Slice(entries, func(i, j int) bool { return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name) })
	return current, parent, entries, nil
}

func ShaderCacheCandidates(gameDir string) []string {
	var out []string
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			out = append(out, filepath.Join(local, "Star Citizen"))
		}
	}
	// Wine: walk up to drive_c
	p := gameDir
	for i := 0; i < 8 && p != "" && p != string(os.PathSeparator); i++ {
		if strings.EqualFold(filepath.Base(p), "drive_c") {
			users := filepath.Join(p, "users")
			entries, _ := os.ReadDir(users)
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				out = append(out,
					filepath.Join(users, e.Name(), "AppData", "Local", "Star Citizen"),
					filepath.Join(users, e.Name(), "Local Settings", "Application Data", "Star Citizen"),
				)
			}
			break
		}
		p = filepath.Dir(p)
	}
	return out
}

func DetectShaderCache(gameDir string) string {
	for _, c := range ShaderCacheCandidates(gameDir) {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return c
		}
	}
	return ""
}
