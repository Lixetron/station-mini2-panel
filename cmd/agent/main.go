// station-mini2-agent collects Station Mini 2 telemetry and either serves it
// via GET /api/metrics (pull mode) or POSTs JSON snapshots to panel servers.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"station-mini2-panel/internal/agent"
)

const version = "0.1.0"

func main() {
	server := flag.String("server", os.Getenv("PANEL_URL"), "comma-separated ingest URLs (push mode)")
	listen := flag.String("listen", os.Getenv("PANEL_LISTEN"), "listen address for GET /api/metrics (pull mode, e.g. :8081)")
	token := flag.String("token", os.Getenv("PANEL_TOKEN"), "bearer token")
	interval := flag.Duration("interval", 2*time.Second, "push interval")
	once := flag.Bool("once", false, "push: collect and send one snapshot, then exit")
	verbose := flag.Bool("verbose", false, "push: log every successful send")
	flag.Parse()

	*token = strings.TrimSpace(*token)
	if *token == "" {
		log.Fatal("token is required: pass -token or set PANEL_TOKEN")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if strings.TrimSpace(*listen) != "" {
		if err := serve(ctx, strings.TrimSpace(*listen), *token); err != nil {
			log.Fatal(err)
		}
		return
	}

	targets, err := agent.ParseTargets(*server)
	if err != nil {
		log.Fatalf("server: %v", err)
	}
	if *interval <= 0 {
		*interval = 2 * time.Second
	}
	sender := agent.NewSender(targets, *token)

	if *once {
		body, err := collectAndEncode()
		if err != nil {
			log.Fatal(err)
		}
		failed := false
		for _, r := range sender.Send(ctx, body) {
			if r.Err != nil {
				log.Printf("%s: %v", r.Target, r.Err)
				failed = true
			} else {
				log.Printf("sent to %s", r.Target)
			}
		}
		if failed {
			os.Exit(1)
		}
		return
	}

	log.Printf("station-mini2-agent %s: %d target(s), interval %s", version, len(targets), *interval)

	type targetState struct {
		failing bool
		lastLog time.Time
	}
	states := make([]targetState, len(targets))
	send := func() {
		body, err := collectAndEncode()
		if err != nil {
			log.Printf("collect: %v", err)
			return
		}
		now := time.Now()
		for i, r := range sender.Send(ctx, body) {
			st := &states[i]
			if r.Err != nil {
				if !st.failing || now.Sub(st.lastLog) >= 30*time.Second {
					log.Printf("%s: %v", r.Target, r.Err)
					st.lastLog = now
				}
				st.failing = true
				continue
			}
			if st.failing {
				log.Printf("%s: connection restored", r.Target)
				st.failing = false
			} else if *verbose {
				log.Printf("%s: sent", r.Target)
			}
		}
	}

	send()
	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			send()
		}
	}
}

func serve(ctx context.Context, addr, token string) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           agent.NewMetricsHandler(token),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	log.Printf("station-mini2-agent %s: serving GET /api/metrics on %s", version, addr)
	err := srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		<-done
		return nil
	}
	return err
}

func collectAndEncode() ([]byte, error) {
	snap := agent.Collect(time.Now())
	if err := snap.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(snap)
}
