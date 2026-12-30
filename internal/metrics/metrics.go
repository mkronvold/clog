package metrics

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/process"
)

const sizeTTL = time.Hour

var (
	sizeMu    sync.Mutex
	sizeCache = map[string]sizeEntry{}
	sizeBusy  = map[string]bool{}
	cachePath string
)

type sizeEntry struct {
	Bytes int64     `json:"bytes"`
	At    time.Time `json:"at"`
}

type Snapshot struct {
	GameRunning    bool    `json:"game_running"`
	PID            int32   `json:"pid,omitempty"`
	ProcessCPU     float64 `json:"process_cpu_percent,omitempty"`
	ProcessRAMMB   float64 `json:"process_ram_mb,omitempty"`
	GPUPercent     float64 `json:"gpu_percent,omitempty"`
	GPUMemUsedMB   float64 `json:"gpu_mem_used_mb,omitempty"`
	HostCPUPercent float64 `json:"host_cpu_percent,omitempty"`
	HostRAMPercent float64 `json:"host_ram_percent,omitempty"`
	DiskFreeGB     float64 `json:"disk_free_gb,omitempty"`
	DiskTotalGB    float64 `json:"disk_total_gb,omitempty"`
	ChannelSizeGB  float64 `json:"channel_size_gb,omitempty"`
	ShaderCacheGB  float64 `json:"shader_cache_gb,omitempty"`
	Screenshots    int     `json:"screenshots,omitempty"`
	CollectedAt    string  `json:"collected_at"`
}

func SetCacheFile(path string) {
	cachePath = path
	loadSizeCache()
}

func Collect(gameDir, shaderDir string) Snapshot {
	s := Snapshot{CollectedAt: time.Now().In(time.Local).Format(time.RFC3339)}
	if pct, err := cpu.Percent(0, false); err == nil && len(pct) > 0 {
		s.HostCPUPercent = pct[0]
	}
	if vm, err := mem.VirtualMemory(); err == nil {
		s.HostRAMPercent = vm.UsedPercent
	}
	if gameDir != "" {
		if u, err := disk.Usage(gameDir); err == nil {
			s.DiskFreeGB = float64(u.Free) / (1 << 30)
			s.DiskTotalGB = float64(u.Total) / (1 << 30)
		}
		s.ChannelSizeGB = float64(cachedDirSize(gameDir)) / (1 << 30)
		s.Screenshots = countScreenshots(gameDir)
	}
	if shaderDir != "" {
		s.ShaderCacheGB = float64(cachedDirSize(shaderDir)) / (1 << 30)
	}
	if p := FindGameProcess(); p != nil {
		s.GameRunning = true
		s.PID = p.Pid
		if c, err := p.CPUPercent(); err == nil {
			s.ProcessCPU = c
		}
		if mi, err := p.MemoryInfo(); err == nil && mi != nil {
			s.ProcessRAMMB = float64(mi.RSS) / (1 << 20)
		}
	}
	if gpu, memUsed, ok := nvidiaSMI(); ok {
		s.GPUPercent = gpu
		s.GPUMemUsedMB = memUsed
	}
	return s
}

// RefreshSizes recomputes folder sizes in the background.
func RefreshSizes(gameDir, shaderDir string) {
	if gameDir != "" {
		go computeAndStore(gameDir)
	}
	if shaderDir != "" {
		go computeAndStore(shaderDir)
	}
}

func GameRunning() bool {
	return FindGameProcess() != nil
}

func FindGameProcess() *process.Process {
	procs, err := process.Processes()
	if err != nil {
		return nil
	}
	for _, p := range procs {
		name, err := p.Name()
		if err != nil {
			continue
		}
		lower := strings.ToLower(name)
		if lower == "starcitizen.exe" || lower == "starcitizen" {
			return p
		}
		if runtime.GOOS != "windows" {
			if cmd, err := p.Cmdline(); err == nil && strings.Contains(strings.ToLower(cmd), "starcitizen.exe") {
				return p
			}
		}
	}
	return nil
}

func cachedDirSize(root string) int64 {
	sizeMu.Lock()
	e, ok := sizeCache[root]
	stale := !ok || time.Since(e.At) >= sizeTTL
	busy := sizeBusy[root]
	sizeMu.Unlock()
	if stale && !busy {
		go computeAndStore(root)
	}
	if ok {
		return e.Bytes
	}
	return 0
}

func computeAndStore(root string) {
	sizeMu.Lock()
	if sizeBusy[root] {
		sizeMu.Unlock()
		return
	}
	sizeBusy[root] = true
	sizeMu.Unlock()

	total := walkSize(root)

	sizeMu.Lock()
	sizeCache[root] = sizeEntry{Bytes: total, At: time.Now()}
	sizeBusy[root] = false
	sizeMu.Unlock()
	saveSizeCache()
}

func walkSize(root string) int64 {
	var total int64
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

func countScreenshots(gameDir string) int {
	n := 0
	for _, sub := range []string{"screenshots", "Screenshots"} {
		dir := filepath.Join(gameDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := strings.ToLower(e.Name())
			if strings.HasSuffix(name, ".jpg") || strings.HasSuffix(name, ".jpeg") || strings.HasSuffix(name, ".png") || strings.HasSuffix(name, ".bmp") {
				n++
			}
		}
	}
	return n
}

func nvidiaSMI() (gpu float64, memUsed float64, ok bool) {
	cmd := exec.Command("nvidia-smi", "--query-gpu=utilization.gpu,memory.used", "--format=csv,noheader,nounits")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, false
	}
	line := strings.TrimSpace(string(out))
	parts := strings.Split(line, ",")
	if len(parts) < 2 {
		return 0, 0, false
	}
	gpu, _ = strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	memUsed, _ = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	return gpu, memUsed, true
}

func loadSizeCache() {
	if cachePath == "" {
		return
	}
	data, err := os.ReadFile(cachePath)
	if err != nil {
		return
	}
	var m map[string]sizeEntry
	if json.Unmarshal(data, &m) != nil {
		return
	}
	sizeMu.Lock()
	for k, v := range m {
		sizeCache[k] = v
	}
	sizeMu.Unlock()
}

func saveSizeCache() {
	if cachePath == "" {
		return
	}
	sizeMu.Lock()
	cp := make(map[string]sizeEntry, len(sizeCache))
	for k, v := range sizeCache {
		cp[k] = v
	}
	sizeMu.Unlock()
	data, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(cachePath), 0o755)
	_ = os.WriteFile(cachePath, data, 0o600)
}
