package telemetry

import "testing"

func TestValidate(t *testing.T) {
	ok := Snapshot{
		Memory: &Memory{TotalKB: 243996, AvailableKB: 60536},
		Disks:  []Disk{{Mount: "/data", TotalKB: 89568, AvailKB: 18712}},
		Audio:  &Audio{Volume: 10, VolumeMax: 20},
		Music:  &Music{Source: "spotify", State: "playing", Title: "GODDESS", Artist: "Written by Wolves", Cover: "https://example.com/cover.jpg"},
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid snapshot rejected: %v", err)
	}

	cases := map[string]Snapshot{
		"memory total":     {Memory: &Memory{TotalKB: 0, AvailableKB: 0}},
		"memory available": {Memory: &Memory{TotalKB: 100, AvailableKB: 101}},
		"memory cached":    {Memory: &Memory{TotalKB: 100, AvailableKB: 10, CachedKB: 101}},
		"memory swap":      {Memory: &Memory{TotalKB: 100, AvailableKB: 10, SwapTotalKB: 10, SwapFreeKB: 11}},
		"disk mount":       {Disks: []Disk{{TotalKB: 100, AvailKB: 10}}},
		"disk avail":       {Disks: []Disk{{Mount: "/data", TotalKB: 100, AvailKB: 101}}},
		"disk used":        {Disks: []Disk{{Mount: "/data", TotalKB: 100, UsedKB: 101, AvailKB: 10}}},
		"audio volume":     {Audio: &Audio{Volume: 21, VolumeMax: 20}},
		"player volume":    {Audio: &Audio{Volume: 10, VolumeMax: 20, PlayerVolume: intPtr(101)}},
		"music source":     {Music: &Music{Source: "ytm", State: "playing"}},
		"music state":      {Music: &Music{Source: "spotify", State: "stopped"}},
		"music cover":      {Music: &Music{Source: "spotify", State: "playing", Cover: "http://example.com/cover.jpg"}},
		"music title long": {Music: &Music{Source: "spotify", State: "playing", Title: string(make([]rune, 501))}},
		"service no name":  {Services: []Service{{Label: "x"}}},
		"service rss":      {Services: []Service{{Name: "x", RSSKB: int64Ptr(-1)}}},
		"process rss":      {Processes: []Process{{Name: "x", RSSKB: -1}}},
		"negative uptime":  {UptimeSec: int64Ptr(-1)},
		"negative load":    {Load1: floatPtr(-0.1)},
		"rssi":             {Network: &Network{RSSIDBM: intPtr(5)}},
	}
	for name, snap := range cases {
		if err := snap.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}

func intPtr(v int) *int           { return &v }
func int64Ptr(v int64) *int64     { return &v }
func floatPtr(v float64) *float64 { return &v }
