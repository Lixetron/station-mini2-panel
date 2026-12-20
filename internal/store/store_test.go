package store

import (
	"testing"
	"time"

	"station-mini2-panel/internal/telemetry"
)

func sampleSnapshot() telemetry.Snapshot {
	temp := 48.0
	vol := 10
	load := 0.2
	return telemetry.Snapshot{
		Device: telemetry.Device{Name: "Станция Мини 2"},
		Load1:  &load,
		Memory: &telemetry.Memory{TotalKB: 243996, AvailableKB: 60536},
		Disks: []telemetry.Disk{
			{Mount: "/tmp", TotalKB: 121996, UsedKB: 2928, AvailKB: 119068},
			{Mount: "/data", TotalKB: 89568, UsedKB: 66248, AvailKB: 18712},
		},
		TempC: &temp,
		Audio: &telemetry.Audio{Volume: vol, VolumeMax: 20},
	}
}

func TestIngestSetsStateAndOnlineWindow(t *testing.T) {
	st := New(100, 10*time.Second)
	now := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	st.Ingest(sampleSnapshot(), now)

	got := st.State(now.Add(3*time.Second), 0)
	if !got.Online {
		t.Fatal("expected online right after ingest")
	}
	if got.Snapshot == nil || got.Snapshot.TS != now.UnixMilli() {
		t.Fatalf("expected snapshot with filled ts, got %+v", got.Snapshot)
	}
	if got.LastSeen != now.UnixMilli() {
		t.Fatalf("lastSeen = %d, want %d", got.LastSeen, now.UnixMilli())
	}
	if len(got.History) != 1 {
		t.Fatalf("history len = %d, want 1", len(got.History))
	}
	p := got.History[0]
	if p.MemAvailKB != 60536 || p.DiskAvailKB != 18712 || p.DiskTotalKB != 89568 {
		t.Fatalf("unexpected point: %+v", p)
	}
	if p.TempC == nil || *p.TempC != 48.0 || p.Volume == nil || *p.Volume != 10 {
		t.Fatalf("missing temp/volume in point: %+v", p)
	}

	stale := st.State(now.Add(11*time.Second), 0)
	if stale.Online {
		t.Fatal("expected offline after stale window")
	}
}

func TestHistoryCapAndTail(t *testing.T) {
	st := New(5, 10*time.Second)
	base := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	for i := 0; i < 8; i++ {
		st.Ingest(sampleSnapshot(), base.Add(time.Duration(i)*time.Second))
	}
	all := st.State(base.Add(10*time.Second), 0)
	if len(all.History) != 5 {
		t.Fatalf("history len = %d, want 5", len(all.History))
	}
	if all.History[0].T != base.Add(3*time.Second).UnixMilli() {
		t.Fatalf("oldest kept point = %d, want t+3s", all.History[0].T)
	}
	tail := st.State(base.Add(10*time.Second), 2)
	if len(tail.History) != 2 {
		t.Fatalf("tail len = %d, want 2", len(tail.History))
	}
	if tail.History[1].T != base.Add(7*time.Second).UnixMilli() {
		t.Fatalf("tail newest = %d, want t+7s", tail.History[1].T)
	}
}
