package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"station-mini2-panel/internal/store"
)

const sampleBody = `{
  "device": {"name": "Станция Мини 2", "model": "yandexmini_2"},
  "memory": {"total_kb": 243996, "available_kb": 60536},
  "disks": [{"mount": "/data", "total_kb": 89568, "used_kb": 66248, "avail_kb": 18712}],
  "temperature_c": 48.0,
  "audio": {"volume": 10, "volume_max": 20, "player": "spotify", "state": "paused"}
}`

func newTestServer(t *testing.T, token string, dist fstest.MapFS) *Server {
	t.Helper()
	st := store.New(100, 10*time.Second)
	return New(st, Options{Token: token, StatePoints: 50, Dist: dist, Version: "test"})
}

func TestIngestAuthAndState(t *testing.T) {
	srv := newTestServer(t, "secret", nil)

	req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(sampleBody))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(sampleBody))
	req.Header.Set("Authorization", "Bearer wrong")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token: status = %d, want 401", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(sampleBody))
	req.Header.Set("Authorization", "Bearer secret")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("valid ingest: status = %d, body = %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("state: status = %d", rec.Code)
	}
	var state struct {
		Online   bool `json:"online"`
		Snapshot struct {
			Device struct {
				Name string `json:"name"`
			} `json:"device"`
		} `json:"snapshot"`
		History []map[string]any `json:"history"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if !state.Online || state.Snapshot.Device.Name != "Станция Мини 2" || len(state.History) != 1 {
		t.Fatalf("unexpected state: %+v", state)
	}
}

func TestIngestValidation(t *testing.T) {
	srv := newTestServer(t, "secret", nil)
	bad := []string{
		`not json`,
		`{"memory": {"total_kb": 100, "available_kb": 200}}`,
	}
	for _, body := range bad {
		req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer secret")
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %q: status = %d, want 400", body, rec.Code)
		}
	}
}

func TestIngestAcceptsLowercaseBearer(t *testing.T) {
	srv := newTestServer(t, "secret", nil)
	req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(sampleBody))
	req.Header.Set("Authorization", "bearer secret")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
}

func TestIngestTooLarge(t *testing.T) {
	srv := newTestServer(t, "secret", nil)
	body := `{"device":{"name":"` + strings.Repeat("x", 70<<10) + `"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestIngestDisabledWithoutToken(t *testing.T) {
	srv := newTestServer(t, "", nil)
	req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(sampleBody))
	req.Header.Set("Authorization", "Bearer anything")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestStaticSPAFallback(t *testing.T) {
	dist := fstest.MapFS{
		"index.html":    {Data: []byte("<html>panel</html>")},
		"assets/app.js": {Data: []byte("console.log('ok')")},
	}
	srv := newTestServer(t, "secret", dist)

	for _, path := range []string{"/", "/some/route"} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "panel") {
			t.Errorf("%s: status = %d body = %q", path, rec.Code, rec.Body.String())
		}
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("asset: status = %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset cache-control = %q", cc)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing asset: status = %d, want 404", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	srv := newTestServer(t, "secret", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("health: status = %d body = %s", rec.Code, rec.Body.String())
	}
}
