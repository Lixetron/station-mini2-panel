// Package store keeps the latest snapshot and a short in-memory history.
package store

import (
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
	mu          sync.RWMutex
	maxHistory  int
	staleAfter  time.Duration
	snapshot    *telemetry.Snapshot
	lastSeen    int64
	history     []Point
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
}

// SeedHistory appends historical points without touching the latest snapshot.
func (s *Store) SeedHistory(points []Point) {
	if len(points) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append(s.history, points...)
	if len(s.history) > s.maxHistory {
		s.history = append([]Point(nil), s.history[len(s.history)-s.maxHistory:]...)
	}
}

type State struct {
	Now      int64                `json:"now"`
	Online   bool                 `json:"online"`
	LastSeen int64                `json:"last_seen,omitempty"`
	Snapshot *telemetry.Snapshot  `json:"snapshot"`
	History  []Point              `json:"history"`
}

// State returns the current view. historyPoints limits the returned tail (0 = all).
func (s *Store) State(now time.Time, historyPoints int) State {
	nowMs := now.UnixMilli()
	s.mu.RLock()
	defer s.mu.RUnlock()

	st := State{Now: nowMs, Snapshot: s.snapshot, LastSeen: s.lastSeen}
	st.Online = s.lastSeen > 0 && nowMs-s.lastSeen <= s.staleAfter.Milliseconds()
	if len(s.history) > 0 {
		start := 0
		if historyPoints > 0 && len(s.history) > historyPoints {
			start = len(s.history) - historyPoints
		}
		st.History = append([]Point(nil), s.history[start:]...)
	}
	return st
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
