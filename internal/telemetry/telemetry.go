// Package telemetry defines the snapshot format sent by the station agent.
package telemetry

import (
	"errors"
	"fmt"
	"net/url"
)

// Snapshot is one point-in-time report from the station. Every section except
// Device is optional so a partial agent still produces a useful panel.
type Snapshot struct {
	Version   int       `json:"version,omitempty"`
	TS        int64     `json:"ts,omitempty"`
	Device    Device    `json:"device"`
	UptimeSec *int64    `json:"uptime_s,omitempty"`
	Load1     *float64  `json:"load1,omitempty"`
	Load5     *float64  `json:"load5,omitempty"`
	Load15    *float64  `json:"load15,omitempty"`
	Memory    *Memory   `json:"memory,omitempty"`
	Disks     []Disk    `json:"disks,omitempty"`
	TempC     *float64  `json:"temperature_c,omitempty"`
	Audio     *Audio    `json:"audio,omitempty"`
	Music     *Music    `json:"music,omitempty"`
	Services  []Service `json:"services,omitempty"`
	Processes []Process `json:"processes,omitempty"`
	Network   *Network  `json:"network,omitempty"`
}

type Device struct {
	Name     string `json:"name,omitempty"`
	Model    string `json:"model,omitempty"`
	Firmware string `json:"firmware,omitempty"`
	IP       string `json:"ip,omitempty"`
	MAC      string `json:"mac,omitempty"`
}

type Memory struct {
	TotalKB     int64 `json:"total_kb"`
	AvailableKB int64 `json:"available_kb"`
	FreeKB      int64 `json:"free_kb,omitempty"`
	CachedKB    int64 `json:"cached_kb,omitempty"`
	BuffersKB   int64 `json:"buffers_kb,omitempty"`
	SwapTotalKB int64 `json:"swap_total_kb,omitempty"`
	SwapFreeKB  int64 `json:"swap_free_kb,omitempty"`
}

type Disk struct {
	Mount   string `json:"mount"`
	TotalKB int64  `json:"total_kb"`
	UsedKB  int64  `json:"used_kb,omitempty"`
	AvailKB int64  `json:"avail_kb"`
}

type Audio struct {
	Volume       int    `json:"volume"`
	VolumeMax    int    `json:"volume_max,omitempty"`
	Muted        bool   `json:"muted,omitempty"`
	Player       string `json:"player,omitempty"`
	State        string `json:"state,omitempty"`
	PlayerVolume *int   `json:"player_volume,omitempty"`
}

// Music is the track currently playing (or paused) on the station.
type Music struct {
	Source string `json:"source"`
	State  string `json:"state"`
	Title  string `json:"title,omitempty"`
	Artist string `json:"artist,omitempty"`
	Album  string `json:"album,omitempty"`
	Cover  string `json:"cover_url,omitempty"`
}

type Service struct {
	Name   string `json:"name"`
	Label  string `json:"label,omitempty"`
	Active bool   `json:"active"`
	RSSKB  *int64 `json:"rss_kb,omitempty"`
}

type Process struct {
	Name  string `json:"name"`
	RSSKB int64  `json:"rss_kb"`
}

type Network struct {
	SSID    string `json:"ssid,omitempty"`
	RSSIDBM *int   `json:"rssi_dbm,omitempty"`
}

// Validate rejects obviously broken snapshots before they replace the panel state.
func (s *Snapshot) Validate() error {
	if s.UptimeSec != nil && *s.UptimeSec < 0 {
		return errors.New("uptime_s must not be negative")
	}
	for name, v := range map[string]*float64{"load1": s.Load1, "load5": s.Load5, "load15": s.Load15} {
		if v != nil && (*v < 0 || *v > 1000) {
			return fmt.Errorf("%s out of range", name)
		}
	}
	if s.Memory != nil {
		m := s.Memory
		if m.TotalKB <= 0 {
			return errors.New("memory.total_kb must be positive")
		}
		if m.AvailableKB < 0 || m.AvailableKB > m.TotalKB {
			return errors.New("memory.available_kb out of range")
		}
		for name, v := range map[string]int64{"free_kb": m.FreeKB, "cached_kb": m.CachedKB, "buffers_kb": m.BuffersKB} {
			if v < 0 || v > m.TotalKB {
				return fmt.Errorf("memory.%s out of range", name)
			}
		}
		if m.SwapTotalKB < 0 || m.SwapFreeKB < 0 || m.SwapFreeKB > m.SwapTotalKB {
			return errors.New("memory swap values out of range")
		}
	}
	for i, d := range s.Disks {
		if d.Mount == "" {
			return fmt.Errorf("disks[%d].mount is required", i)
		}
		if d.TotalKB <= 0 || d.AvailKB < 0 || d.AvailKB > d.TotalKB {
			return fmt.Errorf("disks[%d] has invalid sizes", i)
		}
		if d.UsedKB < 0 || d.UsedKB > d.TotalKB {
			return fmt.Errorf("disks[%d].used_kb out of range", i)
		}
	}
	if s.TempC != nil && (*s.TempC < -50 || *s.TempC > 150) {
		return errors.New("temperature_c out of range")
	}
	if s.Audio != nil {
		max := s.Audio.VolumeMax
		if max <= 0 {
			max = 20
		}
		if s.Audio.Volume < 0 || s.Audio.Volume > max {
			return errors.New("audio.volume out of range")
		}
		if s.Audio.PlayerVolume != nil && (*s.Audio.PlayerVolume < 0 || *s.Audio.PlayerVolume > 100) {
			return errors.New("audio.player_volume out of range")
		}
	}
	if s.Music != nil {
		m := s.Music
		if m.Source != "spotify" && m.Source != "yandex" {
			return errors.New("music.source must be spotify or yandex")
		}
		if m.State != "playing" && m.State != "paused" {
			return errors.New("music.state must be playing or paused")
		}
		for name, v := range map[string]string{"title": m.Title, "artist": m.Artist, "album": m.Album} {
			if len([]rune(v)) > 500 {
				return fmt.Errorf("music.%s is too long", name)
			}
		}
		if m.Cover != "" {
			u, err := url.Parse(m.Cover)
			if err != nil || u.Scheme != "https" || u.Host == "" || len(m.Cover) > 1024 {
				return errors.New("music.cover_url must be an https URL")
			}
		}
	}
	for i, svc := range s.Services {
		if svc.Name == "" {
			return fmt.Errorf("services[%d].name is required", i)
		}
		if svc.RSSKB != nil && *svc.RSSKB < 0 {
			return fmt.Errorf("services[%d].rss_kb must not be negative", i)
		}
	}
	for i, p := range s.Processes {
		if p.RSSKB < 0 {
			return fmt.Errorf("processes[%d].rss_kb must not be negative", i)
		}
	}
	if s.Network != nil && s.Network.RSSIDBM != nil && (*s.Network.RSSIDBM < -200 || *s.Network.RSSIDBM > 0) {
		return errors.New("network.rssi_dbm out of range")
	}
	return nil
}
