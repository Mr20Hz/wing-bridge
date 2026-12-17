package main

import (
	"reflect"
	"testing"
	"time"
)

type playbackWrite struct {
	path, text string
	number     float64
}

func playbackTestPlayer(now time.Time, state string) (*playback, *[]playbackWrite) {
	base := recorderBase(2)
	writes := []playbackWrite{}
	p := &playback{
		base: base, want: -1, opening: -1,
		cache: map[string]Value{
			"/cards/$type":             {Text: "WLIVE", At: now},
			base + "/$stat/sdstate":    {Text: "READY", At: now},
			base + "/$stat/state":      {Text: state, At: now},
			base + "/$stat/sessionpos": {Numeric: true, N: 1, At: now},
			base + "/$stat/sessions":   {Numeric: true, N: 3, At: now},
		},
		query: func(string) {},
		send: func(data []byte) bool {
			path, value := decode(data)
			writes = append(writes, playbackWrite{path, value.Text, value.N})
			return true
		},
	}
	return p, &writes
}

func TestPlaybackWaitsForSelectedSession(t *testing.T) {
	now := time.Now()
	p, writes := playbackTestPlayer(now, "STOP")
	p.catalog = now
	p.cache[p.base+"/$stat"] = Value{Text: "  $snamelist  Take One, Take Two, Take Three  r/o string", At: now}
	p.browse(1, now)
	p.tick(now)
	p.browse(1, now.Add(time.Millisecond))
	p.play(now.Add(time.Millisecond))
	p.tick(now.Add(time.Millisecond))
	if len(*writes) != 1 || (*writes)[0] != (playbackWrite{p.base + "/$ctl/opensession", "", 2}) {
		t.Fatalf("first request: %v", *writes)
	}
	snapshot := p.snapshot(now.Add(time.Millisecond))
	if snapshot.Selected != 2 || !reflect.DeepEqual(snapshot.Sessions, []string{"Take One", "Take Two", "Take Three"}) {
		t.Fatalf("overlay: %+v", snapshot)
	}
	p.cache[p.base+"/$stat/sessionpos"] = Value{Numeric: true, N: 2, At: now.Add(2 * time.Millisecond)}
	p.tick(now.Add(2 * time.Millisecond))
	if len(*writes) != 2 || (*writes)[1] != (playbackWrite{p.base + "/$ctl/opensession", "", 3}) {
		t.Fatalf("second request: %v", *writes)
	}
	p.cache[p.base+"/$stat/sessionpos"] = Value{Numeric: true, N: 3, At: now.Add(3 * time.Millisecond)}
	p.tick(now.Add(3 * time.Millisecond))
	if len(*writes) != 3 || (*writes)[2] != (playbackWrite{globalInputPath, "", 1}) {
		t.Fatalf("ALT must precede playback: %v", *writes)
	}
	p.cache[globalInputPath] = Value{Numeric: true, N: 1, At: now.Add(4 * time.Millisecond)}
	p.tick(now.Add(4 * time.Millisecond))
	if len(*writes) != 4 || (*writes)[3] != (playbackWrite{p.base + "/$ctl/control", "PLAY", 0}) {
		t.Fatalf("play request: %v", *writes)
	}
	if !p.stop(now.Add(5*time.Millisecond)) || len(*writes) != 6 ||
		(*writes)[4].text != "STOP" || (*writes)[5] != (playbackWrite{globalInputPath, "", 0}) {
		t.Fatalf("stop and restore MAIN: %v", *writes)
	}
}

func TestPlaybackSeek(t *testing.T) {
	now := time.Now()
	p, writes := playbackTestPlayer(now, "PLAY")
	p.catalog = now
	p.cache[p.base+"/$stat/etime"] = Value{Numeric: true, N: 1500, At: now}
	p.cache[p.base+"/$stat/sessionlen"] = Value{Numeric: true, N: 4000, At: now}
	p.jog(0x43, now)
	p.tick(now)
	p.jog(0x05, now.Add(100*time.Millisecond))
	p.tick(now.Add(100 * time.Millisecond))
	if len(*writes) != 2 {
		t.Fatalf("seek reused old time: %v", *writes)
	}
	p.cache[p.base+"/$stat/etime"] = Value{Numeric: true, N: 50, At: now.Add(150 * time.Millisecond)}
	p.tick(now.Add(150 * time.Millisecond))
	want := []playbackWrite{
		{p.base + "/$ctl/stime", "", 0},
		{p.base + "/$ctl/gotomarker", "", 101},
		{p.base + "/$ctl/stime", "", 4000},
		{p.base + "/$ctl/gotomarker", "", 101},
	}
	if !reflect.DeepEqual(*writes, want) {
		t.Fatalf("seek requests: %v", *writes)
	}
}

func TestPlaybackDoesNotWriteWhileRecordingOrReadOnly(t *testing.T) {
	now := time.Now()
	for _, state := range []string{"REC", "STOP", "PLAY"} {
		p, writes := playbackTestPlayer(now, state)
		p.readOnly = state != "REC"
		p.catalog = now
		p.browse(1, now)
		p.play(now)
		p.jog(1, now)
		p.tick(now)
		if p.stop(now) || len(*writes) != 0 {
			t.Fatalf("unexpected writes for %s: %v", state, *writes)
		}
	}
}

func TestPlaybackCatalogAndDisplay(t *testing.T) {
	now := time.Now()
	p, _ := playbackTestPlayer(now, "STOP")
	p.catalog = now
	path := p.base + "/$stat/snamelist"
	data := append(oscstr(path), oscstr(",sss")...)
	for _, name := range []string{"Take A, B", "", "Third"} {
		data = append(data, oscstr(name)...)
	}
	decodedPath, names := decode(data)
	if decodedPath != path {
		t.Fatal(decodedPath)
	}
	p.cache[path] = names
	p.cache[p.base+"/$stat/sessionlist"] = Value{Text: "2026-12-10 18:00:00, 2026-12-11 19:42:08, 2026-12-12 20:10:00,", At: now}
	want := []recordingSession{{"Take A, B", "2026-12-10 18:00:00"}, {"", "2026-12-11 19:42:08"}, {"Third", "2026-12-12 20:10:00"}}
	if got := p.sessions(now); !reflect.DeepEqual(got, want) {
		t.Fatalf("sessions: %q", got)
	}
	digits := [10]byte{20, 1, 11, 5, ' ', 1, ' ', ' ', 2, ' '}
	if got := p.display(now); got != digits {
		t.Fatalf("display: %v", got)
	}
}

func TestNowPlayingUsesActiveSessionAndFreshTimes(t *testing.T) {
	now := time.Now()
	p, _ := playbackTestPlayer(now, "PLAY")
	p.cache[p.base+"/$stat/snamelist"] = Value{Text: "First Take, Second Take, Third Take", At: now}
	p.cache[p.base+"/$stat/sessionpos"] = Value{Numeric: true, N: 2, At: now}
	p.cache[p.base+"/$stat/etime"] = Value{Numeric: true, N: 62000, At: now}
	p.cache[p.base+"/$stat/sessionlen"] = Value{Numeric: true, N: 3723000, At: now}
	p.want, p.overlay = 2, now.Add(time.Second)
	p.cache[p.base+"/$stat/sessionlist"] = Value{Text: "2026-12-10 18:00:00, 2026-12-11 19:42:08, 2026-12-12 20:10:00", At: now}
	if got := p.snapshot(now); got.RecordedAt[got.Selected] != "2026-12-12 20:10:00" {
		t.Fatalf("selected recording timestamp: %+v", got)
	}
	want := playbackStatus{Name: "Second Take", Elapsed: "00:01:02", Duration: "01:02:03", RecordedAt: "2026-12-11 19:42:08"}
	if got := p.nowPlaying(now); got == nil || *got != want {
		t.Fatalf("now playing: %+v", got)
	}
	p.cache[p.base+"/$stat/etime"] = Value{Numeric: true, N: 62000, At: now.Add(-3 * time.Second)}
	want.Elapsed = "--:--:--"
	if got := p.nowPlaying(now); got == nil || *got != want {
		t.Fatalf("stale playback position: %+v", got)
	}
	p.cache[p.base+"/$stat/state"] = Value{Text: "STOP", At: now}
	if got := p.nowPlaying(now); got != nil {
		t.Fatalf("playback has stopped: %+v", got)
	}
}

func TestPlaybackRestoresMainWithoutAltAcknowledgement(t *testing.T) {
	now := time.Now()
	p, writes := playbackTestPlayer(now, "STOP")
	p.catalog = now.Add(time.Second)
	p.play(now)
	p.tick(now)
	p.tick(now.Add(time.Second))
	want := []playbackWrite{{globalInputPath, "", 1}, {globalInputPath, "", 0}}
	if !reflect.DeepEqual(*writes, want) {
		t.Fatalf("unconfirmed ALT: got %v, want %v", *writes, want)
	}
}

func TestPlaybackRestoresMainAtEnd(t *testing.T) {
	now := time.Now()
	p, writes := playbackTestPlayer(now, "STOP")
	p.catalog = now
	p.play(now)
	p.tick(now)
	p.cache[globalInputPath] = Value{Numeric: true, N: 1, At: now.Add(time.Millisecond)}
	p.tick(now.Add(time.Millisecond))
	p.cache[p.base+"/$stat/state"] = Value{Text: "PLAY", At: now.Add(2 * time.Millisecond)}
	p.tick(now.Add(2 * time.Millisecond))
	p.cache[p.base+"/$stat/state"] = Value{Text: "STOP", At: now.Add(3 * time.Millisecond)}
	p.tick(now.Add(3 * time.Millisecond))
	want := []playbackWrite{
		{globalInputPath, "", 1},
		{p.base + "/$ctl/control", "PLAY", 0},
		{globalInputPath, "", 0},
	}
	if !reflect.DeepEqual(*writes, want) {
		t.Fatalf("natural end: got %v, want %v", *writes, want)
	}
}

func TestPlaybackTimestampNodeFallback(t *testing.T) {
	now := time.Now()
	p, _ := playbackTestPlayer(now, "STOP")
	p.overlay = now.Add(time.Second)
	p.cache[p.base+"/$stat/snamelist"] = Value{Text: "First, Second, Third"}
	// The scalar response lacks the complete list. The node wraps the list
	// and includes an unrelated timestamp in a different status field.
	p.cache[p.base+"/$stat/sessionlist"] = Value{Text: "2026-12-10 18:00:00"}
	path, node := decode(stringPacket(p.base+"/$stat",
		"$sessionlist  2026-12-10 18:00:00,\n"+
			"  2026-12-11\t19:42:08, 2026-12-12 20:10:00, r/o string\n"+
			"$markerlist  2026-12-14 08:00:00 r/o string"))
	p.cache[path] = node
	got := p.snapshot(now)
	want := []string{"2026-12-10 18:00:00", "2026-12-11 19:42:08", "2026-12-12 20:10:00"}
	if !reflect.DeepEqual(got.RecordedAt, want) || !reflect.DeepEqual(got.Sessions, []string{"First", "Second", "Third"}) {
		t.Fatalf("recording overlay: %+v", got)
	}
	delete(p.cache, path)
	if got := p.snapshot(now); !reflect.DeepEqual(got.RecordedAt, []string{"", "", ""}) {
		t.Fatalf("partial reply misassigned timestamp: %+v", got)
	}
}

func TestPlaybackSessionNumbersMatchWing(t *testing.T) {
	now := time.Now()
	p, _ := playbackTestPlayer(now, "STOP")
	p.overlay = now.Add(time.Second)
	p.cache[p.base+"/$stat/sessions"] = Value{Numeric: true, N: 14, At: now}

	frame := p.snapshot(now)
	if frame.Selected != 0 || frame.Sessions[0] != "Session 14" || frame.Sessions[13] != "Session 1" {
		t.Fatalf("newest first with WING numbering: %+v", frame)
	}

	p.cache[p.base+"/$stat/state"] = Value{Text: "PLAY", At: now}
	p.cache[p.base+"/$stat/sessionpos"] = Value{Numeric: true, N: 14, At: now}
	if got := p.nowPlaying(now); got == nil || got.Name != "Session 1" {
		t.Fatalf("oldest session now playing: %+v", got)
	}
}

func TestPlaybackCanOpenFirstRow(t *testing.T) {
	now := time.Now()
	p, writes := playbackTestPlayer(now, "STOP")
	p.catalog = now
	path := p.base + "/$stat/sessionpos"
	p.cache[path] = Value{Numeric: true, N: 2, At: now}
	p.browse(-1, now)
	p.tick(now)
	want := []playbackWrite{{p.base + "/$ctl/opensession", "", 1}}
	if !reflect.DeepEqual(*writes, want) {
		t.Fatalf("opening first row: got %v, want %v", *writes, want)
	}
	for _, elapsed := range []time.Duration{time.Millisecond, 2 * time.Second} {
		replyTime := now.Add(elapsed)
		for key, value := range p.cache {
			value.At = replyTime
			p.cache[key] = value
		}
		p.cache[path] = Value{Numeric: true, N: 1, At: replyTime}
		p.tick(replyTime)
		if frame := p.snapshot(replyTime); frame == nil || frame.Selected != 0 {
			t.Fatalf("first row after confirmation: %+v", frame)
		}
	}
	p.cache[path] = Value{Numeric: true, N: 0, At: now}
	if got := p.sessionIndex(3, now); got != -1 {
		t.Fatalf("zero position mapped to row %d", got)
	}
}
