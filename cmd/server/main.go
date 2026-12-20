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
	"station-mini2-panel/internal/poller"
	"station-mini2-panel/internal/server"
	"station-mini2-panel/internal/store"
	"station-mini2-panel/internal/telemetry"
	"station-mini2-panel/web"
)

const version = "0.1.0"

func main() {
	var (
		addr           = flag.String("addr", ":8080", "HTTP listen address")
		token          = flag.String("token", os.Getenv("PANEL_TOKEN"), "bearer token for POST /api/ingest (and default for --source-token)")
		source         = flag.String("source", os.Getenv("PANEL_SOURCE"), "station agent metrics URL to poll (pull mode)")
		sourceToken    = flag.String("source-token", os.Getenv("PANEL_SOURCE_TOKEN"), "bearer token for --source (defaults to --token)")
		sourceInterval = flag.Duration("source-interval", 2*time.Second, "poll interval for --source")
		demoMode       = flag.Bool("demo", false, "simulate a station and serve synthetic data")
		demoInterval   = flag.Duration("demo-interval", 2*time.Second, "demo snapshot interval")
		staleAfter     = flag.Duration("stale-after", 10*time.Second, "mark the station offline after this silence")
		maxHistory     = flag.Int("history", 1800, "max history points kept in memory")
		historyPoints  = flag.Int("history-points", 300, "max history points returned by /api/history")
	)
	flag.Parse()

	*token = strings.TrimSpace(*token)
	*source = strings.TrimSpace(*source)
	*sourceToken = strings.TrimSpace(*sourceToken)

	if *demoMode && *source != "" {
		log.Fatal("use either -demo or -source, not both")
	}
	if *source != "" {
		if err := poller.ValidateURL(*source); err != nil {
			log.Fatalf("source: %v", err)
		}
		if *sourceToken == "" {
			*sourceToken = *token
		}
		if *sourceToken == "" {
			log.Fatal("source token is required: pass -source-token or -token")
		}
	}
	if !*demoMode && *token == "" && *source == "" {
		log.Fatal("token or source is required: pass -token/PANEL_TOKEN or -source/PANEL_SOURCE (or run with -demo)")
	}

	st := store.New(*maxHistory, *staleAfter)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if *demoMode {
		startDemo(ctx, st, *demoInterval)
		log.Printf("demo mode: synthetic station data every %s", *demoInterval)
	}

	if *source != "" {
		p := &poller.Poller{URL: *source, Token: *sourceToken, Interval: *sourceInterval, UserAgent: "station-mini2-panel/" + version}
		var failing bool
		var lastLog time.Time
		p.OnSnapshot = func(snap telemetry.Snapshot) {
			if failing {
				log.Printf("source %s: connection restored", *source)
				failing = false
			}
			st.Ingest(snap, time.Now())
		}
		p.OnError = func(err error) {
			now := time.Now()
			if !failing || now.Sub(lastLog) >= 30*time.Second {
				log.Printf("source %s: %v", *source, err)
				lastLog = now
			}
			failing = true
		}
		go p.Run(ctx)
		log.Printf("pull mode: polling %s every %s", *source, *sourceInterval)
	}

	dist, err := fs.Sub(web.FS, "dist")
	if err != nil {
		log.Fatalf("embedded frontend: %v", err)
	}

	srv := server.New(st, server.Options{
		Token:         *token,
		Demo:          *demoMode,
		HistoryPoints: *historyPoints,
		Dist:          dist,
		Version:       version,
	})

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		srv.Close()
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
	<-shutdownDone
}

// startDemo seeds ten minutes of history and keeps appending fresh snapshots.
func startDemo(ctx context.Context, st *store.Store, interval time.Duration) {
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
		for {
			select {
			case <-ctx.Done():
				return
			case t := <-ticker.C:
				st.Ingest(g.Snapshot(t), t)
			}
		}
	}()
}
