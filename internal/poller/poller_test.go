package poller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"station-mini2-panel/internal/telemetry"
)

func sampleSnapshot() telemetry.Snapshot {
	return telemetry.Snapshot{
		Version: 1,
		Device:  telemetry.Device{Name: "Станция Мини 2", IP: "192.168.20.60"},
		Memory:  &telemetry.Memory{TotalKB: 243996, AvailableKB: 60536},
	}
}

func TestValidateURL(t *testing.T) {
	if err := ValidateURL("http://192.168.20.60:8081/api/metrics"); err != nil {
		t.Fatalf("valid URL rejected: %v", err)
	}
	for _, bad := range []string{"", "192.168.20.60:8081", "ftp://host/api"} {
		if err := ValidateURL(bad); err == nil {
			t.Errorf("ValidateURL(%q) expected error", bad)
		}
	}
}

func TestPollerFetchesWithToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(sampleSnapshot())
	}))
	defer srv.Close()

	p := &Poller{URL: srv.URL + "/api/metrics", Token: "secret"}
	snap, err := p.Fetch(context.Background())
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if snap.Device.Name != "Станция Мини 2" || snap.Memory == nil || snap.Memory.AvailableKB != 60536 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	bad := &Poller{URL: srv.URL + "/api/metrics", Token: "wrong"}
	if _, err := bad.Fetch(context.Background()); err == nil {
		t.Fatal("expected error for wrong token")
	}
}

func TestPollerRunCallsOnSnapshot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(sampleSnapshot())
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	count := 0
	var errs []error
	p := &Poller{
		URL:      srv.URL + "/api/metrics",
		Token:    "secret",
		Interval: 15 * time.Millisecond,
		OnSnapshot: func(snap telemetry.Snapshot) {
			mu.Lock()
			count++
			n := count
			mu.Unlock()
			if n >= 2 {
				cancel()
			}
		},
		OnError: func(err error) {
			mu.Lock()
			errs = append(errs, err)
			mu.Unlock()
		},
	}
	done := make(chan struct{})
	go func() {
		p.Run(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("poller did not stop after cancel")
	}
	mu.Lock()
	defer mu.Unlock()
	if count < 2 {
		t.Fatalf("snapshots = %d, want >= 2", count)
	}
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
}
