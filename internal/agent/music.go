package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"station-mini2-panel/internal/telemetry"
)

const (
	soloistLogPath = "/tmp/soloist-run/soloist.log"
	maindLogPath   = "/data/quasar/daemons_logs/maind.log"
	mediadLogPath  = "/data/quasar/daemons_logs/mediad.log"
	maxMaindLog    = 256 << 10
	maxSoloistLog  = 64 << 10
	retryMetaAfter = 30 * time.Second
)

var musicHTTP = &http.Client{Timeout: 2 * time.Second}

// Soloist writes "playing spotify:track:<id> \"<title>\" by \"<artist>\" [m:ss / m:ss]"
// (and "paused ..." on pause) to its log.
var (
	soloistTrackRe      = regexp.MustCompile(`\b(playing|paused) spotify:(track|episode):([A-Za-z0-9]+) "(.+)" by "(.+)" \[`)
	soloistTrackSoloRe  = regexp.MustCompile(`\b(playing|paused) spotify:(track|episode):([A-Za-z0-9]+) "(.+)" \[`)
	maindEventRe        = regexp.MustCompile(`\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3})\].*event=track_(start|finished), payload=\{.*?"id":"(\d+)"`)
	mediadSwitchStateRe = regexp.MustCompile(`\[(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}\.\d{3})\].*\[audio stream=(\d+)[^\]]*\] switchUserState from \w+ to (\w+)`)
)

type soloistTrack struct {
	state, kind, id, title, artist string
}

type maindEvent struct {
	ts, kind, id string
}

type musicMeta struct {
	title, artist, album, cover string
}

type metaCache struct {
	mu      sync.Mutex
	id      string
	meta    musicMeta
	fetched time.Time
	ok      bool
	pending bool
}

var (
	yandexMetaCache  metaCache
	spotifyMetaCache metaCache
)

// get refreshes metadata in the background so the scoped HTTP request never
// delays a telemetry poll; callers get the cached value until it completes.
func (c *metaCache) get(id string, complete func(musicMeta) bool, fetch func() musicMeta) musicMeta {
	c.mu.Lock()
	if c.id != id {
		c.id = id
		c.meta = musicMeta{}
		c.fetched = time.Time{}
		c.ok = false
		c.pending = false
	}
	if c.ok || c.pending || (!c.fetched.IsZero() && time.Since(c.fetched) < retryMetaAfter) {
		m := c.meta
		c.mu.Unlock()
		return m
	}
	c.pending = true
	c.mu.Unlock()

	go func() {
		m := fetch()
		c.mu.Lock()
		if c.id == id {
			c.meta = m
			c.fetched = time.Now()
			c.ok = complete(m)
			c.pending = false
		}
		c.mu.Unlock()
	}()
	return musicMeta{}
}

type streamStateCache struct {
	mu    sync.Mutex
	id    string
	state string
}

var mediadStreamState streamStateCache

func (c *streamStateCache) update(id, state string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id != id {
		c.id, c.state = id, state
	} else if state != "" {
		c.state = state
	}
	return c.state
}

func readTail(path string, max int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	off := int64(0)
	if st.Size() > max {
		off = st.Size() - max
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(f, max))
	if err != nil {
		return ""
	}
	if off > 0 {
		if i := strings.IndexByte(string(b), '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	return string(b)
}

func parseSoloistTrack(logText string) (soloistTrack, bool) {
	lines := strings.Split(logText, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if !strings.Contains(line, "spotify:") {
			continue
		}
		if m := soloistTrackRe.FindStringSubmatch(line); m != nil {
			return soloistTrack{state: m[1], kind: m[2], id: m[3], title: m[4], artist: m[5]}, true
		}
		if m := soloistTrackSoloRe.FindStringSubmatch(line); m != nil {
			return soloistTrack{state: m[1], kind: m[2], id: m[3], title: m[4]}, true
		}
	}
	return soloistTrack{}, false
}

// parseMaindMusic keeps the latest Yandex track_start/track_finished event.
// shortcut: only maind.log(+.1) is scanned, so a track playing through two log rotations (~30 min) loses its start event.
func parseMaindMusic(maindOld, maindNew string) (maindEvent, bool) {
	var best maindEvent
	found := false
	for _, text := range []string{maindOld, maindNew} {
		for _, line := range strings.Split(text, "\n") {
			if !strings.Contains(line, "event=track_") {
				continue
			}
			m := maindEventRe.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			ev := maindEvent{ts: m[1], kind: m[2], id: m[3]}
			if !found || ev.ts >= best.ts {
				best, found = ev, true
			}
		}
	}
	return best, found
}

// parseMediadStreamState reports the latest GStreamer play state for one stream.
func parseMediadStreamState(mediadOld, mediadNew, id string) string {
	bestTS, state := "", ""
	for _, text := range []string{mediadOld, mediadNew} {
		for _, line := range strings.Split(text, "\n") {
			if !strings.Contains(line, "switchUserState") {
				continue
			}
			m := mediadSwitchStateRe.FindStringSubmatch(line)
			if m == nil || m[2] != id {
				continue
			}
			if m[1] >= bestTS {
				bestTS, state = m[1], m[3]
			}
		}
	}
	return state
}

func parseYandexTrack(body []byte) musicMeta {
	var r struct {
		Result []struct {
			Title   string `json:"title"`
			Artists []struct {
				Name string `json:"name"`
			} `json:"artists"`
			Albums []struct {
				Title    string `json:"title"`
				CoverURI string `json:"coverUri"`
				OGImage  string `json:"ogImage"`
			} `json:"albums"`
			CoverURI string `json:"coverUri"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &r); err != nil || len(r.Result) == 0 {
		return musicMeta{}
	}
	t := r.Result[0]
	var names []string
	for _, a := range t.Artists {
		if a.Name != "" {
			names = append(names, a.Name)
		}
	}
	m := musicMeta{title: strings.TrimSpace(t.Title), artist: strings.Join(names, ", "), cover: yandexCoverURL(t.CoverURI)}
	if len(t.Albums) > 0 {
		a := t.Albums[0]
		m.album = strings.TrimSpace(a.Title)
		if m.cover == "" {
			m.cover = yandexCoverURL(a.CoverURI)
		}
		if m.cover == "" {
			m.cover = yandexCoverURL(a.OGImage)
		}
	}
	return m
}

func yandexCoverURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "https://"), "http://")
	raw = "https://" + strings.ReplaceAll(raw, "%%", "400x400")
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return raw
}

func parseSpotifyOEmbed(body []byte) string {
	var r struct {
		ThumbnailURL string `json:"thumbnail_url"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return ""
	}
	u, err := url.Parse(r.ThumbnailURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return r.ThumbnailURL
}

func clipRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func clipCover(u string) string {
	if len(u) > 1024 {
		return ""
	}
	return u
}

func fetchYandexMeta(id string) musicMeta {
	resp, err := musicHTTP.Get("https://api.music.yandex.net/tracks/" + id)
	if err != nil {
		return musicMeta{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return musicMeta{}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return musicMeta{}
	}
	return parseYandexTrack(body)
}

func fetchSpotifyCover(kind, id string) musicMeta {
	u := "https://open.spotify.com/oembed?url=" + url.QueryEscape("https://open.spotify.com/"+kind+"/"+id)
	resp, err := musicHTTP.Get(u)
	if err != nil {
		return musicMeta{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return musicMeta{}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return musicMeta{}
	}
	return musicMeta{cover: parseSpotifyOEmbed(body)}
}

func readSpotifyMusic() *telemetry.Music {
	if _, err := os.Stat(filepath.Join(soloistRun, "suspended")); err == nil {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(soloistRun, "state"))
	if err != nil {
		return nil
	}
	state := strings.TrimSpace(string(raw))
	switch state {
	case "playing", "buffering":
		state = "playing"
	case "paused":
	default:
		return nil
	}
	tr, ok := parseSoloistTrack(readTail(soloistLogPath, maxSoloistLog))
	if !ok {
		// A rotated log may still hold the last track line while the new one catches up.
		tr, ok = parseSoloistTrack(readTail(soloistLogPath+".1", maxSoloistLog))
	}
	if !ok {
		return nil
	}
	meta := spotifyMetaCache.get(tr.kind+":"+tr.id, func(m musicMeta) bool { return m.cover != "" }, func() musicMeta {
		return fetchSpotifyCover(tr.kind, tr.id)
	})
	return &telemetry.Music{
		Source: "spotify",
		State:  state,
		Title:  clipRunes(tr.title, 500),
		Artist: clipRunes(tr.artist, 500),
		Cover:  clipCover(meta.cover),
	}
}

func readYandexMusic() *telemetry.Music {
	ev, ok := parseMaindMusic(readTail(maindLogPath+".1", maxMaindLog), readTail(maindLogPath, maxMaindLog))
	if !ok || ev.kind != "start" {
		return nil
	}
	state := mediadStreamState.update(ev.id, parseMediadStreamState(readTail(mediadLogPath+".1", maxMaindLog), readTail(mediadLogPath, maxMaindLog), ev.id))
	switch state {
	case "", "PLAYING":
		state = "playing"
	case "PAUSED":
		state = "paused"
	default:
		return nil
	}
	meta := yandexMetaCache.get(ev.id, func(m musicMeta) bool { return m.title != "" && m.cover != "" }, func() musicMeta {
		return fetchYandexMeta(ev.id)
	})
	return &telemetry.Music{
		Source: "yandex",
		State:  state,
		Title:  clipRunes(meta.title, 500),
		Artist: clipRunes(meta.artist, 500),
		Album:  clipRunes(meta.album, 500),
		Cover:  clipCover(meta.cover),
	}
}

func chooseMusic(spotify, yandex *telemetry.Music) *telemetry.Music {
	if spotify != nil && spotify.State == "playing" {
		return spotify
	}
	if yandex != nil && yandex.State == "playing" {
		return yandex
	}
	if spotify != nil {
		return spotify
	}
	return yandex
}

func readMusic() *telemetry.Music {
	return chooseMusic(readSpotifyMusic(), readYandexMusic())
}
