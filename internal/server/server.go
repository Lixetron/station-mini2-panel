// Package server exposes the ingest API, state API and the embedded web panel.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"station-mini2-panel/internal/store"
	"station-mini2-panel/internal/telemetry"
)

type Options struct {
	Token         string
	Demo          bool
	HistoryPoints int
	Dist          fs.FS
	Version       string
}

type Server struct {
	store         *store.Store
	token         string
	demo          bool
	historyPoints int
	dist          fs.FS
	version       string
	mux           *http.ServeMux
	closeOnce     sync.Once
	closed        chan struct{}
}

func New(st *store.Store, opts Options) *Server {
	if opts.HistoryPoints <= 0 {
		opts.HistoryPoints = 300
	}
	s := &Server{
		store:         st,
		token:         opts.Token,
		demo:          opts.Demo,
		historyPoints: opts.HistoryPoints,
		dist:          opts.Dist,
		version:       opts.Version,
		mux:           http.NewServeMux(),
		closed:        make(chan struct{}),
	}
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/state/stream", s.handleStateStream)
	s.mux.HandleFunc("GET /api/history", s.handleHistory)
	s.mux.HandleFunc("POST /api/ingest", s.handleIngest)
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	s.mux.HandleFunc("/", s.handleStatic)
	return s
}

func (s *Server) Handler() http.Handler { return s.mux }

// Close ends active SSE streams so http.Server.Shutdown does not wait on them.
func (s *Server) Close() {
	s.closeOnce.Do(func() { close(s.closed) })
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"demo":    s.demo,
		"version": s.version,
	})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, s.store.State(time.Now()))
}

// handleStateStream pushes a "state" event on connect and after every ingest.
func (s *Server) handleStateStream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	updates, unsubscribe := s.store.Subscribe()
	defer unsubscribe()

	send := func() bool {
		data, err := json.Marshal(s.store.State(time.Now()))
		if err != nil {
			return false
		}
		// Bound each write so a stuck client cannot hold the handler forever.
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.WriteString(w, "event: state\ndata: "+string(data)+"\n\n"); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !send() {
		return
	}

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.closed:
			return
		case <-updates:
			if !send() {
				return
			}
		case <-keepalive.C:
			_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			if rc.Flush() != nil {
				return
			}
		}
	}
}

type historyResponse struct {
	Now    int64         `json:"now"`
	Points []store.Point `json:"points"`
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, _ := strconv.ParseInt(q.Get("since"), 10, 64)
	if since < 0 {
		since = 0
	}
	limit := s.historyPoints
	if raw := q.Get("limit"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v < limit {
			limit = v
		}
	}
	points := s.store.History(since, limit)
	if points == nil {
		points = []store.Point{}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, historyResponse{Now: time.Now().UnixMilli(), Points: points})
}

func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	if s.token == "" {
		http.Error(w, "ingest disabled: token is not configured", http.StatusServiceUnavailable)
		return
	}
	if !bearerMatches(r.Header.Get("Authorization"), s.token) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "cannot read body", http.StatusBadRequest)
		return
	}
	var snap telemetry.Snapshot
	if err := json.Unmarshal(body, &snap); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := snap.Validate(); err != nil {
		http.Error(w, "invalid snapshot: "+err.Error(), http.StatusBadRequest)
		return
	}
	s.store.Ingest(snap, time.Now())
	w.WriteHeader(http.StatusNoContent)
}

func bearerMatches(header, token string) bool {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(parts[1]), []byte(token)) == 1
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.dist == nil {
		http.Error(w, "frontend is not built", http.StatusServiceUnavailable)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if info, err := fs.Stat(s.dist, name); err == nil && !info.IsDir() {
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else if strings.HasSuffix(name, ".html") {
			w.Header().Set("Cache-Control", "no-cache")
		}
		http.ServeFileFS(w, r, s.dist, name)
		return
	}
	// SPA fallback: unknown non-file paths return index.html.
	if !strings.Contains(name, ".") {
		index, err := fs.ReadFile(s.dist, "index.html")
		if err != nil {
			s.writeMissingFrontend(w)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
		return
	}
	http.NotFound(w, r)
}

func (s *Server) writeMissingFrontend(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, "Frontend is not built.\nRun: cd web && npm install && npm run build\nThen rebuild the Go binary.\n")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil && !errors.Is(err, http.ErrHandlerTimeout) {
		log.Printf("write json: %v", err)
	}
}
