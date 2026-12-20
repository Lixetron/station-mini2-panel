// Package poller fetches telemetry snapshots from the station agent's HTTP API.
package poller

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"station-mini2-panel/internal/telemetry"
)

// ValidateURL checks that raw is an http(s) URL with a host.
func ValidateURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid source URL %q", raw)
	}
	return nil
}

type Poller struct {
	URL        string
	Token      string
	Interval   time.Duration
	UserAgent  string
	Client     *http.Client
	OnSnapshot func(telemetry.Snapshot)
	OnError    func(error)
}

func (p *Poller) Run(ctx context.Context) {
	if p.Interval <= 0 {
		p.Interval = 2 * time.Second
	}
	if p.Client == nil {
		p.Client = &http.Client{Timeout: 4 * time.Second}
	}
	p.pollOnce(ctx)
	ticker := time.NewTicker(p.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.pollOnce(ctx)
		}
	}
}

func (p *Poller) pollOnce(ctx context.Context) {
	snap, err := p.Fetch(ctx)
	if err != nil {
		if ctx.Err() == nil && p.OnError != nil {
			p.OnError(err)
		}
		return
	}
	if p.OnSnapshot != nil {
		p.OnSnapshot(snap)
	}
}

// Fetch performs one authenticated GET and validates the returned snapshot.
func (p *Poller) Fetch(ctx context.Context) (telemetry.Snapshot, error) {
	var snap telemetry.Snapshot
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		return snap, err
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	req.Header.Set("Accept", "application/json")
	if p.UserAgent != "" {
		req.Header.Set("User-Agent", p.UserAgent)
	}
	client := p.Client
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return snap, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		text := strings.TrimSpace(string(msg))
		if text != "" {
			return snap, fmt.Errorf("HTTP %d: %s", resp.StatusCode, text)
		}
		return snap, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if err != nil {
		return snap, err
	}
	if err := json.Unmarshal(body, &snap); err != nil {
		return snap, fmt.Errorf("decode: %w", err)
	}
	if err := snap.Validate(); err != nil {
		return snap, fmt.Errorf("invalid snapshot: %w", err)
	}
	return snap, nil
}
