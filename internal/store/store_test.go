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

	got := st.State(now.Add(3 * time.Second))
	if !got.Online {
		t.Fatal("expected online right after ingest")
	}
	if got.Snapshot == nil || got.Snapshot.TS != now.UnixMilli() {
		t.Fatalf("expected snapshot with filled ts, got %+v", got.Snapshot)
	}
	if got.LastSeen != now.UnixMilli() {
		t.Fatalf("lastSeen = %d, want %d", got.LastSeen, now.UnixMilli())
	}
	if got.Point == nil {
		t.Fatal("expected latest point in state")
	}
	if got.Point.MemAvailKB != 60536 || got.Point.DiskAvailKB != 18712 || got.Point.DiskTotalKB != 89568 {
		t.Fatalf("unexpected point: %+v", got.Point)
	}
	if got.Point.TempC == nil || *got.Point.TempC != 48.0 || got.Point.Volume == nil || *got.Point.Volume != 10 {
		t.Fatalf("missing temp/volume in point: %+v", got.Point)
	}

	hist := st.History(0, 0)
	if len(hist) != 1 || hist[0].T != now.UnixMilli() {
		t.Fatalf("history = %+v, want one point at now", hist)
	}

	stale := st.State(now.Add(11 * time.Second))
	if stale.Online {
		t.Fatal("expected offline after stale window")
	}
}

func TestSubscribeSignalsOnIngest(t *testing.T) {
	st := New(10, 10*time.Second)
	ch, unsubscribe := st.Subscribe()
	st.Ingest(sampleSnapshot(), time.Now())
	select {
	case <-ch:
	default:
		t.Fatal("expected signal after ingest")
	}
	st.Ingest(sampleSnapshot(), time.Now())
	st.Ingest(sampleSnapshot(), time.Now())
	select {
	case <-ch:
	default:
		t.Fatal("expected coalesced signal")
	}
	unsubscribe()
}

func TestHistoryCapTailAndSince(t *testing.T) {
	st := New(5, 10*time.Second)
	base := time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC)
	for i := 0; i < 8; i++ {
		st.Ingest(sampleSnapshot(), base.Add(time.Duration(i)*time.Second))
	}
	all := st.History(0, 0)
	if len(all) != 5 {
		t.Fatalf("history len = %d, want 5", len(all))
	}
	if all[0].T != base.Add(3*time.Second).UnixMilli() {
		t.Fatalf("oldest kept point = %d, want t+3s", all[0].T)
	}
	tail := st.History(0, 2)
	if len(tail) != 2 {
		t.Fatalf("tail len = %d, want 2", len(tail))
	}
	if tail[1].T != base.Add(7*time.Second).UnixMilli() {
		t.Fatalf("tail newest = %d, want t+7s", tail[1].T)
	}
	since := st.History(base.Add(5*time.Second).UnixMilli(), 0)
	if len(since) != 2 || since[0].T != base.Add(6*time.Second).UnixMilli() || since[1].T != base.Add(7*time.Second).UnixMilli() {
		t.Fatalf("since = %+v, want points t+6s and t+7s", since)
	}
	if got := st.History(base.Add(10*time.Second).UnixMilli(), 0); len(got) != 0 {
		t.Fatalf("future since returned %d points, want 0", len(got))
	}
}
