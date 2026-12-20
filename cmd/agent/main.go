// station-mini2-agent collects Station Mini 2 telemetry and POSTs JSON snapshots
// to one or more panel servers.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"station-mini2-panel/internal/agent"
)

const version = "0.1.0"

func main() {
	server := flag.String("server", os.Getenv("PANEL_URL"), "comma-separated ingest URLs")
	token := flag.String("token", os.Getenv("PANEL_TOKEN"), "bearer token for /api/ingest")
	interval := flag.Duration("interval", 2*time.Second, "snapshot interval")
	once := flag.Bool("once", false, "collect and send one snapshot, then exit")
	verbose := flag.Bool("verbose", false, "log every successful send")
	flag.Parse()

	targets, err := agent.ParseTargets(*server)
	if err != nil {
		log.Fatalf("server: %v", err)
	}
	if strings.TrimSpace(*token) == "" {
		log.Fatal("token is required: pass -token or set PANEL_TOKEN")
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
		for _, r := range sender.Send(context.Background(), body) {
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

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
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

func collectAndEncode() ([]byte, error) {
	snap := agent.Collect(time.Now())
	if err := snap.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(snap)
}
