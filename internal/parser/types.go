package parser

import (
	"encoding/json"
	"time"
)

// Session is one game launch, corresponding to one Game.log or backup log.
type Session struct {
	ID          string     `json:"id"`
	SourcePath  string     `json:"source_path"`
	SourceName  string     `json:"source_name"`
	SessionUUID string     `json:"session_uuid,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     time.Time  `json:"ended_at,omitempty"`
	DurationSec int64      `json:"duration_sec"`
	LocalOffset int        `json:"local_offset_sec"`
	Build       string     `json:"build,omitempty"`
	Version     string     `json:"version,omitempty"`
	Branch      string     `json:"branch,omitempty"`
	Channel     string     `json:"channel,omitempty"`
	Ended       string     `json:"ended"` // normal, crash, unknown, running
	QuitReason  string     `json:"quit_reason,omitempty"`
	Player      string     `json:"player,omitempty"`
	System      SystemInfo `json:"system"`
	Perf        PerfInfo   `json:"perf"`
	ServerFPS   FPSStats   `json:"server_fps,omitempty"`
	// PopMgrFPS is the Game.log Population Manager fps= value. It is not server FPS.
	PopMgrFPS   FPSStats     `json:"popmgr_fps,omitempty"`
	Shards      []ShardJoin  `json:"shards"`
	Disconnects []Disconnect `json:"disconnects"`
	Trades      []Trade      `json:"trades"`
	Missions    []Mission    `json:"missions"`
	Awards      []Award      `json:"awards"`
	WalletMoves []WalletMove `json:"wallet_moves,omitempty"`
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
	WorkingSetMB int     `json:"working_set_mb,omitempty"`
	PeakCommitMB int     `json:"peak_commit_mb,omitempty"`
}

type ShardJoin struct {
	Shard       string    `json:"shard"`
	Region      string    `json:"region"`
	RegionShort string    `json:"region_short,omitempty"`
	RegionName  string    `json:"region_name"`
	JoinedAt    time.Time `json:"joined_at"`
	LeftAt      time.Time `json:"left_at,omitempty"`
	DurationSec int64     `json:"duration_sec"`
	Address     string    `json:"address,omitempty"`
	Port        int       `json:"port,omitempty"`
	Again       bool      `json:"again"`
	ServerFPS   FPSStats  `json:"server_fps,omitempty"`
	PopMgrFPS   FPSStats  `json:"popmgr_fps,omitempty"`
	// ShardName is the telemetry display name. Empty when telemetry never supplied one.
	ShardName       string `json:"shard_name"`
	ShardNameSource string `json:"shard_name_source,omitempty"`
	ShardDisplay    string `json:"shard_display,omitempty"`
	Build           string `json:"build,omitempty"`
	Version         string `json:"version,omitempty"`
	BuildFromName   string `json:"build_from_name,omitempty"`
	fpsSum          float64
	fpsN            int
}

// MarshalJSON emits region as the short label and keeps the raw shard code in region_code.
func (s ShardJoin) MarshalJSON() ([]byte, error) {
	short := s.RegionShort
	if short == "" {
		short = RegionShort(s.Region)
	}
	type out struct {
		Shard           string    `json:"shard"`
		Region          string    `json:"region"`
		RegionCode      string    `json:"region_code,omitempty"`
		RegionShort     string    `json:"region_short,omitempty"`
		RegionName      string    `json:"region_name"`
		JoinedAt        time.Time `json:"joined_at"`
		LeftAt          time.Time `json:"left_at,omitempty"`
		DurationSec     int64     `json:"duration_sec"`
		Address         string    `json:"address,omitempty"`
		Port            int       `json:"port,omitempty"`
		Again           bool      `json:"again"`
		ServerFPS       FPSStats  `json:"server_fps,omitempty"`
		PopMgrFPS       FPSStats  `json:"popmgr_fps,omitempty"`
		ShardName       *string   `json:"shard_name"`
		ShardNameSource string    `json:"shard_name_source"`
		ShardDisplay    string    `json:"shard_display"`
		Build           string    `json:"build,omitempty"`
		Version         string    `json:"version,omitempty"`
		BuildFromName   string    `json:"build_from_name,omitempty"`
	}
	source := s.ShardNameSource
	var name *string
	if s.ShardName != "" && source != "no api" {
		n := s.ShardName
		name = &n
		if source == "" {
			source = "telemetry"
		}
	} else {
		source = "no api"
	}
	display := s.ShardDisplay
	if display == "" {
		display = ShardDisplay(s.Shard)
	}
	return json.Marshal(out{
		Shard: s.Shard, Region: short, RegionCode: s.Region, RegionShort: short, RegionName: s.RegionName,
		JoinedAt: s.JoinedAt, LeftAt: s.LeftAt, DurationSec: s.DurationSec,
		Address: s.Address, Port: s.Port, Again: s.Again, ServerFPS: s.ServerFPS, PopMgrFPS: s.PopMgrFPS,
		ShardName: name, ShardNameSource: source,
		ShardDisplay: display, Build: s.Build, Version: s.Version, BuildFromName: s.BuildFromName,
	})
}

// DisplayShardName is the label shown next to a shard id.
func (s ShardJoin) DisplayShardName() string {
	if s.ShardName != "" && s.ShardNameSource != "no api" {
		return s.ShardName
	}
	return "no api"
}

// FPSStats is a running average of server frames per second from the telemetry API
// (game.debug.server.fps). Source is "telemetry", or "no api" when the API has no samples.
// Population Manager log values and client FPS are never stored here.
type FPSStats struct {
	Avg     float64 `json:"avg,omitempty"`
	Min     float64 `json:"min,omitempty"`
	Max     float64 `json:"max,omitempty"`
	Samples int     `json:"samples,omitempty"`
	Target  float64 `json:"target,omitempty"`
	Source  string  `json:"source,omitempty"`
	// WorstFrameMS is the longest server frame time seen, in milliseconds. Telemetry only.
	WorstFrameMS float64 `json:"worst_frame_ms,omitempty"`
	// Overruns is the total server hitch/overrun frames attributed to this session or join. Telemetry only.
	Overruns int `json:"overruns,omitempty"`
	// FrameSamples counts telemetry frames that included server frame stats.
	FrameSamples int `json:"frame_samples,omitempty"`
	// LastHitch is the previous cumulative hitch counter, used to attribute deltas.
	LastHitch uint32 `json:"last_hitch,omitempty"`
	HitchInit bool   `json:"hitch_init,omitempty"`
}

// AddSample folds one telemetry server FPS reading into the running stats.
// Values are stored unchanged, including readings above 30.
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
		if s.Source == "" || s.Source == "no api" {
			s.Source = source
		} else if s.Source != source {
			s.Source = "mixed"
		}
	}
}

// AddFrame folds one telemetry ServerPerformance sample into the stats.
// hitch is treated as a cumulative counter: the first sample sets the baseline,
// later increases add the delta, and a drop is treated as a counter reset.
func (s *FPSStats) AddFrame(fps, maxFrameMS float64, hitch uint32) {
	s.AddSample(fps, "telemetry")
	if maxFrameMS > s.WorstFrameMS {
		s.WorstFrameMS = maxFrameMS
	}
	if s.FrameSamples == 0 && maxFrameMS > 0 {
		s.WorstFrameMS = maxFrameMS
	}
	s.FrameSamples++
	if !s.HitchInit {
		s.LastHitch = hitch
		s.HitchInit = true
		return
	}
	if hitch >= s.LastHitch {
		s.Overruns += int(hitch - s.LastHitch)
	} else {
		s.Overruns += int(hitch)
	}
	s.LastHitch = hitch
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
	Virtual   bool      `json:"virtual,omitempty"`
	MissionID string    `json:"mission_id,omitempty"`
	Kind      string    `json:"kind,omitempty"` // cost or payout for virtual contract entries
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
	// Contract money. Nil amounts stay empty in the UI ("—" / "no api").
	ContractCostAUEC *int64 `json:"contract_cost_auec"`
	PayoutAUEC       *int64 `json:"payout_auec"`
	NetAUEC          *int64 `json:"net_auec"`
	CostSource       string `json:"cost_source,omitempty"`
	PayoutSource     string `json:"payout_source,omitempty"`
	PayoutAPIAUEC    *int64 `json:"payout_api_auec,omitempty"`
	PayoutMismatch   bool   `json:"payout_mismatch,omitempty"`
}

// WalletMove is a log event that can move uec_balance or mark a contract boundary.
type WalletMove struct {
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	MissionID string    `json:"mission_id,omitempty"`
	Delta     int64     `json:"delta,omitempty"`
	Known     bool      `json:"known,omitempty"`
	Award     int64     `json:"award,omitempty"`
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
