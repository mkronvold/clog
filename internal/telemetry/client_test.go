package telemetry

import (
	"errors"
	"testing"
	"time"

	"github.com/mkronvold/clog/internal/telemetry/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestFromFrameShardNameAndServerStats(t *testing.T) {
	id := "pub_use1b_13459838_160"
	name := "majestic_galaxy"
	fps := float32(54)
	maxMS := float32(120)
	hitch := uint32(3)
	frame := &pb.TelemetryStreamResponse{
		Game: &pb.GameFrame{
			Debug: &pb.GameDebugInfo{
				ShardId:   &id,
				ShardName: &name,
				Server: &pb.ServerPerformance{
					Fps:            fps,
					MinFrameTimeMs: 16,
					MaxFrameTimeMs: maxMS,
					HitchCount:     hitch,
				},
			},
		},
	}
	snap := fromFrame(frame)
	if snap.Shard != id {
		t.Fatalf("shard %s", snap.Shard)
	}
	if snap.ShardName != name {
		t.Fatalf("name %s", snap.ShardName)
	}
	if !snap.HasServer || snap.ServerFPS != 54 || snap.ServerFrameMS != 120 || snap.ServerHitch != 3 {
		t.Fatalf("server stats %+v", snap)
	}
}

func TestWaitFirstSeesConnectionError(t *testing.T) {
	c := New("127.0.0.1:1", "test-pass")
	c.Start()
	defer c.Stop()
	s := c.WaitFirst(1500 * time.Millisecond)
	if s.Status != "Offline" || s.Error == "" {
		t.Fatalf("snapshot %+v", s)
	}
}

func TestDisplayStatusOfflineOnConnectionRefused(t *testing.T) {
	err := status.Error(codes.Unavailable, `connection error: desc = "transport: Error while dialing: dial tcp 127.0.0.1:2942: connectex: No connection could be made because the target machine actively refused it."`)
	if got := DisplayStatus(err); got != "Offline" {
		t.Fatalf("got %q", got)
	}
	if got := DisplayStatus(errors.New("dial tcp 127.0.0.1:2942: connect: connection refused")); got != "Offline" {
		t.Fatalf("refused: %q", got)
	}
	if got := DisplayStatus(errors.New("permission denied")); got != "permission denied" {
		t.Fatalf("other: %q", got)
	}
}

func TestFromFrameWithoutDebugHasNoShardName(t *testing.T) {
	snap := fromFrame(&pb.TelemetryStreamResponse{Game: &pb.GameFrame{}})
	if snap.ShardName != "" || snap.HasServer {
		t.Fatalf("unexpected %+v", snap)
	}
}
