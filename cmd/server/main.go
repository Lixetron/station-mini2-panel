package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"station-mini2-panel/internal/demo"
	"station-mini2-panel/internal/server"
	"station-mini2-panel/internal/store"
	"station-mini2-panel/web"
)

const version = "0.1.0"

func main() {
	var (
		addr         = flag.String("addr", ":8080", "HTTP listen address")
		token        = flag.String("token", os.Getenv("PANEL_TOKEN"), "bearer token for POST /api/ingest")
		demoMode     = flag.Bool("demo", false, "simulate a station and serve synthetic data")
		demoInterval = flag.Duration("demo-interval", 2*time.Second, "demo snapshot interval")
		staleAfter   = flag.Duration("stale-after", 10*time.Second, "mark the station offline after this silence")
		maxHistory   = flag.Int("history", 1800, "max history points kept in memory")
		statePoints  = flag.Int("state-points", 300, "history points returned by /api/state")
	)
	flag.Parse()

	if !*demoMode && *token == "" {
		log.Fatal("token is required: pass -token or set PANEL_TOKEN (or run with -demo)")
	}

	st := store.New(*maxHistory, *staleAfter)

	if *demoMode {
		startDemo(st, *demoInterval)
		log.Printf("demo mode: synthetic station data every %s", *demoInterval)
	}

	dist, err := fs.Sub(web.FS, "dist")
	if err != nil {
		log.Fatalf("embedded frontend: %v", err)
	}

	srv := server.New(st, server.Options{
		Token:       *token,
		Demo:        *demoMode,
		StatePoints: *statePoints,
		Dist:        dist,
		Version:     version,
	})

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	display := *addr
	if strings.HasPrefix(display, ":") {
		display = "localhost" + display
	}
	log.Printf("station-mini2-panel %s listening on http://%s", version, display)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// startDemo seeds ten minutes of history and keeps appending fresh snapshots.
func startDemo(st *store.Store, interval time.Duration) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	now := time.Now()
	g := demo.New(42, now)
	const seedPoints = 300
	for i := seedPoints; i >= 1; i-- {
		t := now.Add(-time.Duration(i) * interval)
		st.Ingest(g.Snapshot(t), t)
	}
	st.Ingest(g.Snapshot(now), now)

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for t := range ticker.C {
			st.Ingest(g.Snapshot(t), t)
		}
	}()
}
