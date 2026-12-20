package telemetry

import "testing"

func TestValidate(t *testing.T) {
	ok := Snapshot{
		Memory: &Memory{TotalKB: 243996, AvailableKB: 60536},
		Disks:  []Disk{{Mount: "/data", TotalKB: 89568, AvailKB: 18712}},
		Audio:  &Audio{Volume: 10, VolumeMax: 20},
	}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid snapshot rejected: %v", err)
	}

	cases := map[string]Snapshot{
		"memory total":      {Memory: &Memory{TotalKB: 0, AvailableKB: 0}},
		"memory available":  {Memory: &Memory{TotalKB: 100, AvailableKB: 101}},
		"disk mount":        {Disks: []Disk{{TotalKB: 100, AvailKB: 10}}},
		"disk avail":        {Disks: []Disk{{Mount: "/data", TotalKB: 100, AvailKB: 101}}},
		"audio volume":      {Audio: &Audio{Volume: 21, VolumeMax: 20}},
		"service no name":   {Services: []Service{{Label: "x"}}},
	}
	for name, snap := range cases {
		if err := snap.Validate(); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}
}
