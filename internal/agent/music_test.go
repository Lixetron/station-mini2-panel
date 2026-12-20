package agent

import (
	"sync/atomic"
	"testing"
	"time"

	"station-mini2-panel/internal/telemetry"
)

func TestParseSoloistTrack(t *testing.T) {
	log := `2026-12-20 19:28:20.218: playing spotify:track:2PhvbK8rXkFaggRMMbPjWQ "GODDESS" by "Written by Wolves" [2:23 / 4:18]
2026-12-20 19:28:51.812: playing spotify:track:5sGKghKnKrufLzx3fwTr0i "У батарей" by "nyan.mp3" [0:00 / 1:45]
2026-12-20 19:29:10.000: paused spotify:track:5JT1WtBwz2XlPzyMlzoeaN "если я буду в средневековье у меня будет огромный меч" by "nyan.mp3" [0:12 / 1:42]
`
	tr, ok := parseSoloistTrack(log)
	if !ok {
		t.Fatal("expected track")
	}
	if tr.state != "paused" || tr.kind != "track" || tr.id != "5JT1WtBwz2XlPzyMlzoeaN" || tr.title != "если я буду в средневековье у меня будет огромный меч" || tr.artist != "nyan.mp3" {
		t.Fatalf("unexpected track: %+v", tr)
	}
	if tr, ok := parseSoloistTrack(`2026-12-20 19:00:00.000: playing spotify:episode:abc123 "Show title" [0:01 / 10:00]`); !ok || tr.title != "Show title" || tr.artist != "" {
		t.Fatalf("episode without artist: %+v ok=%v", tr, ok)
	}
	if _, ok := parseSoloistTrack("no spotify line here"); ok {
		t.Fatal("expected no track")
	}
}

func TestParseMaindMusic(t *testing.T) {
	old := `[2056:2089] [2026-12-20 19:12:06.684] [media] [info] [media_stats.cpp:257] event=track_finished, payload={"id":"147329538","reason":"cancel"}`
	cur := `[2056:2089] [2026-12-20 19:29:37.795] [media] [info] [media_stats.cpp:190] event=track_start, payload={"id":"40053594","bitrate":192}
[2056:2089] [2026-12-20 19:30:34.426] [media] [info] [media_stats.cpp:257] event=track_finished, payload={"id":"40053594","reason":"cancel"}
[2056:2089] [2026-12-20 19:30:34.435] [media] [info] [media_stats.cpp:190] event=track_start, payload={"id":"132289952","bitrate":192}`
	ev, ok := parseMaindMusic(old, cur)
	if !ok || ev.kind != "start" || ev.id != "132289952" || ev.ts != "2026-12-20 19:30:34.435" {
		t.Fatalf("event = %+v ok=%v", ev, ok)
	}
	if ev, ok := parseMaindMusic(old, `[2056:2089] [2026-12-20 19:31:07.623] [media] [info] [media_stats.cpp:257] event=track_finished, payload={"id":"132289952","reason":"cancel"}`); !ok || ev.kind != "finished" || ev.id != "132289952" {
		t.Fatalf("finished event = %+v ok=%v", ev, ok)
	}
	if _, ok := parseMaindMusic("nothing", "here"); ok {
		t.Fatal("expected no event")
	}
}

func TestParseMediadStreamState(t *testing.T) {
	old := `[2242:7907] [2026-12-20 19:30:34.685] [media] [info] [gstreamer_audio_player2.cpp:1915] [audio stream=132289952 mark=1jJA6L] switchUserState from UNSET to PLAYING
[2242:7907] [2026-12-20 19:30:40.000] [media] [info] [gstreamer_audio_player2.cpp:1915] [audio stream=999 mark=x] switchUserState from PLAYING to PAUSED`
	cur := `[2242:7907] [2026-12-20 19:31:00.000] [media] [info] [gstreamer_audio_player2.cpp:1915] [audio stream=132289952 mark=1jJA6L] switchUserState from PLAYING to PAUSED`
	if got := parseMediadStreamState(old, cur, "132289952"); got != "PAUSED" {
		t.Fatalf("state = %q, want PAUSED", got)
	}
	if got := parseMediadStreamState(old, "", "132289952"); got != "PLAYING" {
		t.Fatalf("state = %q, want PLAYING", got)
	}
	if got := parseMediadStreamState("", "", "132289952"); got != "" {
		t.Fatalf("state = %q, want empty", got)
	}
}

func TestParseYandexTrack(t *testing.T) {
	body := `{"result":[{"id":"40053594","title":"Нероссия","artists":[{"id":1,"name":"Noize MC"},{"id":2,"name":"Влади"}],"albums":[{"title":"Неразбериха","coverUri":"avatars.yandex.net/get-music-content/8316823/f58c37c0.a.25433338-1/%%"}],"coverUri":"avatars.yandex.net/get-music-content/1/x/%%"}]}`
	m := parseYandexTrack([]byte(body))
	if m.title != "Нероссия" || m.artist != "Noize MC, Влади" || m.album != "Неразбериха" {
		t.Fatalf("meta = %+v", m)
	}
	if m.cover != "https://avatars.yandex.net/get-music-content/1/x/400x400" {
		t.Fatalf("cover = %q", m.cover)
	}
	if got := parseYandexTrack([]byte(`{"result":[]}`)); got != (musicMeta{}) {
		t.Fatalf("empty response = %+v", got)
	}
	if got := yandexCoverURL("javascript:alert(1)"); got != "" {
		t.Fatalf("bad cover = %q", got)
	}
}

func TestParseSpotifyOEmbed(t *testing.T) {
	body := []byte(`{"title":"GODDESS","thumbnail_url":"https://image-cdn-fa.spotifycdn.com/image/abc","width":300}`)
	if got := parseSpotifyOEmbed(body); got != "https://image-cdn-fa.spotifycdn.com/image/abc" {
		t.Fatalf("cover = %q", got)
	}
	if got := parseSpotifyOEmbed([]byte(`{"thumbnail_url":"http://insecure"}`)); got != "" {
		t.Fatalf("insecure cover = %q", got)
	}
}

func TestMetaCacheRefreshesInBackground(t *testing.T) {
	var c metaCache
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	fetch := func() musicMeta {
		calls.Add(1)
		close(started)
		<-release
		return musicMeta{cover: "https://example.com/cover.jpg"}
	}
	complete := func(m musicMeta) bool { return m.cover != "" }

	if got := c.get("track1", complete, fetch); got.cover != "" {
		t.Fatalf("first get should not block: %+v", got)
	}
	<-started
	if got := c.get("track1", complete, fetch); got.cover != "" {
		t.Fatalf("pending get should return cached empty: %+v", got)
	}
	close(release)
	deadline := time.Now().Add(time.Second)
	for {
		if got := c.get("track1", complete, fetch); got.cover != "" {
			if got.cover != "https://example.com/cover.jpg" {
				t.Fatalf("cover = %q", got.cover)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cache did not refresh")
		}
		time.Sleep(time.Millisecond)
	}
	if calls.Load() != 1 {
		t.Fatalf("fetch calls = %d, want 1", calls.Load())
	}
}

func TestStreamStateCacheKeepsLastKnown(t *testing.T) {
	var c streamStateCache
	if got := c.update("1", "PAUSED"); got != "PAUSED" {
		t.Fatalf("state = %q", got)
	}
	if got := c.update("1", ""); got != "PAUSED" {
		t.Fatalf("cached state = %q, want PAUSED", got)
	}
	if got := c.update("2", "NULL"); got != "NULL" {
		t.Fatalf("new stream state = %q", got)
	}
	if got := c.update("2", ""); got != "NULL" {
		t.Fatalf("cached new stream state = %q", got)
	}
}

func TestChooseMusic(t *testing.T) {
	spotifyPaused := &telemetry.Music{Source: "spotify", State: "paused"}
	spotifyPlaying := &telemetry.Music{Source: "spotify", State: "playing"}
	yandexPaused := &telemetry.Music{Source: "yandex", State: "paused"}
	yandexPlaying := &telemetry.Music{Source: "yandex", State: "playing"}

	if got := chooseMusic(spotifyPaused, yandexPlaying); got != yandexPlaying {
		t.Fatalf("playing Yandex should beat paused Spotify: %+v", got)
	}
	if got := chooseMusic(spotifyPlaying, yandexPlaying); got != spotifyPlaying {
		t.Fatalf("both playing: %+v", got)
	}
	if got := chooseMusic(spotifyPaused, yandexPaused); got != spotifyPaused {
		t.Fatalf("both paused: %+v", got)
	}
	if got := chooseMusic(nil, yandexPaused); got != yandexPaused {
		t.Fatalf("only paused Yandex: %+v", got)
	}
	if got := chooseMusic(nil, nil); got != nil {
		t.Fatalf("nothing playing: %+v", got)
	}
}
