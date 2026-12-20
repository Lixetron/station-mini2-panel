//go:build !linux

package agent

import "station-mini2-panel/internal/telemetry"

// readDisks is a stub for developing/testing on non-Linux machines.
func readDisks() []telemetry.Disk { return nil }
