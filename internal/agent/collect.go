// Package agent collects Station Mini 2 telemetry from procfs/sysfs and sends it to the panel.
package agent

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"station-mini2-panel/internal/telemetry"
)

const (
	quasarDir   = "/system/vendor/quasar"
	quasarData  = "/data/quasar/data"
	soloistRun  = "/tmp/soloist-run"
	defaultName = "Станция Мини 2"
	defaultMod  = "yandexmini_2"
	wpaCtrlSock = "/var/run/wpa_supplicant/wlan0"
)

// Collect reads the current state of the station. Every section is best-effort:
// a missing file simply omits that field instead of failing the whole snapshot.
func Collect(now time.Time) telemetry.Snapshot {
	procs := readProcesses()
	snap := telemetry.Snapshot{
		Version:   1,
		TS:        now.UnixMilli(),
		UptimeSec: readUptime(),
		Memory:    readMemory(),
		Disks:     readDisks(),
		TempC:     readTemp(),
		Audio:     readAudio(),
		Music:     readMusic(),
		Network:   readNetwork(),
		Processes: topProcesses(procs, 8),
		Services:  buildServices(procs),
	}
	snap.Load1, snap.Load5, snap.Load15 = readLoad()
	snap.Device = readDevice()
	return snap
}

func readDevice() telemetry.Device {
	d := telemetry.Device{
		Name:  defaultName,
		Model: defaultMod,
	}
	if b, err := os.ReadFile(filepath.Join(quasarDir, "version_full")); err == nil {
		d.Firmware = strings.TrimSpace(string(b))
	}
	if ip := firstIPv4(); ip != "" {
		d.IP = ip
	}
	if mac := readMAC(); mac != "" {
		d.MAC = mac
	}
	return d
}

func firstIPv4() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip4 := ipnet.IP.To4()
		if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
			continue
		}
		return ip4.String()
	}
	return ""
}

func readMAC() string {
	if b, err := os.ReadFile("/sys/class/net/wlan0/address"); err == nil {
		if s := strings.TrimSpace(string(b)); s != "" {
			return s
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback == 0 && len(iface.HardwareAddr) > 0 {
			return iface.HardwareAddr.String()
		}
	}
	return ""
}

func readUptime() *int64 {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(b))
	if len(fields) == 0 {
		return nil
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || v < 0 {
		return nil
	}
	sec := int64(v)
	return &sec
}

func readLoad() (*float64, *float64, *float64) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return nil, nil, nil
	}
	fields := strings.Fields(string(b))
	if len(fields) < 3 {
		return nil, nil, nil
	}
	vals := make([]*float64, 3)
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseFloat(fields[i], 64)
		if err != nil || v < 0 {
			return nil, nil, nil
		}
		vals[i] = &v
	}
	return vals[0], vals[1], vals[2]
}

func parseMeminfo(data string) *telemetry.Memory {
	vals := map[string]int64{}
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		vals[parts[0]] = v
	}
	total, ok := vals["MemTotal"]
	if !ok || total <= 0 {
		return nil
	}
	avail, ok := vals["MemAvailable"]
	if !ok {
		avail = vals["MemFree"] + vals["Buffers"] + vals["Cached"]
	}
	if avail < 0 {
		avail = 0
	}
	if avail > total {
		avail = total
	}
	return &telemetry.Memory{
		TotalKB:     total,
		AvailableKB: avail,
		FreeKB:      vals["MemFree"],
		CachedKB:    vals["Cached"],
		BuffersKB:   vals["Buffers"],
		SwapTotalKB: vals["SwapTotal"],
		SwapFreeKB:  vals["SwapFree"],
	}
}

func readMemory() *telemetry.Memory {
	b, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return nil
	}
	return parseMeminfo(string(b))
}

func readTemp() *float64 {
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	var fallback string
	for _, zone := range zones {
		typeBytes, err := os.ReadFile(filepath.Join(zone, "type"))
		if err == nil && strings.Contains(strings.ToLower(strings.TrimSpace(string(typeBytes))), "soc") {
			fallback = zone
			break
		}
		if fallback == "" {
			fallback = zone
		}
	}
	if fallback == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(fallback, "temp"))
	if err != nil {
		return nil
	}
	milli, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64)
	if err != nil {
		return nil
	}
	c := milli / 1000
	if c < -50 || c > 150 {
		return nil
	}
	c = math.Round(c*10) / 10
	return &c
}

func readAudio() *telemetry.Audio {
	raw, err := os.ReadFile(filepath.Join(quasarData, "last_vendor_volume"))
	if err != nil {
		return nil
	}
	volume, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil
	}
	const volumeMax = 20
	if volume < 0 {
		volume = 0
	}
	if volume > volumeMax {
		volume = volumeMax
	}
	audio := &telemetry.Audio{Volume: volume, VolumeMax: volumeMax}
	if b, err := os.ReadFile(filepath.Join(quasarData, "is_speaker_muted")); err == nil {
		audio.Muted = strings.TrimSpace(string(b)) == "1"
	}
	if b, err := os.ReadFile(filepath.Join(soloistRun, "state")); err == nil {
		audio.Player = "spotify"
		audio.State = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(soloistRun, "soloist-volume")); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v >= 0 && v <= 100 {
			audio.PlayerVolume = &v
		}
	}
	return audio
}

func parseWireless(data string) *int {
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, ":") || strings.HasPrefix(line, "Inter-") || strings.HasPrefix(line, " face") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		level, err := strconv.ParseFloat(strings.TrimSuffix(fields[3], "."), 64)
		if err != nil || level >= 0 || level < -120 {
			continue
		}
		v := int(math.Round(level))
		return &v
	}
	return nil
}

func readNetwork() *telemetry.Network {
	netw := &telemetry.Network{}
	if b, err := os.ReadFile("/proc/net/wireless"); err == nil {
		netw.RSSIDBM = parseWireless(string(b))
	}
	if ssid := readSSID(); ssid != "" {
		netw.SSID = ssid
	}
	if netw.RSSIDBM == nil && netw.SSID == "" {
		return nil
	}
	return netw
}

var (
	ssidMu      sync.Mutex
	ssidCached  string
	ssidChecked time.Time
)

// readSSID asks wpa_supplicant over its control socket and caches the answer
// briefly so frequent polling does not open a socket every time.
func readSSID() string {
	ssidMu.Lock()
	defer ssidMu.Unlock()
	if time.Since(ssidChecked) < 30*time.Second {
		return ssidCached
	}
	ssidChecked = time.Now()
	ssidCached = fetchSSID()
	return ssidCached
}

func fetchSSID() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	// wpa_supplicant's control socket is SOCK_DGRAM and replies to the sender
	// address, so the client must bind its own abstract unix socket first.
	conn, err := net.DialUnix("unixgram",
		&net.UnixAddr{Name: fmt.Sprintf("@station-mini2-agent-%d", os.Getpid()), Net: "unixgram"},
		&net.UnixAddr{Name: wpaCtrlSock, Net: "unixgram"})
	if err != nil {
		return ""
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(500 * time.Millisecond))
	if _, err := io.WriteString(conn, "STATUS\n"); err != nil {
		return ""
	}
	return parseSSID(conn)
}

func parseSSID(r io.Reader) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line == "FAIL" {
			break
		}
		if v, ok := strings.CutPrefix(line, "ssid="); ok {
			return v
		}
	}
	return ""
}

type procInfo struct {
	comm    string
	rssKB   int64
	display string
}

func readProcesses() []procInfo {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	out := make([]procInfo, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid := e.Name()
		if _, err := strconv.Atoi(pid); err != nil {
			continue
		}
		status, err := os.ReadFile(filepath.Join("/proc", pid, "status"))
		if err != nil {
			continue
		}
		comm, rss := parseStatus(string(status))
		if comm == "" || rss <= 0 {
			continue
		}
		cmdRaw, _ := os.ReadFile(filepath.Join("/proc", pid, "cmdline"))
		cmdline := strings.TrimSpace(strings.ReplaceAll(string(cmdRaw), "\x00", " "))
		out = append(out, procInfo{
			comm:    comm,
			rssKB:   rss,
			display: displayName(comm, cmdline),
		})
	}
	return out
}

func parseStatus(data string) (comm string, rssKB int64) {
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "Name:"):
			comm = strings.TrimSpace(strings.TrimPrefix(line, "Name:"))
		case strings.HasPrefix(line, "VmRSS:"):
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				rssKB, _ = strconv.ParseInt(fields[1], 10, 64)
			}
		}
	}
	return comm, rssKB
}

func displayName(comm, cmdline string) string {
	switch {
	case comm == "maind":
		for _, arg := range strings.Fields(cmdline) {
			if strings.HasPrefix(arg, "--") {
				return "maind · " + strings.TrimPrefix(arg, "--")
			}
		}
		return "maind"
	case strings.HasPrefix(comm, "ld-linux"):
		switch {
		case strings.Contains(cmdline, "/bin/soloist"):
			return "soloist"
		case strings.Contains(cmdline, "/bin/pulseaudio"):
			return "pulseaudio"
		case strings.Contains(cmdline, "/bin/pactl"):
			return "pactl"
		}
	case strings.Contains(cmdline, "soloist-svc.sh"):
		return "soloist-svc"
	case comm == "station-mini2-a":
		return "station-mini2-agent"
	}
	return comm
}

func topProcesses(procs []procInfo, n int) []telemetry.Process {
	sorted := append([]procInfo(nil), procs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].rssKB > sorted[j].rssKB })
	if len(sorted) > n {
		sorted = sorted[:n]
	}
	out := make([]telemetry.Process, 0, len(sorted))
	for _, p := range sorted {
		out = append(out, telemetry.Process{Name: p.display, RSSKB: p.rssKB})
	}
	return out
}

type serviceSpec struct {
	name             string
	label            string
	match            func(procInfo) bool
	hideWhenInactive bool
}

var serviceSpecs = []serviceSpec{
	{name: "quasar-bridge", label: "Quasar Bridge", match: func(p procInfo) bool { return p.comm == "quasar-bridge" }, hideWhenInactive: true},
	{name: "soloist", label: "Soloist", match: func(p procInfo) bool { return p.display == "soloist" }},
	{name: "spotify-mini2", label: "spotify-mini2", match: func(p procInfo) bool { return p.comm == "spotify-mini2" }},
	{name: "maind", label: "Алиса (maind)", match: func(p procInfo) bool { return p.comm == "maind" }},
	{name: "dropbear", label: "Dropbear SSH", match: func(p procInfo) bool { return p.comm == "dropbear" }},
	{name: "adb", label: "ADB", match: func(p procInfo) bool { return p.comm == "adbd" }},
}

func buildServices(procs []procInfo) []telemetry.Service {
	out := make([]telemetry.Service, 0, len(serviceSpecs))
	for _, spec := range serviceSpecs {
		var rss int64
		found := false
		for _, p := range procs {
			if spec.match(p) {
				found = true
				rss += p.rssKB
			}
		}
		if !found && spec.hideWhenInactive {
			continue
		}
		svc := telemetry.Service{Name: spec.name, Label: spec.label, Active: found}
		if found {
			svc.RSSKB = &rss
		}
		out = append(out, svc)
	}
	return out
}
