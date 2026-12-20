package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Version is the station agent version.
const Version = "0.1.0"

// ParseTargets splits a comma-separated list of ingest URLs.
func ParseTargets(raw string) ([]string, error) {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		u, err := url.Parse(part)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("invalid server URL %q", part)
		}
		out = append(out, part)
	}
	if len(out) == 0 {
		return nil, errors.New("no server URLs configured")
	}
	return out, nil
}

type Sender struct {
	targets []string
	token   string
	client  *http.Client
}

type Result struct {
	Target string
	Err    error
}

func NewSender(targets []string, token string) *Sender {
	return &Sender{
		targets: targets,
		token:   token,
		client:  &http.Client{Timeout: 4 * time.Second},
	}
}

// Send posts the encoded snapshot to every target concurrently.
func (s *Sender) Send(ctx context.Context, body []byte) []Result {
	results := make([]Result, len(s.targets))
	var wg sync.WaitGroup
	for i, target := range s.targets {
		wg.Add(1)
		go func(i int, target string) {
			defer wg.Done()
			results[i] = Result{Target: target, Err: s.sendOne(ctx, target, body)}
		}(i, target)
	}
	wg.Wait()
	return results
}

func (s *Sender) sendOne(ctx context.Context, target string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("User-Agent", "station-mini2-agent/"+Version)
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		text := strings.TrimSpace(string(msg))
		if text != "" {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, text)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return nil
}
