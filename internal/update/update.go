package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/mkronvold/clog/internal/version"
)

const (
	ExitUpToDate        = 0
	ExitUpdateAvailable = 10
)

type Release struct {
	Tag     string
	Name    string
	Assets  []Asset
	HTMLURL string
}

type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type CheckResult struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	NoRelease bool   `json:"no_release,omitempty"`
	Asset     string `json:"asset,omitempty"`
	URL       string `json:"url,omitempty"`
}

// ErrNoRelease means the GitHub repository has no published releases yet.
var ErrNoRelease = errors.New("no releases published yet")

// releasesLatestURL is overridden in tests.
var releasesLatestURL = "https://api.github.com/repos/" + version.Repo + "/releases/latest"

// SetReleaseURLForTest points release checks at a local server. The returned
// function restores the previous URL.
func SetReleaseURLForTest(url string) func() {
	prev := releasesLatestURL
	releasesLatestURL = url
	releaseMu.Lock()
	releaseETag = ""
	releaseCache = nil
	releaseMu.Unlock()
	return func() {
		releasesLatestURL = prev
		releaseMu.Lock()
		releaseETag = ""
		releaseCache = nil
		releaseMu.Unlock()
	}
}

func Current() string {
	v := strings.TrimSpace(version.Version)
	if v == "" {
		return "dev"
	}
	return strings.TrimPrefix(v, "v")
}

func Check() (CheckResult, error) {
	rel, err := latestRelease()
	if errors.Is(err, ErrNoRelease) {
		return CheckResult{Current: Current(), NoRelease: true}, nil
	}
	if err != nil {
		return CheckResult{Current: Current()}, err
	}
	latest := strings.TrimPrefix(rel.Tag, "v")
	asset := pickAsset(rel.Assets)
	res := CheckResult{
		Current:   Current(),
		Latest:    latest,
		Available: newer(latest, Current()),
		URL:       rel.HTMLURL,
	}
	if asset != nil {
		res.Asset = asset.Name
	}
	return res, nil
}

// ErrUpdateInProgress is returned when another Apply call is already running.
var ErrUpdateInProgress = errors.New("update already in progress")

var applyMu sync.Mutex

func Apply() error {
	if !applyMu.TryLock() {
		return ErrUpdateInProgress
	}
	defer applyMu.Unlock()
	return applyLocked()
}

func applyLocked() error {
	rel, err := latestRelease()
	if errors.Is(err, ErrNoRelease) {
		return ErrNoRelease
	}
	if err != nil {
		return err
	}
	latest := strings.TrimPrefix(rel.Tag, "v")
	if !newer(latest, Current()) && Current() != "dev" {
		return nil
	}
	asset := pickAsset(rel.Assets)
	if asset == nil {
		return fmt.Errorf("no release asset for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	sumAsset := findAsset(rel.Assets, "checksums.txt")
	if sumAsset == nil {
		return fmt.Errorf("release is missing checksums.txt")
	}
	want, err := checksumFor(sumAsset.URL, asset.Name)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, _ = filepath.EvalSymlinks(exe)
	tmpFile, err := os.CreateTemp(filepath.Dir(exe), ".clog-update-*")
	if err != nil {
		return err
	}
	tmp := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmp)
	if err := download(asset.URL, tmp); err != nil {
		return err
	}
	got, err := fileSHA256(tmp)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("checksum mismatch for %s", asset.Name)
	}
	// Re-read the file that will be renamed so a concurrent writer cannot
	// swap the bytes after the checksum was computed.
	got, err = fileSHA256(tmp)
	if err != nil {
		return err
	}
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("checksum mismatch for %s", asset.Name)
	}
	if err := replaceExecutable(exe, tmp); err != nil {
		return err
	}
	return nil
}

var (
	releaseMu    sync.Mutex
	releaseETag  string
	releaseCache *Release
)

func latestRelease() (*Release, error) {
	req, err := http.NewRequest(http.MethodGet, releasesLatestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "clog/"+Current())
	releaseMu.Lock()
	etag := releaseETag
	cached := releaseCache
	releaseMu.Unlock()
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	cli := &http.Client{Timeout: 20 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified && cached != nil {
		return cached, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNoRelease
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, fmt.Errorf("github releases: HTTP %d", resp.StatusCode)
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("github releases: HTTP %d", resp.StatusCode)
	}
	var raw struct {
		Tag     string  `json:"tag_name"`
		Name    string  `json:"name"`
		HTMLURL string  `json:"html_url"`
		Assets  []Asset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}
	rel := &Release{Tag: raw.Tag, Name: raw.Name, HTMLURL: raw.HTMLURL, Assets: raw.Assets}
	releaseMu.Lock()
	releaseETag = resp.Header.Get("ETag")
	releaseCache = rel
	releaseMu.Unlock()
	return rel, nil
}

func pickAsset(assets []Asset) *Asset {
	want := assetName()
	for i := range assets {
		if assets[i].Name == want {
			return &assets[i]
		}
	}
	// Fall back to a name that contains the OS/arch tokens.
	for i := range assets {
		n := strings.ToLower(assets[i].Name)
		if strings.Contains(n, "checksum") {
			continue
		}
		if runtime.GOOS == "windows" && strings.Contains(n, "windows") && strings.HasSuffix(n, ".exe") {
			return &assets[i]
		}
		if runtime.GOOS == "linux" && strings.Contains(n, "linux") {
			if strings.Contains(n, "cli") {
				continue
			}
			return &assets[i]
		}
	}
	return nil
}

func assetName() string {
	switch {
	case runtime.GOOS == "windows":
		return "clog-windows-amd64.exe"
	case runtime.GOOS == "linux" && !guiBuild():
		return "clog-cli-linux-amd64"
	default:
		return "clog-linux-amd64"
	}
}

func guiBuild() bool {
	// nogui binaries are named clog-cli-* in releases; a local CLI build still
	// reports linux-amd64 unless the executable name contains "cli".
	exe, err := os.Executable()
	if err != nil {
		return true
	}
	return !strings.Contains(strings.ToLower(filepath.Base(exe)), "cli")
}

func findAsset(assets []Asset, name string) *Asset {
	for i := range assets {
		if assets[i].Name == name {
			return &assets[i]
		}
	}
	return nil
}

func checksumFor(url, name string) (string, error) {
	body, err := downloadBytes(url)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && (fields[1] == name || strings.HasSuffix(fields[1], "/"+name) || strings.TrimPrefix(fields[1], "*") == name) {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("checksums.txt has no entry for %s", name)
}

func download(url, dest string) error {
	data, err := downloadBytes(url)
	if err != nil {
		return err
	}
	return os.WriteFile(dest, data, 0o755)
}

func downloadBytes(url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "clog/"+Current())
	cli := &http.Client{Timeout: 120 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("download %s: HTTP %d", url, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func newer(latest, current string) bool {
	if current == "" || current == "dev" {
		return latest != "" && latest != "dev"
	}
	return compareSemver(latest, current) > 0
}

func compareSemver(a, b string) int {
	as := strings.Split(strings.TrimPrefix(a, "v"), ".")
	bs := strings.Split(strings.TrimPrefix(b, "v"), ".")
	n := len(as)
	if len(bs) > n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		var ai, bi int
		if i < len(as) {
			fmt.Sscanf(as[i], "%d", &ai)
		}
		if i < len(bs) {
			fmt.Sscanf(bs[i], "%d", &bi)
		}
		if ai > bi {
			return 1
		}
		if ai < bi {
			return -1
		}
	}
	return 0
}
