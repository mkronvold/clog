package parser

import (
	"bufio"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var (
	lineTS = regexp.MustCompile(`^<([^>]+)>\s?(.*)$`)

	reBackupAttach = regexp.MustCompile(`BackupNameAttachment="\s*Build\((\d+)\)\s+(\d{1,2}\s+\w+\s+\d{2}\s+\(\d{2}\s+\d{2}\s+\d{2}\))"`)
	reLogStarted   = regexp.MustCompile(`^Log started on `)
	reFileVersion  = regexp.MustCompile(`^FileVersion:\s+(\S+)`)
	reProductVer   = regexp.MustCompile(`^ProductVersion:\s+(\S+)`)
	reExecutable   = regexp.MustCompile(`^Executable:\s+(.+)$`)
	reHostCPU      = regexp.MustCompile(`^Host CPU:\s+(.+)$`)
	reCPUCount     = regexp.MustCompile(`^Logical CPU Count:\s+(\d+)`)
	reSessionUUID  = regexp.MustCompile(`@session:\s+'([^']+)'`)
	reBranch       = regexp.MustCompile(`^Branch:\s+(\S+)`)
	reChangelist   = regexp.MustCompile(`^Changelist:\s+(\d+)`)
	reBuildVer     = regexp.MustCompile(`build_version\[(\d+)\]`)
	reLocalTime    = regexp.MustCompile(`Local time is (\d{2}:\d{2}:\d{2}) (\d{2}/\d{2}/\d{2})`)
	reMemory       = regexp.MustCompile(`^(\d+)MB physical memory installed`)
	reWorkingSet   = regexp.MustCompile(`^(\d+)MB working set, \d+MB commit size \((\d+)MB peak\)`)
	reResolution   = regexp.MustCompile(`Current display mode is (\d+x\d+)`)
	reOS           = regexp.MustCompile(`^(Windows .+|Linux .+)$`)
	reGPUAdapter   = regexp.MustCompile(`^- (.+) \(vendor = 0x[0-9a-fA-F]+, device = 0x[0-9a-fA-F]+\)`)
	reDedicatedMem = regexp.MustCompile(`Dedicated video memory:\s+(\d+)\s+MB`)
	reGPUVidMem    = regexp.MustCompile(`GPU: DedicatedVidMemMB = (\d+)`)
	rePerfIndex    = regexp.MustCompile(`Performance Index:\s+([0-9.]+) \(CPU\), ([0-9.]+) \(GPU\)`)
	rePSOCache     = regexp.MustCompile(`Loaded PSOCache \(\d+ entries\)\(([0-9.]+)s\)`)
	reVKCache      = regexp.MustCompile(`Loaded cache \(([0-9.]+)mb\)\(([0-9.]+)s\)`)
	reLevelLoad    = regexp.MustCompile(`^Level load completed`)
	reFPS          = regexp.MustCompile(`fps=([0-9.]+)/([0-9.]+)`)
	reJoinPU       = regexp.MustCompile(`<Join PU> address\[([^\]]+)\] port\[(\d+)\] shard\[([^\]]+)\]`)
	reLocationInv  = regexp.MustCompile(`RequestLocationInventory>.*Location\[([^\]]+)\]`)
	reUpdateShard  = regexp.MustCompile(`Update Shard Id> New Shard Id: ([^.]+)\.`)
	reDisconnect   = regexp.MustCompile(`<Channel Disconnected> cause=(\d+) reason="([^"]*)".*isRemote=(\d).*gamerules="([^"]*)".*hostType="([^"]*)"`)
	reBuy          = regexp.MustCompile(`SendCommodityBuyRequest>.*shopName\[([^\]]+)\].*price\[([0-9.]+)\].*resourceGUID\[([^\]]+)\].*quantity\[([0-9.]+)\s*cSCU\]`)
	reSell         = regexp.MustCompile(`SendCommoditySellRequest>.*shopName\[([^\]]+)\].*amount\[([0-9.]+)\].*resourceGUID\[([^\]]+)\].*quantity\[([0-9.]+)\]`)
	reNotify       = regexp.MustCompile(`Added notification "(.+)" \[\d+\] to queue.*MissionId: \[([^\]]+)\]`)
	reEndMission   = regexp.MustCompile(`EndMission> Ending mission for player\. MissionId\[([^\]]+)\].*CompletionType\[([^\]]+)\]`)
	reMissionEnded = regexp.MustCompile(`MissionEnded> Received MissionEnded push message for: mission_id ([0-9a-fA-F-]+) - mission_state (\S+)`)
	reAward        = regexp.MustCompile(`Awarded (\d+) aUEC`)
	reQuit         = regexp.MustCompile(`SystemQuit>.*cause=(\d+), reason=([^,]+), exitCode=(\d+)`)
	reCrash        = regexp.MustCompile(`(?i)(Fatal Error|EXCEPTION_|GPU crash|device lost|Assertion failed|crash dump)`)
	reMarkup       = regexp.MustCompile(`</?EM\d+>`)
	reXP           = regexp.MustCompile(`\(XP \+(\d+)\)`)
	reFileBuildA   = regexp.MustCompile(`(?i)Game Build\((\d+)\)`)
	reFileBuildB   = regexp.MustCompile(`(?i)backup_build(\d+)_`)
	reChannelPath  = regexp.MustCompile(`(?i)[\\/]StarCitizen[\\/](LIVE|PTU|EPTU|HOTFIX|TECH-PREVIEW)[\\/]`)
)

func ParseFile(path string) (*Session, error) {
	sess, _, err := ParseFileFrom(path, 0)
	return sess, err
}

// ParseFileFrom parses path starting at byte offset. offset 0 parses the whole file.
// The returned offset is the file size after a successful read.
func ParseFileFrom(path string, offset int64) (*Session, int64, error) {
	f, err := OpenReadOnly(path)
	if err != nil {
		return nil, offset, err
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return nil, offset, err
		}
	}
	sess, err := ParseReader(path, f)
	if err != nil {
		return nil, offset, err
	}
	end, _ := f.Seek(0, io.SeekEnd)
	return sess, end, nil
}

func ParseReader(path string, r io.Reader) (*Session, error) {
	b := NewBuilder(path)
	br := bufio.NewReaderSize(r, 256*1024)
	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			b.Feed(strings.TrimRight(line, "\r\n"))
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return b.Finish(), nil
}

type Builder struct {
	path         string
	sess         Session
	missions     map[string]*Mission
	order        []string
	lastTS       time.Time
	lastLoad     time.Time
	fpsSum       float64
	sawQuit      bool
	sawCrash     bool
	pendingGPU   bool
	seenDisc     map[string]bool
	lastLocation string
	srvSum       float64
	srvMin       float64
	srvMax       float64
	srvN         int
	srvTarget    float64
	pendingFPS   []fpsSample
}

type fpsSample struct {
	fps, target float64
}

func NewBuilder(path string) *Builder {
	name := filepath.Base(path)
	b := &Builder{
		path:     path,
		missions: map[string]*Mission{},
		seenDisc: map[string]bool{},
	}
	b.sess.SourcePath = path
	b.sess.SourceName = name
	b.sess.Ended = "unknown"
	b.sess.Channel = channelFromPath(path)
	if m := reFileBuildA.FindStringSubmatch(name); m != nil {
		b.sess.Build = m[1]
	} else if m := reFileBuildB.FindStringSubmatch(name); m != nil {
		b.sess.Build = m[1]
	}
	return b
}

func (b *Builder) Feed(raw string) {
	ts, msg, ok := splitLine(raw)
	if !ok {
		return
	}
	if !ts.IsZero() {
		b.lastTS = ts
		if b.sess.StartedAt.IsZero() {
			b.sess.StartedAt = ts
		}
		b.sess.EndedAt = ts
	} else {
		ts = b.lastTS
	}
	if !interesting(msg) {
		return
	}
	b.parseMsg(ts, msg)
}

func interesting(msg string) bool {
	switch {
	case strings.Contains(msg, "Join PU"),
		strings.Contains(msg, "Update Shard Id"),
		strings.Contains(msg, "Channel Disconnected"),
		strings.Contains(msg, "SendCommodityBuyRequest"),
		strings.Contains(msg, "SendCommoditySellRequest"),
		strings.Contains(msg, "CommodityTransactionResponse"),
		strings.Contains(msg, "ShopBuyRequest"),
		strings.Contains(msg, "ClConfirmTransactionModal"),
		strings.Contains(msg, "Insurance"),
		strings.Contains(msg, "insurance claim"),
		strings.Contains(msg, "Contract Complete"),
		strings.Contains(msg, "RequestLocationInventory"),
		strings.Contains(msg, "Added notification"),
		strings.Contains(msg, "EndMission"),
		strings.Contains(msg, "MissionEnded"),
		strings.Contains(msg, "Awarded "),
		strings.Contains(msg, "SystemQuit"),
		strings.Contains(msg, "System Fast Shutdown"),
		strings.Contains(msg, "Population Manager Stats"),
		strings.Contains(msg, "Local time is"),
		strings.Contains(msg, "FileVersion:"),
		strings.Contains(msg, "ProductVersion:"),
		strings.Contains(msg, "Executable:"),
		strings.Contains(msg, "Host CPU:"),
		strings.Contains(msg, "Logical CPU Count:"),
		strings.Contains(msg, "@session:"),
		strings.Contains(msg, "Branch:"),
		strings.Contains(msg, "Changelist:"),
		strings.Contains(msg, "build_version["),
		strings.Contains(msg, "BackupNameAttachment"),
		strings.Contains(msg, "physical memory installed"),
		strings.Contains(msg, "working set"),
		strings.Contains(msg, "Current display mode"),
		strings.Contains(msg, "vendor = 0x"),
		strings.Contains(msg, "Dedicated video memory"),
		strings.Contains(msg, "DedicatedVidMemMB"),
		strings.Contains(msg, "Performance Index:"),
		strings.Contains(msg, "Loaded PSOCache"),
		strings.Contains(msg, "Loaded cache ("),
		strings.Contains(msg, "Triggering level load"),
		strings.Contains(msg, "Level load completed"),
		strings.Contains(msg, "nickname=\""),
		strings.Contains(msg, "Fatal Error"),
		strings.Contains(msg, "EXCEPTION_"),
		strings.Contains(msg, "GPU crash"),
		strings.Contains(msg, "device lost"),
		strings.Contains(msg, "Assertion failed"),
		strings.Contains(msg, "crash dump"),
		strings.HasPrefix(msg, "Windows "),
		strings.HasPrefix(msg, "Linux "):
		return true
	}
	return false
}

func (b *Builder) Finish() *Session {
	s := b.sess
	if s.EndedAt.IsZero() {
		s.EndedAt = b.lastTS
	}
	if !s.StartedAt.IsZero() && !s.EndedAt.IsZero() {
		s.DurationSec = int64(s.EndedAt.Sub(s.StartedAt).Seconds())
		if s.DurationSec < 0 {
			s.DurationSec = 0
		}
	}
	if b.sawQuit {
		s.Ended = "normal"
	} else if b.sawCrash {
		s.Ended = "crash"
	} else if s.Ended == "unknown" {
		s.Ended = "unknown"
	}
	// Close open shard at session end.
	if n := len(s.Shards); n > 0 && s.Shards[n-1].LeftAt.IsZero() && !s.EndedAt.IsZero() {
		s.Shards[n-1].LeftAt = s.EndedAt
		s.Shards[n-1].DurationSec = int64(s.EndedAt.Sub(s.Shards[n-1].JoinedAt).Seconds())
	}
	s.Missions = make([]Mission, 0, len(b.order))
	for _, id := range b.order {
		if m, ok := b.missions[id]; ok {
			if m.CostSource == "" {
				m.CostSource = "no api"
			}
			if m.RewardAUEC > 0 {
				n := m.RewardAUEC
				m.PayoutAUEC = &n
				m.PayoutSource = "log"
			} else if m.PayoutSource == "" {
				m.PayoutSource = "no api"
			}
			s.Missions = append(s.Missions, *m)
		}
	}
	s.Perf = b.sess.Perf
	s.System = b.sess.System
	if b.srvN > 0 {
		s.PopMgrFPS = FPSStats{
			Avg:     b.srvSum / float64(b.srvN),
			Min:     b.srvMin,
			Max:     b.srvMax,
			Samples: b.srvN,
			Target:  b.srvTarget,
			Source:  "log",
		}
	}
	s.ServerFPS = FPSStats{Source: "no api"}
	b.flushPendingFPS()
	for i := range s.Shards {
		finalizeShardFPS(&s.Shards[i])
		if s.Shards[i].ServerFPS.Samples == 0 {
			s.Shards[i].ServerFPS = FPSStats{Source: "no api"}
		}
	}
	// Single-shard sessions: pre-join Population Manager samples belong on that visit.
	if len(s.Shards) == 1 && s.Shards[0].PopMgrFPS.Samples == 0 && s.PopMgrFPS.Samples > 0 {
		s.Shards[0].PopMgrFPS = s.PopMgrFPS
	}
	ApplyShardLabels(&s)
	if s.SessionUUID != "" {
		s.ID = s.SessionUUID
	} else {
		sum := sha1.Sum([]byte(s.SourceName + "|" + s.StartedAt.UTC().Format(time.RFC3339Nano) + "|" + s.Build))
		s.ID = hex.EncodeToString(sum[:8])
	}
	return &s
}

func (b *Builder) parseMsg(ts time.Time, msg string) {
	s := &b.sess

	if m := reBackupAttach.FindStringSubmatch(msg); m != nil && s.Build == "" {
		s.Build = m[1]
	}
	if m := reSessionUUID.FindStringSubmatch(msg); m != nil && s.SessionUUID == "" {
		s.SessionUUID = m[1]
	}
	if m := reFileVersion.FindStringSubmatch(msg); m != nil {
		s.Version = m[1]
	}
	if s.Version == "" {
		if m := reProductVer.FindStringSubmatch(msg); m != nil {
			s.Version = m[1]
		}
	}
	if m := reExecutable.FindStringSubmatch(msg); m != nil {
		s.System.Executable = strings.TrimSpace(m[1])
		if ch := channelFromPath(s.System.Executable); ch != "" {
			s.Channel = ch
		}
	}
	if m := reHostCPU.FindStringSubmatch(msg); m != nil {
		s.System.CPU = strings.TrimSpace(m[1])
	}
	if m := reCPUCount.FindStringSubmatch(msg); m != nil {
		s.System.CPULogical, _ = strconv.Atoi(m[1])
	}
	if m := reBranch.FindStringSubmatch(msg); m != nil {
		s.Branch = m[1]
		if s.Version == "" {
			s.Version = branchVersion(m[1])
		}
	}
	if m := reChangelist.FindStringSubmatch(msg); m != nil && s.Build == "" {
		s.Build = m[1]
	}
	if m := reBuildVer.FindStringSubmatch(msg); m != nil && s.Build == "" {
		s.Build = m[1]
	}
	if m := reLocalTime.FindStringSubmatch(msg); m != nil && !ts.IsZero() {
		if off, ok := localOffset(ts, m[1], m[2]); ok {
			s.LocalOffset = off
		}
	}
	if m := reMemory.FindStringSubmatch(msg); m != nil {
		s.System.RAMMB, _ = strconv.Atoi(m[1])
	}
	if m := reWorkingSet.FindStringSubmatch(msg); m != nil {
		s.Perf.WorkingSetMB, _ = strconv.Atoi(m[1])
		s.Perf.PeakCommitMB, _ = strconv.Atoi(m[2])
	}
	if m := reResolution.FindStringSubmatch(msg); m != nil {
		s.System.Resolution = m[1]
	}
	if s.System.OS == "" && reOS.MatchString(msg) && (strings.HasPrefix(msg, "Windows ") || strings.HasPrefix(msg, "Linux ")) {
		s.System.OS = msg
	}
	if m := reGPUAdapter.FindStringSubmatch(msg); m != nil {
		name := strings.TrimSpace(m[1])
		if !strings.Contains(strings.ToLower(name), "basic render") && s.System.GPU == "" {
			s.System.GPU = name
			b.pendingGPU = true
		} else {
			b.pendingGPU = false
		}
	}
	if b.pendingGPU {
		if m := reDedicatedMem.FindStringSubmatch(msg); m != nil {
			s.System.VRAMMB, _ = strconv.Atoi(m[1])
			b.pendingGPU = false
		}
	}
	if m := reGPUVidMem.FindStringSubmatch(msg); m != nil && s.System.VRAMMB == 0 {
		s.System.VRAMMB, _ = strconv.Atoi(m[1])
	}
	if m := rePerfIndex.FindStringSubmatch(msg); m != nil {
		s.System.CPUPoints, _ = strconv.ParseFloat(m[1], 64)
		s.System.GPUPoints, _ = strconv.ParseFloat(m[2], 64)
	}
	if m := rePSOCache.FindStringSubmatch(msg); m != nil {
		s.Perf.PSOCacheSec, _ = strconv.ParseFloat(m[1], 64)
	}
	if m := reVKCache.FindStringSubmatch(msg); m != nil {
		s.Perf.VKCacheMB, _ = strconv.ParseFloat(m[1], 64)
		s.Perf.VKCacheSec, _ = strconv.ParseFloat(m[2], 64)
	}
	if strings.Contains(msg, "Triggering level load") {
		b.lastLoad = ts
	}
	if reLevelLoad.MatchString(msg) && !b.lastLoad.IsZero() && !ts.IsZero() {
		s.Perf.LevelLoadSec = ts.Sub(b.lastLoad).Seconds()
	}
	if m := reFPS.FindStringSubmatch(msg); m != nil && strings.Contains(msg, "Population Manager Stats") {
		// Population Manager fps=A/B is not server FPS. Server FPS comes only from telemetry.
		fps, _ := strconv.ParseFloat(m[1], 64)
		target, _ := strconv.ParseFloat(m[2], 64)
		if fps > 0 {
			b.addPopMgrFPS(fps, target)
		}
	}
	if m := reLocationInv.FindStringSubmatch(msg); m != nil {
		b.lastLocation = m[1]
	}

	if m := reJoinPU.FindStringSubmatch(msg); m != nil {
		b.addShard(ts, m[3], m[1], atoi(m[2]))
	} else if m := reUpdateShard.FindStringSubmatch(msg); m != nil {
		shard := strings.TrimSpace(m[1])
		if shard != "" && shard != "local_shard" {
			if n := len(s.Shards); n == 0 || s.Shards[n-1].Shard != shard {
				b.addShard(ts, shard, "", 0)
			}
		}
	}

	if m := reDisconnect.FindStringSubmatch(msg); m != nil {
		host := m[5]
		if host == "Replicant" {
			code := atoi(m[1])
			key := ts.UTC().Format(time.RFC3339Nano) + "|" + m[1] + "|" + m[2]
			if !b.seenDisc[key] {
				b.seenDisc[key] = true
				s.Disconnects = append(s.Disconnects, Disconnect{
					At:        ts,
					Code:      code,
					Reason:    m[2],
					GameRules: m[4],
					Remote:    m[3] == "1",
					Message:   fmt.Sprintf("Disconnected from server, code %d", code),
				})
				// Frontend DisconnectLight (30076) happens while joining; only a PU disconnect ends the visit.
				if m[4] != "SC_Frontend" {
					b.closeOpenShard(ts)
				}
			}
		}
	}

	if m := reBuy.FindStringSubmatch(msg); m != nil {
		cscu, _ := strconv.ParseFloat(m[4], 64)
		price, _ := strconv.ParseFloat(m[2], 64)
		guid := m[3]
		auec := int64(price + 0.5)
		s.Trades = append(s.Trades, Trade{
			At:        ts,
			Side:      "buy",
			Commodity: CommodityName(guid),
			GUID:      guid,
			SCU:       cscu / 100.0,
			AUEC:      auec,
			Shop:      m[1],
			Location:  PrettyShop(m[1], b.lastLocation),
		})
		s.WalletMoves = append(s.WalletMoves, WalletMove{At: ts, Kind: "trade", Delta: -auec, Known: true})
	}
	if m := reSell.FindStringSubmatch(msg); m != nil {
		qty, _ := strconv.ParseFloat(m[4], 64)
		amount, _ := strconv.ParseFloat(m[2], 64)
		guid := m[3]
		auec := int64(amount + 0.5)
		s.Trades = append(s.Trades, Trade{
			At:        ts,
			Side:      "sell",
			Commodity: CommodityName(guid),
			GUID:      guid,
			SCU:       qty,
			AUEC:      auec,
			Shop:      m[1],
			Location:  PrettyShop(m[1], b.lastLocation),
		})
		s.WalletMoves = append(s.WalletMoves, WalletMove{At: ts, Kind: "trade", Delta: auec, Known: true})
	}
	b.noteShopOrInsurance(ts, msg)

	if m := reNotify.FindStringSubmatch(msg); m != nil {
		text := strings.TrimSpace(m[1])
		missionID := m[2]
		if strings.HasPrefix(text, "Contract Accepted:") {
			titleRaw := strings.TrimSpace(strings.TrimPrefix(text, "Contract Accepted:"))
			titleRaw = strings.TrimSuffix(titleRaw, ":")
			titleRaw = strings.TrimSpace(titleRaw)
			b.acceptMission(ts, missionID, titleRaw)
		} else if strings.HasPrefix(text, "Contract Complete") {
			if missionID != "" && missionID != "00000000-0000-0000-0000-000000000000" {
				b.endMission(ts, missionID, "completed")
			}
		} else if am := reAward.FindStringSubmatch(text); am != nil {
			auec := int64(atoi(am[1]))
			aw := Award{At: ts, AUEC: auec}
			s.WalletMoves = append(s.WalletMoves, WalletMove{At: ts, Kind: "award", Award: auec, Known: true, Delta: auec})
			// Attach to the most recently completed mission without a reward.
			for i := len(b.order) - 1; i >= 0; i-- {
				ms := b.missions[b.order[i]]
				if ms != nil && ms.Status == "completed" && ms.RewardAUEC == 0 {
					ms.RewardAUEC = auec
					aw.MissionID = ms.ID
					break
				}
			}
			if n := len(s.WalletMoves); n > 0 && s.WalletMoves[n-1].Kind == "award" {
				s.WalletMoves[n-1].MissionID = aw.MissionID
			}
			s.Awards = append(s.Awards, aw)
		} else if missionID != "" && missionID != "00000000-0000-0000-0000-000000000000" {
			// Completion notifications often repeat the title without the Contract prefix.
			if _, ok := b.missions[missionID]; !ok && looksLikeMissionTitle(text) {
				titleRaw := strings.TrimSuffix(strings.TrimSpace(text), ":")
				b.acceptMission(ts, missionID, titleRaw)
			}
		}
	}

	if m := reEndMission.FindStringSubmatch(msg); m != nil {
		b.endMission(ts, m[1], mapCompletion(m[2]))
	}
	if m := reMissionEnded.FindStringSubmatch(msg); m != nil {
		st := "completed"
		switch m[2] {
		case "MISSION_STATE_COMPLETED":
			st = "completed"
		case "MISSION_STATE_FAILED":
			st = "failed"
		case "MISSION_STATE_WITHDRAWN", "MISSION_STATE_ABANDONED":
			st = "abandoned"
		case "MISSION_STATE_DEACTIVATED":
			st = "deactivated"
		}
		b.endMission(ts, m[1], st)
	}

	if m := reQuit.FindStringSubmatch(msg); m != nil {
		b.sawQuit = true
		s.QuitReason = strings.TrimSpace(m[2])
		if m[3] != "0" {
			b.sawCrash = true
		}
	}
	if strings.Contains(msg, "System Fast Shutdown") {
		b.sawQuit = true
	}
	if reCrash.MatchString(msg) {
		b.sawCrash = true
	}
	if strings.Contains(msg, `nickname="`) && s.Player == "" {
		if i := strings.Index(msg, `nickname="`); i >= 0 {
			rest := msg[i+10:]
			if j := strings.Index(rest, `"`); j > 0 {
				s.Player = rest[:j]
			}
		}
	}
}

func (b *Builder) closeOpenShard(ts time.Time) {
	s := &b.sess
	if n := len(s.Shards); n > 0 && s.Shards[n-1].LeftAt.IsZero() && !ts.IsZero() {
		s.Shards[n-1].LeftAt = ts
		s.Shards[n-1].DurationSec = int64(ts.Sub(s.Shards[n-1].JoinedAt).Seconds())
		finalizeShardFPS(&s.Shards[n-1])
	}
}

func (b *Builder) addShard(ts time.Time, shard, addr string, port int) {
	if shard == "" || shard == "local_shard" {
		return
	}
	s := &b.sess
	if n := len(s.Shards); n > 0 {
		prev := &s.Shards[n-1]
		if prev.Shard == shard && prev.LeftAt.IsZero() {
			return
		}
		if prev.LeftAt.IsZero() && !ts.IsZero() {
			prev.LeftAt = ts
			prev.DurationSec = int64(ts.Sub(prev.JoinedAt).Seconds())
		}
	}
	region, regionName := RegionFromShard(shard)
	s.Shards = append(s.Shards, ShardJoin{
		Shard:           shard,
		Region:          region,
		RegionShort:     RegionShort(region),
		RegionName:      regionName,
		JoinedAt:        ts,
		Address:         addr,
		Port:            port,
		ShardNameSource: "no api",
		ServerFPS:       FPSStats{Source: "no api"},
	})
	// Population Manager Stats often appear while the client is still loading,
	// before <Join PU>. Attach those samples to the visit that just started.
	b.flushPendingFPS()
}

func (b *Builder) addPopMgrFPS(fps, target float64) {
	if b.srvN == 0 || fps < b.srvMin {
		b.srvMin = fps
	}
	if fps > b.srvMax {
		b.srvMax = fps
	}
	b.srvSum += fps
	b.srvN++
	if target > 0 {
		b.srvTarget = target
	}

	s := &b.sess
	if n := len(s.Shards); n > 0 && s.Shards[n-1].LeftAt.IsZero() {
		b.attachPopMgrFPS(&s.Shards[n-1], fps, target)
		return
	}
	b.pendingFPS = append(b.pendingFPS, fpsSample{fps: fps, target: target})
}

func (b *Builder) attachPopMgrFPS(sh *ShardJoin, fps, target float64) {
	if sh.fpsN == 0 || fps < sh.PopMgrFPS.Min {
		sh.PopMgrFPS.Min = fps
	}
	if fps > sh.PopMgrFPS.Max {
		sh.PopMgrFPS.Max = fps
	}
	sh.fpsSum += fps
	sh.fpsN++
	sh.PopMgrFPS.Samples = sh.fpsN
	sh.PopMgrFPS.Source = "log"
	if target > 0 {
		sh.PopMgrFPS.Target = target
	}
}

func (b *Builder) flushPendingFPS() {
	if len(b.pendingFPS) == 0 {
		return
	}
	n := len(b.sess.Shards)
	if n == 0 {
		return
	}
	sh := &b.sess.Shards[n-1]
	for _, sample := range b.pendingFPS {
		b.attachPopMgrFPS(sh, sample.fps, sample.target)
	}
	b.pendingFPS = nil
}

func finalizeShardFPS(sh *ShardJoin) {
	if sh.fpsN > 0 {
		sh.PopMgrFPS.Avg = sh.fpsSum / float64(sh.fpsN)
		sh.PopMgrFPS.Samples = sh.fpsN
		if sh.PopMgrFPS.Source == "" {
			sh.PopMgrFPS.Source = "log"
		}
	}
}

func (b *Builder) acceptMission(ts time.Time, id, titleRaw string) {
	if id == "" || id == "00000000-0000-0000-0000-000000000000" {
		return
	}
	if existing, ok := b.missions[id]; ok {
		if existing.TitleRaw == "" {
			existing.TitleRaw = titleRaw
			existing.Title = StripMarkup(titleRaw)
		}
		return
	}
	xp := 0
	if m := reXP.FindStringSubmatch(titleRaw); m != nil {
		xp = atoi(m[1])
	}
	b.missions[id] = &Mission{
		ID:           id,
		TitleRaw:     titleRaw,
		Title:        StripMarkup(titleRaw),
		Status:       "accepted",
		AcceptedAt:   ts,
		XP:           xp,
		CostSource:   "no api",
		PayoutSource: "no api",
	}
	b.order = append(b.order, id)
	b.sess.WalletMoves = append(b.sess.WalletMoves, WalletMove{At: ts, Kind: "accept", MissionID: id})
}

func (b *Builder) endMission(ts time.Time, id, status string) {
	m, ok := b.missions[id]
	if !ok {
		m = &Mission{ID: id, Title: id, TitleRaw: id, Status: "accepted"}
		b.missions[id] = m
		b.order = append(b.order, id)
	}
	// Do not downgrade a completed mission.
	if m.Status == "completed" && status != "completed" {
		return
	}
	m.Status = status
	m.EndedAt = ts
	if status == "completed" {
		b.sess.WalletMoves = append(b.sess.WalletMoves, WalletMove{At: ts, Kind: "complete", MissionID: id})
	}
}

func (b *Builder) noteShopOrInsurance(ts time.Time, msg string) {
	kind := ""
	switch {
	case strings.Contains(msg, "SendCommodityBuyRequest") || strings.Contains(msg, "SendCommoditySellRequest"):
		return
	case strings.Contains(msg, "Insurance") || strings.Contains(strings.ToLower(msg), "insurance claim"):
		kind = "insurance"
	case strings.Contains(msg, "CommodityTransactionResponse"),
		strings.Contains(msg, "ShopBuyRequest"),
		strings.Contains(msg, "ClConfirmTransactionModal"):
		kind = "shop"
	default:
		return
	}
	move := WalletMove{At: ts, Kind: kind}
	if amt, ok := shopAmount(msg); ok {
		move.Known = true
		move.Delta = -amt
		if strings.Contains(strings.ToLower(msg), "sell") {
			move.Delta = amt
		}
	}
	b.sess.WalletMoves = append(b.sess.WalletMoves, move)
}

var reShopAmount = regexp.MustCompile(`(?:price|amount|aUEC)\[([0-9.]+)\]`)

func shopAmount(msg string) (int64, bool) {
	m := reShopAmount.FindStringSubmatch(msg)
	if m == nil {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	return int64(v + 0.5), true
}

func splitLine(raw string) (time.Time, string, bool) {
	raw = strings.TrimRight(raw, "\r")
	if raw == "" {
		return time.Time{}, "", false
	}
	m := lineTS.FindStringSubmatch(raw)
	if m == nil {
		return time.Time{}, raw, true
	}
	ts, err := time.Parse(time.RFC3339Nano, m[1])
	if err != nil {
		ts, err = time.Parse("2006-01-02T15:04:05.000Z", m[1])
		if err != nil {
			return time.Time{}, m[2], true
		}
	}
	return ts.UTC(), m[2], true
}

func localOffset(utc time.Time, localHMS, localMDY string) (int, bool) {
	lt, err := time.Parse("15:04:05 01/02/06", localHMS+" "+localMDY)
	if err != nil {
		return 0, false
	}
	// Compare clock faces; local parse is naive.
	utcClock := time.Date(utc.Year(), utc.Month(), utc.Day(), utc.Hour(), utc.Minute(), utc.Second(), 0, time.UTC)
	localClock := time.Date(lt.Year(), lt.Month(), lt.Day(), lt.Hour(), lt.Minute(), lt.Second(), 0, time.UTC)
	off := int(localClock.Sub(utcClock).Seconds())
	// Normalize to +/- 14h.
	for off > 14*3600 {
		off -= 24 * 3600
	}
	for off < -14*3600 {
		off += 24 * 3600
	}
	return off, true
}

func StripMarkup(s string) string {
	s = reMarkup.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "  ", " ")
	return strings.TrimSpace(s)
}

func RegionFromShard(shard string) (string, string) {
	parts := strings.Split(shard, "_")
	if len(parts) < 2 {
		return "", shard
	}
	code := parts[1]
	if n, ok := regionNameFor(code); ok {
		return code, n
	}
	prefix := strings.TrimRightFunc(code, func(r rune) bool { return unicode.IsDigit(r) || r == 'a' || r == 'b' || r == 'c' })
	if n, ok := regionNameFor(prefix); ok {
		return code, n
	}
	if prefix != "" {
		return code, prefix
	}
	return code, code
}

func regionNameFor(code string) (string, bool) {
	names := map[string]string{
		"use1b": "US East", "use1": "US East", "use": "US East",
		"usw2": "US West", "usw1": "US West", "usw": "US West",
		"euw1b": "EU West", "euw1": "EU West", "euw2": "EU West", "euw": "EU West",
		"euc1": "EU Central", "euc": "EU Central",
		"ape1a": "Asia Pacific East", "ape1": "Asia Pacific East", "ape": "Asia Pacific East",
		"apse2a": "Australia", "apse2": "Australia", "apse1": "Australia", "apse": "Australia",
		"aus1": "Australia", "aus": "Australia",
		"sae1": "South America", "sae": "South America",
		"apse1a": "Asia Southeast",
	}
	n, ok := names[code]
	return n, ok
}

// RegionShort is the compact label used in tables (AP East, AU, …).
func RegionShort(code string) string {
	switch {
	case strings.HasPrefix(code, "ape"):
		return "AP East"
	case strings.HasPrefix(code, "apse"):
		return "AU"
	case strings.HasPrefix(code, "use"):
		return "US East"
	case strings.HasPrefix(code, "usw"):
		return "US West"
	case strings.HasPrefix(code, "euw"):
		return "EU West"
	case strings.HasPrefix(code, "euc"):
		return "EU Central"
	default:
		if n, ok := regionNameFor(code); ok {
			return n
		}
		return code
	}
}

func channelFromPath(p string) string {
	if m := reChannelPath.FindStringSubmatch(p); m != nil {
		return strings.ToUpper(m[1])
	}
	return ""
}

func branchVersion(branch string) string {
	// sc-alpha-5.0.0 -> 5.0.0
	if i := strings.LastIndex(branch, "-"); i >= 0 && i+1 < len(branch) {
		v := branch[i+1:]
		if strings.Count(v, ".") >= 1 {
			return v
		}
	}
	return branch
}

func mapCompletion(c string) string {
	switch strings.ToLower(c) {
	case "complete", "completed":
		return "completed"
	case "abandon", "abandoned":
		return "abandoned"
	case "fail", "failed":
		return "failed"
	case "deactivate", "deactivated":
		return "deactivated"
	case "withdraw", "withdrawn":
		return "withdrawn"
	default:
		return strings.ToLower(c)
	}
}

func looksLikeMissionTitle(text string) bool {
	t := strings.ToLower(text)
	if strings.HasPrefix(t, "new objective") || strings.HasPrefix(t, "objective ") {
		return false
	}
	if strings.Contains(t, "hangar request") || strings.Contains(t, "armistice") {
		return false
	}
	return strings.Contains(text, "|") || strings.Contains(text, "Contract")
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// DisplayVersion prefers the short branch version used by the reference viewer.
func DisplayVersion(s *Session) string {
	if s.Branch != "" {
		if v := branchVersion(s.Branch); v != "" {
			return v
		}
	}
	if s.Version != "" {
		parts := strings.Split(s.Version, ".")
		if len(parts) >= 2 {
			return parts[0] + "." + parts[1] + ".0"
		}
		return s.Version
	}
	return ""
}

func LocalTime(t time.Time, offsetSec int) time.Time {
	if t.IsZero() {
		return t
	}
	return t.UTC().Add(time.Duration(offsetSec) * time.Second)
}

func FormatDuration(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%d h %02d min", h, m)
	}
	return fmt.Sprintf("%d min", m)
}
