package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"station-mini2-panel/internal/telemetry"
)

func TestParseMeminfo(t *testing.T) {
	data := `MemTotal:         243996 kB
MemFree:            8036 kB
MemAvailable:      63152 kB
Buffers:              16 kB
Cached:            74056 kB
SwapTotal:             0 kB
SwapFree:              0 kB
`
	m := parseMeminfo(data)
	if m == nil {
		t.Fatal("expected memory")
	}
	if m.TotalKB != 243996 || m.AvailableKB != 63152 || m.FreeKB != 8036 || m.CachedKB != 74056 || m.BuffersKB != 16 {
		t.Fatalf("unexpected memory: %+v", m)
	}
	if m.SwapTotalKB != 0 || m.SwapFreeKB != 0 {
		t.Fatalf("unexpected swap: %+v", m)
	}
}

func TestParseMeminfoFallbackAvailable(t *testing.T) {
	m := parseMeminfo("MemTotal: 1000 kB\nMemFree: 100 kB\nBuffers: 50 kB\nCached: 200 kB\n")
	if m == nil || m.AvailableKB != 350 {
		t.Fatalf("fallback available = %+v, want 350", m)
	}
}

func TestParseWireless(t *testing.T) {
	data := `Inter-| sta-|   Quality        |   Discarded packets               | Missed | WE
 face | tus | link level noise |  nwid  crypt   frag  retry   misc | beacon | 22
 wlan0: 0000   61.  -49.  -256        0      0      0     19      0        0
  p2p0: 0000    0     0     0        0      0      0      0      0        0
`
	rssi := parseWireless(data)
	if rssi == nil || *rssi != -49 {
		t.Fatalf("rssi = %v, want -49", rssi)
	}
	if parseWireless("no wireless here") != nil {
		t.Fatal("expected nil for missing interface")
	}
	if parseWireless("wlan0: 0000 61. 5. 0 0 0 0 0 0 0 0\n") != nil {
		t.Fatal("expected positive level to be ignored")
	}
}

func TestParseStatusAndDisplayName(t *testing.T) {
	comm, rss := parseStatus("Name:\tmaind\nVmRSS:\t  26136 kB\n")
	if comm != "maind" || rss != 26136 {
		t.Fatalf("status = %q %d", comm, rss)
	}
	if got := displayName("maind", "/system/vendor/quasar/maind --platformd"); got != "maind · platformd" {
		t.Fatalf("maind display = %q", got)
	}
	if got := displayName("ld-linux-armhf.", "ld-linux-armhf.so.3 --library-path lib /bkupgrade/data/local/opt/soloist/bin/soloist -n Станция"); got != "soloist" {
		t.Fatalf("soloist display = %q", got)
	}
	if got := displayName("ld-linux-armhf.", "ld-linux-armhf.so.3 --library-path lib /bkupgrade/data/local/opt/soloist/bin/pulseaudio --daemonize=no"); got != "pulseaudio" {
		t.Fatalf("pulseaudio display = %q", got)
	}
	if got := displayName("station-mini2-a", "/data/opt/station-mini2-agent/station-mini2-agent"); got != "station-mini2-agent" {
		t.Fatalf("agent display = %q", got)
	}
}

func TestBuildServicesAggregatesMaind(t *testing.T) {
	procs := []procInfo{
		{comm: "maind", rssKB: 100, display: "maind · platformd"},
		{comm: "maind", rssKB: 50, display: "maind · mediad"},
		{comm: "quasar-bridge", rssKB: 200, display: "quasar-bridge"},
		{comm: "ld-linux-armhf.", rssKB: 300, display: "soloist"},
	}
	svcs := buildServices(procs)
	byName := map[string]telemetry.Service{}
	for _, s := range svcs {
		byName[s.Name] = s
	}
	maind := byName["maind"]
	if !maind.Active || maind.RSSKB == nil || *maind.RSSKB != 150 {
		t.Fatalf("maind service = %+v", maind)
	}
	if s := byName["soloist"]; !s.Active || s.RSSKB == nil || *s.RSSKB != 300 {
		t.Fatalf("soloist service = %+v", s)
	}
	if s := byName["dropbear"]; s.Active {
		t.Fatalf("dropbear should be inactive: %+v", s)
	}
	if s := byName["quasar-bridge"]; !s.Active || s.RSSKB == nil || *s.RSSKB != 200 {
		t.Fatalf("running quasar-bridge service = %+v", s)
	}
	withoutBridge := map[string]telemetry.Service{}
	for _, s := range buildServices(procs[:1]) {
		withoutBridge[s.Name] = s
	}
	if _, ok := withoutBridge["quasar-bridge"]; ok {
		t.Fatal("inactive quasar-bridge must be hidden")
	}
}

func TestParseTargets(t *testing.T) {
	targets, err := ParseTargets(" http://192.168.1.10:8080/api/ingest , http://192.168.1.50:8080/api/ingest ")
	if err != nil {
		t.Fatalf("ParseTargets: %v", err)
	}
	if len(targets) != 2 || targets[0] != "http://192.168.1.10:8080/api/ingest" {
		t.Fatalf("targets = %v", targets)
	}
	for _, bad := range []string{"", "192.168.1.10:8080", "ftp://host/ingest"} {
		if _, err := ParseTargets(bad); err == nil {
			t.Errorf("ParseTargets(%q) expected error", bad)
		}
	}
}

func TestSenderSendsToAllTargets(t *testing.T) {
	var hits atomic.Int32
	var gotAuth atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/ingest" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		gotAuth.Store(r.Header.Get("Content-Type"))
		var snap telemetry.Snapshot
		if err := json.NewDecoder(r.Body).Decode(&snap); err != nil {
			t.Errorf("decode body: %v", err)
		}
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	sender := NewSender([]string{srv.URL + "/api/ingest", srv.URL + "/api/ingest"}, "secret")
	results := sender.Send(context.Background(), []byte(`{"device":{"name":"test"}}`))
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	for _, r := range results {
		if r.Err != nil {
			t.Fatalf("send error: %v", r.Err)
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2", hits.Load())
	}
	if gotAuth.Load() != "application/json" {
		t.Fatalf("content-type = %v", gotAuth.Load())
	}
}

func TestSenderReportsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer srv.Close()
	sender := NewSender([]string{srv.URL}, "wrong")
	res := sender.Send(context.Background(), []byte(`{}`))
	if len(res) != 1 || res[0].Err == nil || !strings.Contains(res[0].Err.Error(), "401") {
		t.Fatalf("expected 401 error, got %+v", res)
	}
}

func TestParseSSID(t *testing.T) {
	cases := []struct {
		name, status, want string
	}{
		{"plain", "bssid=58:f2:fc:e1:3e:e8\nfreq=2412\nssid=HUAWEI-F1C4UI\nid=3\n\n", "HUAWEI-F1C4UI"},
		{"spaces and equals", "ssid=My Home = 5G \nid=3\n", "My Home = 5G "},
		{"cyrillic", "ssid=Дом\n\n", "Дом"},
		{"empty value", "ssid=\nid=3\n", ""},
		{"fail", "FAIL\n", ""},
		{"empty", "", ""},
	}
	for _, tc := range cases {
		if got := parseSSID(strings.NewReader(tc.status)); got != tc.want {
			t.Errorf("%s: ssid = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCollectOnNonStationDoesNotPanic(t *testing.T) {
	// On Windows/Linux dev machines most /proc files are missing; Collect must still return a valid snapshot.
	snap := Collect(time.Unix(1766234567, 0))
	if snap.Version != 1 || snap.TS == 0 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}
