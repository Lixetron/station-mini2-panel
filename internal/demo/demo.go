// Package demo generates plausible Station Mini 2 snapshots for local UI work.
package demo

import (
	"math/rand"
	"time"

	"station-mini2-panel/internal/telemetry"
)

// Generator keeps a slow random walk so the panel looks alive without a station.
type Generator struct {
	rng      *rand.Rand
	start    time.Time
	memAvail float64
	tempC    float64
	load1    float64
	diskUsed int64
	tmpUsed  int64
}

func New(seed int64, now time.Time) *Generator {
	return &Generator{
		rng:      rand.New(rand.NewSource(seed)),
		start:    now.Add(-2613 * time.Second), // matches the real uptime we sampled
		memAvail: 60536,
		tempC:    48.0,
		load1:    0.22,
		diskUsed: 66248,
		tmpUsed:  2928,
	}
}

func (g *Generator) Snapshot(now time.Time) telemetry.Snapshot {
	g.memAvail = clamp(g.memAvail+(g.rng.Float64()-0.5)*2600, 50000, 72000)
	g.tempC = clamp(g.tempC+(g.rng.Float64()-0.5)*0.5, 45.0, 53.0)
	g.load1 = clamp(g.load1+(g.rng.Float64()-0.5)*0.07, 0.08, 0.85)
	g.diskUsed += g.rng.Int63n(9)
	if g.diskUsed > 67500 {
		g.diskUsed = 66248
	}
	g.tmpUsed = clamp64(g.tmpUsed+g.rng.Int63n(25)-12, 2600, 3400)

	uptime := int64(now.Sub(g.start).Seconds())
	if uptime < 0 {
		uptime = 0
	}
	memAvail := int64(g.memAvail)
	memTotal := int64(243996)
	free := int64(clamp(float64(memAvail)*0.115, 4200, 8600))
	cached := int64(clamp(73488+(g.rng.Float64()-0.5)*4000, 68000, 79000))
	temp := round1(g.tempC)
	load := round2(g.load1)
	playerVolume := 50

	rssBridge := int64(clamp(40100+(g.rng.Float64()-0.5)*1600, 36000, 44000))
	rssSoloist := int64(clamp(41784+(g.rng.Float64()-0.5)*1200, 38000, 45000))
	rssMini2 := int64(clamp(12444+(g.rng.Float64()-0.5)*600, 10500, 14000))
	rssMaind := int64(clamp(59400+(g.rng.Float64()-0.5)*1800, 54000, 64000))
	rssPulse := int64(5784)
	rssUnbound := int64(3952)

	dataTotal := int64(89568)
	tmpTotal := int64(121996)
	rssi := int(-54 - g.rng.Intn(4))
	// /data has ~4.5 MB of filesystem overhead: used + avail < total, as in df.
	dataAvail := dataTotal - g.diskUsed - 4608
	if dataAvail < 1024 {
		dataAvail = 1024
	}

	return telemetry.Snapshot{
		Version: 1,
		TS:      now.UnixMilli(),
		Device: telemetry.Device{
			Name:     "Станция Мини 2",
			Model:    "yandexmini_2",
			Firmware: "0.369.1.46.4778262943.20261013.299",
			IP:       "192.168.1.60",
			MAC:      "02:00:00:00:00:01",
		},
		UptimeSec: &uptime,
		Load1:     &load,
		Memory: &telemetry.Memory{
			TotalKB:     memTotal,
			AvailableKB: memAvail,
			FreeKB:      free,
			CachedKB:    cached,
			BuffersKB:   16,
			SwapTotalKB: 0,
			SwapFreeKB:  0,
		},
		Disks: []telemetry.Disk{
			{Mount: "/data", TotalKB: dataTotal, UsedKB: g.diskUsed, AvailKB: dataAvail},
			{Mount: "/tmp", TotalKB: tmpTotal, UsedKB: g.tmpUsed, AvailKB: tmpTotal - g.tmpUsed},
		},
		TempC: &temp,
		Audio: &telemetry.Audio{
			Volume:       10,
			VolumeMax:    20,
			Muted:        false,
			Player:       "spotify",
			State:        "playing",
			PlayerVolume: &playerVolume,
		},
		Music: &telemetry.Music{
			Source: "spotify",
			State:  "playing",
			Title:  "GODDESS",
			Artist: "Written by Wolves",
			Cover:  "https://image-cdn-fa.spotifycdn.com/image/ab67616d00001e02ea596acacbb7a06b6afaeac7",
		},
		Services: []telemetry.Service{
			{Name: "quasar-bridge", Label: "Quasar Bridge", Active: true, RSSKB: &rssBridge},
			{Name: "soloist", Label: "Soloist", Active: true, RSSKB: &rssSoloist},
			{Name: "spotify-mini2", Label: "spotify-mini2", Active: true, RSSKB: &rssMini2},
			{Name: "maind", Label: "Алиса (maind)", Active: true, RSSKB: &rssMaind},
			{Name: "dropbear", Label: "Dropbear SSH", Active: true, RSSKB: int64Ptr(1963)},
			{Name: "adb", Label: "ADB", Active: true, RSSKB: int64Ptr(1292)},
		},
		Processes: []telemetry.Process{
			{Name: "soloist", RSSKB: rssSoloist},
			{Name: "quasar-bridge", RSSKB: rssBridge},
			{Name: "maind · platformd", RSSKB: 26136},
			{Name: "maind · mediad", RSSKB: 15992},
			{Name: "spotify-mini2", RSSKB: rssMini2},
			{Name: "maind · fluent-bitd", RSSKB: 10520},
			{Name: "maind · telemetry", RSSKB: 6752},
			{Name: "pulseaudio", RSSKB: rssPulse},
			{Name: "unbound", RSSKB: rssUnbound},
		},
		Network: &telemetry.Network{SSID: "Home", RSSIDBM: &rssi},
	}
}

func int64Ptr(v int64) *int64 { return &v }

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clamp64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }
func round2(v float64) float64 { return float64(int(v*100+0.5)) / 100 }
