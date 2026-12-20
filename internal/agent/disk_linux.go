//go:build linux

package agent

import (
	"syscall"

	"station-mini2-panel/internal/telemetry"
)

func readDisks() []telemetry.Disk {
	var out []telemetry.Disk
	for _, mount := range []string{"/data", "/tmp"} {
		var st syscall.Statfs_t
		if err := syscall.Statfs(mount, &st); err != nil {
			continue
		}
		bsize := uint64(st.Bsize)
		total := int64(st.Blocks * bsize / 1024)
		free := int64(st.Bfree * bsize / 1024)
		avail := int64(st.Bavail * bsize / 1024)
		if total <= 0 || avail < 0 || avail > total {
			continue
		}
		used := total - free
		if used < 0 || used > total {
			used = total - avail
		}
		out = append(out, telemetry.Disk{Mount: mount, TotalKB: total, UsedKB: used, AvailKB: avail})
	}
	return out
}
