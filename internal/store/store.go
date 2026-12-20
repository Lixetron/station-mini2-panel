// Package store keeps the latest snapshot and a short in-memory history.
package store

import (
	"sort"
	"sync"
	"time"

	"station-mini2-panel/internal/telemetry"
)

// Point is the subset of a snapshot kept for charts.
type Point struct {
	T           int64    `json:"t"` // unix ms, server receive time
	MemAvailKB  int64    `json:"mem_avail_kb,omitempty"`
	MemTotalKB  int64    `json:"mem_total_kb,omitempty"`
	TempC       *float64 `json:"temp_c,omitempty"`
	Volume      *int     `json:"volume,omitempty"`
	DiskAvailKB int64    `json:"disk_avail_kb,omitempty"`
	DiskTotalKB int64    `json:"disk_total_kb,omitempty"`
	Load1       *float64 `json:"load1,omitempty"`
}

type Store struct {
	mu         sync.RWMutex
	maxHistory int
	staleAfter time.Duration
	snapshot   *telemetry.Snapshot
	lastSeen   int64
	history    []Point
	subs       map[chan struct{}]struct{}
}

func New(maxHistory int, staleAfter time.Duration) *Store {
	if maxHistory <= 0 {
		maxHistory = 1800
	}
	if staleAfter <= 0 {
		staleAfter = 10 * time.Second
	}
	return &Store{maxHistory: maxHistory, staleAfter: staleAfter}
}

// Ingest stores a snapshot received at now. It fills ts if the agent left it empty.
func (s *Store) Ingest(snap telemetry.Snapshot, now time.Time) {
	nowMs := now.UnixMilli()
	if snap.TS == 0 {
		snap.TS = nowMs
	}
	point := pointFrom(snap, nowMs)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshot = &snap
	s.lastSeen = nowMs
	s.history = append(s.history, point)
	if len(s.history) > s.maxHistory {
		s.history = append([]Point(nil), s.history[len(s.history)-s.maxHistory:]...)
	}
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// Subscribe returns a coalescing signal channel fired after each Ingest and a
// function that unsubscribes and closes it.
func (s *Store) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	if s.subs == nil {
		s.subs = make(map[chan struct{}]struct{})
	}
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
		close(ch)
	}
}

type State struct {
	Now      int64               `json:"now"`
	Online   bool                `json:"online"`
	LastSeen int64               `json:"last_seen,omitempty"`
	Snapshot *telemetry.Snapshot `json:"snapshot"`
	Point    *Point              `json:"point,omitempty"`
}

// State returns the latest snapshot and the newest history point. History is
// served separately by History so periodic polling stays small.
func (s *Store) State(now time.Time) State {
	nowMs := now.UnixMilli()
	s.mu.RLock()
	defer s.mu.RUnlock()

	st := State{Now: nowMs, Snapshot: s.snapshot, LastSeen: s.lastSeen}
	st.Online = s.lastSeen > 0 && nowMs-s.lastSeen <= s.staleAfter.Milliseconds()
	if len(s.history) > 0 {
		p := s.history[len(s.history)-1]
		st.Point = &p
	}
	return st
}

// History returns points newer than sinceMs (0 = from the beginning) capped
// to the last limit points (limit <= 0 = all).
func (s *Store) History(sinceMs int64, limit int) []Point {
	s.mu.RLock()
	defer s.mu.RUnlock()

	start := 0
	if sinceMs > 0 {
		start = sort.Search(len(s.history), func(i int) bool { return s.history[i].T > sinceMs })
	}
	pts := s.history[start:]
	if limit > 0 && len(pts) > limit {
		pts = pts[len(pts)-limit:]
	}
	if len(pts) == 0 {
		return nil
	}
	return append([]Point(nil), pts...)
}

func pointFrom(snap telemetry.Snapshot, nowMs int64) Point {
	p := Point{T: nowMs}
	if snap.Memory != nil {
		p.MemAvailKB = snap.Memory.AvailableKB
		p.MemTotalKB = snap.Memory.TotalKB
	}
	if snap.TempC != nil {
		v := *snap.TempC
		p.TempC = &v
	}
	if snap.Audio != nil {
		v := snap.Audio.Volume
		p.Volume = &v
	}
	if snap.Load1 != nil {
		v := *snap.Load1
		p.Load1 = &v
	}
	for _, d := range snap.Disks {
		if d.Mount == "/data" || p.DiskTotalKB == 0 {
			p.DiskAvailKB = d.AvailKB
			p.DiskTotalKB = d.TotalKB
			if d.Mount == "/data" {
				break
			}
		}
	}
	return p
}
