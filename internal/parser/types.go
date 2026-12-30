package parser

import "time"

// Session is one game launch, corresponding to one Game.log or backup log.
type Session struct {
	ID          string       `json:"id"`
	SourcePath  string       `json:"source_path"`
	SourceName  string       `json:"source_name"`
	SessionUUID string       `json:"session_uuid,omitempty"`
	StartedAt   time.Time    `json:"started_at"`
	EndedAt     time.Time    `json:"ended_at,omitempty"`
	DurationSec int64        `json:"duration_sec"`
	LocalOffset int          `json:"local_offset_sec"`
	Build       string       `json:"build,omitempty"`
	Version     string       `json:"version,omitempty"`
	Branch      string       `json:"branch,omitempty"`
	Channel     string       `json:"channel,omitempty"`
	Ended       string       `json:"ended"` // normal, crash, unknown, running
	QuitReason  string       `json:"quit_reason,omitempty"`
	Player      string       `json:"player,omitempty"`
	System      SystemInfo   `json:"system"`
	Perf        PerfInfo     `json:"perf"`
	ServerFPS   FPSStats     `json:"server_fps,omitempty"`
	Shards      []ShardJoin  `json:"shards"`
	Disconnects []Disconnect `json:"disconnects"`
	Trades      []Trade      `json:"trades"`
	Missions    []Mission    `json:"missions"`
	Awards      []Award      `json:"awards"`
}

type SystemInfo struct {
	CPU        string  `json:"cpu,omitempty"`
	CPULogical int     `json:"cpu_logical,omitempty"`
	GPU        string  `json:"gpu,omitempty"`
	VRAMMB     int     `json:"vram_mb,omitempty"`
	RAMMB      int     `json:"ram_mb,omitempty"`
	OS         string  `json:"os,omitempty"`
	Resolution string  `json:"resolution,omitempty"`
	CPUPoints  float64 `json:"cpu_points,omitempty"`
	GPUPoints  float64 `json:"gpu_points,omitempty"`
	Executable string  `json:"executable,omitempty"`
}

type PerfInfo struct {
	LevelLoadSec float64 `json:"level_load_sec,omitempty"`
	PSOCacheSec  float64 `json:"pso_cache_sec,omitempty"`
	VKCacheMB    float64 `json:"vk_cache_mb,omitempty"`
	VKCacheSec   float64 `json:"vk_cache_sec,omitempty"`
	FPSMin       float64 `json:"fps_min,omitempty"`
	FPSMax       float64 `json:"fps_max,omitempty"`
	FPSAvg       float64 `json:"fps_avg,omitempty"`
	FPSSamples   int     `json:"fps_samples,omitempty"`
	// FPS* above are Population Manager server FPS samples from Game.log, not client FPS.
	WorkingSetMB int     `json:"working_set_mb,omitempty"`
	PeakCommitMB int     `json:"peak_commit_mb,omitempty"`
}

type ShardJoin struct {
	Shard       string    `json:"shard"`
	Region      string    `json:"region"`
	RegionName  string    `json:"region_name"`
	JoinedAt    time.Time `json:"joined_at"`
	LeftAt      time.Time `json:"left_at,omitempty"`
	DurationSec int64     `json:"duration_sec"`
	Address     string    `json:"address,omitempty"`
	Port        int       `json:"port,omitempty"`
	Again       bool      `json:"again"`
	ServerFPS   FPSStats  `json:"server_fps,omitempty"`
	fpsSum      float64
	fpsN        int
}

// FPSStats is a running average of SERVER frames per second.
// Source is "telemetry" (game.debug.server.fps) or "log" (Population Manager Stats).
// Client FPS is never stored here.
type FPSStats struct {
	Avg     float64 `json:"avg,omitempty"`
	Min     float64 `json:"min,omitempty"`
	Max     float64 `json:"max,omitempty"`
	Samples int     `json:"samples,omitempty"`
	Target  float64 `json:"target,omitempty"`
	Source  string  `json:"source,omitempty"`
}

// AddSample folds one server FPS reading into the running stats.
func (s *FPSStats) AddSample(fps float64, source string) {
	if fps <= 0 {
		return
	}
	if s.Samples == 0 || fps < s.Min {
		s.Min = fps
	}
	if fps > s.Max {
		s.Max = fps
	}
	total := s.Avg*float64(s.Samples) + fps
	s.Samples++
	s.Avg = total / float64(s.Samples)
	if source != "" {
		if s.Source == "" {
			s.Source = source
		} else if s.Source != source {
			s.Source = "mixed"
		}
	}
}

type Disconnect struct {
	At        time.Time `json:"at"`
	Code      int       `json:"code"`
	Reason    string    `json:"reason"`
	GameRules string    `json:"gamerules,omitempty"`
	Remote    bool      `json:"remote"`
	Message   string    `json:"message"`
}

type Trade struct {
	At        time.Time `json:"at"`
	Side      string    `json:"side"` // buy or sell
	Commodity string    `json:"commodity"`
	GUID      string    `json:"guid"`
	SCU       float64   `json:"scu"`
	AUEC      int64     `json:"auec"`
	Shop      string    `json:"shop,omitempty"`
	Location  string    `json:"location,omitempty"`
}

type Mission struct {
	ID         string    `json:"id"`
	TitleRaw   string    `json:"title_raw"`
	Title      string    `json:"title"`
	Status     string    `json:"status"` // accepted, abandoned, failed, completed, deactivated, withdrawn
	AcceptedAt time.Time `json:"accepted_at,omitempty"`
	EndedAt    time.Time `json:"ended_at,omitempty"`
	RewardAUEC int64     `json:"reward_auec,omitempty"`
	XP         int       `json:"xp,omitempty"`
}

type Award struct {
	At        time.Time `json:"at"`
	AUEC      int64     `json:"auec"`
	MissionID string    `json:"mission_id,omitempty"`
}

// Event is a live/watch stream item.
type Event struct {
	Type      string      `json:"type"`
	SessionID string      `json:"session_id,omitempty"`
	At        time.Time   `json:"at"`
	Payload   interface{} `json:"payload,omitempty"`
}
