package telemetry

import (
	"testing"

	"github.com/mkronvold/clog/internal/telemetry/pb"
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

func TestFromFrameWithoutDebugHasNoShardName(t *testing.T) {
	snap := fromFrame(&pb.TelemetryStreamResponse{Game: &pb.GameFrame{}})
	if snap.ShardName != "" || snap.HasServer {
		t.Fatalf("unexpected %+v", snap)
	}
}
