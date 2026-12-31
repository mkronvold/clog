package telemetry

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/mkronvold/clog/internal/telemetry/pb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Snapshot is a downsampled view of the latest telemetry frame.
// TriggerGameAction is never called.
type Snapshot struct {
	Connected     bool    `json:"connected"`
	Status        string  `json:"status"`
	Error         string  `json:"error,omitempty"`
	GameState     string  `json:"game_state,omitempty"`
	GameMode      string  `json:"game_mode,omitempty"`
	Player        string  `json:"player,omitempty"`
	UEC           int64   `json:"uec,omitempty"`
	HasUEC        bool    `json:"has_uec,omitempty"`
	Location      string  `json:"location,omitempty"`
	FPS           float64 `json:"fps,omitempty"` // client FPS from game.debug.fps
	ServerFPS     float64 `json:"server_fps,omitempty"`
	ServerFrameMS float64 `json:"server_frame_ms,omitempty"` // longest server frame, ms
	ServerHitch   uint32  `json:"server_hitch,omitempty"`
	HasServer     bool    `json:"has_server,omitempty"`
	FrameTimeMS   float64 `json:"frame_time_ms,omitempty"`
	Shard         string  `json:"shard,omitempty"`
	ShardName     string  `json:"shard_name,omitempty"`
	Speed         float64 `json:"speed,omitempty"`
	Altitude      float64 `json:"altitude,omitempty"`
	UpdatedAt     string  `json:"updated_at,omitempty"`
	ActionsListed int     `json:"actions_listed,omitempty"`
}

type Client struct {
	addr       string
	passphrase string
	mu         sync.RWMutex
	snap       Snapshot
	cancel     context.CancelFunc
}

func New(addr, passphrase string) *Client {
	if addr == "" {
		addr = "127.0.0.1:2942"
	}
	return &Client{
		addr:       addr,
		passphrase: passphrase,
		snap:       Snapshot{Status: "idle"},
	}
}

func (c *Client) Snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

// ReplaceSnapshot stores a frame without contacting the game. Tests use this
// to simulate a live server-FPS reading.
func (c *Client) ReplaceSnapshot(s Snapshot) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.snap = s
	c.mu.Unlock()
}

// WaitFirst waits up to timeout for the first telemetry result: connected,
// a terminal status, or an error. "idle" and "connecting" are not results.
func (c *Client) WaitFirst(timeout time.Duration) Snapshot {
	deadline := time.Now().Add(timeout)
	for {
		s := c.Snapshot()
		if telemetrySettled(s) {
			return s
		}
		if time.Now().After(deadline) {
			return s
		}
		time.Sleep(40 * time.Millisecond)
	}
}

func telemetrySettled(s Snapshot) bool {
	switch s.Status {
	case "", "idle", "connecting":
		return false
	default:
		return true
	}
}

func (c *Client) Start() {
	c.Stop()
	if c.passphrase == "" {
		c.set(Snapshot{Status: "no passphrase"})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	go c.loop(ctx)
}

func (c *Client) Stop() {
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
}

func (c *Client) loop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		c.runStream(ctx)
		if ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (c *Client) runStream(ctx context.Context) {
	c.set(Snapshot{Status: "connecting"})
	conn, err := grpc.NewClient(c.addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		c.fail(err)
		return
	}
	defer conn.Close()
	cli := pb.NewGameTelemetryServiceClient(conn)
	md := metadata.Pairs("authorization", "Bearer "+c.passphrase)
	streamCtx := metadata.NewOutgoingContext(ctx, md)

	// ListTriggerableActions is display-only. TriggerGameAction is never invoked.
	if resp, err := cli.ListTriggerableActions(streamCtx, &pb.ListTriggerableActionsRequest{}); err == nil {
		c.mu.Lock()
		c.snap.ActionsListed = len(resp.Actions)
		c.mu.Unlock()
	}

	stream, err := cli.TelemetryStream(streamCtx, &pb.TelemetryStreamRequest{})
	if err != nil {
		c.fail(err)
		return
	}
	var last time.Time
	for {
		frame, err := stream.Recv()
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			c.fail(err)
			return
		}
		now := time.Now()
		if now.Sub(last) < time.Second {
			continue // downsample 20 Hz -> 1 Hz
		}
		last = now
		c.set(fromFrame(frame))
	}
}

func (c *Client) fail(err error) {
	log.Printf("telemetry: %v", err)
	c.set(Snapshot{Status: DisplayStatus(err), Error: err.Error()})
}

// DisplayStatus is the short label shown in the GUI. Connection refused and
// gRPC Unavailable mean the game is not running or telemetry is off.
func DisplayStatus(err error) string {
	if err == nil {
		return "Offline"
	}
	msg := err.Error()
	if st, ok := status.FromError(err); ok && st.Code() == codes.Unavailable {
		return "Offline"
	}
	low := strings.ToLower(msg)
	if strings.Contains(low, "connection refused") || strings.Contains(low, "actively refused") {
		return "Offline"
	}
	if len(msg) > 80 {
		msg = msg[:77] + "..."
	}
	return msg
}

func fromFrame(frame *pb.TelemetryStreamResponse) Snapshot {
	s := Snapshot{Connected: true, Status: "connected", UpdatedAt: time.Now().UTC().Format(time.RFC3339)}
	if g := frame.GetGame(); g != nil {
		s.GameState = g.GetState().String()
		s.GameMode = g.GetGameMode()
		if d := g.GetDebug(); d != nil {
			s.FPS = float64(d.GetFps()) // client FPS
			s.FrameTimeMS = float64(d.GetFrameTimeMs())
			s.Shard = d.GetShardId()
			s.ShardName = d.GetShardName()
			if srv := d.GetServer(); srv != nil {
				s.ServerFPS = float64(srv.GetFps())
				s.ServerFrameMS = float64(srv.GetMaxFrameTimeMs())
				s.ServerHitch = srv.GetHitchCount()
				s.HasServer = true
			}
		}
	}
	if a := frame.GetActor(); a != nil {
		if st := a.GetState(); st != nil {
			s.Player = st.GetPlayerName()
			s.UEC = st.GetUecBalance()
			s.HasUEC = true
			if loc := st.GetLocation(); loc != nil && len(loc.Hierarchy) > 0 {
				s.Location = loc.Hierarchy[len(loc.Hierarchy)-1].GetDisplayName()
			}
		}
	}
	if v := frame.GetVehicle(); v != nil {
		if st := v.GetState(); st != nil {
			if fl := st.GetFlight(); fl != nil {
				if inst := fl.GetInstruments(); inst != nil {
					s.Speed = float64(inst.GetSpeed())
					s.Altitude = float64(inst.GetAltitude())
				}
			}
		}
	}
	return s
}

func (c *Client) set(s Snapshot) {
	c.mu.Lock()
	c.snap = s
	c.mu.Unlock()
}
