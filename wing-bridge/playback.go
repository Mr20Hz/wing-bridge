package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	transportPrevious = 0x5b
	transportNext     = 0x5c
	transportStop     = 0x5d
	transportPlay     = 0x5e
	transportRecord   = 0x5f
	transportWheel    = 0x3c
)

type playbackOverlay struct {
	Sessions   []string
	RecordedAt []string `json:",omitempty"`
	Selected   int
	Status     string
}

type playbackStatus struct {
	Name, Elapsed, Duration string
	RecordedAt              string `json:",omitempty"`
}

const globalInputPath = "/io/altsw"

type playback struct {
	base           string
	cache          map[string]Value
	query          func(string)
	send           func([]byte) bool
	readOnly       bool
	polled         time.Time
	catalog        time.Time
	overlay        time.Time
	browseDelta    int
	want           int
	opening        int
	openedAt       time.Time
	playQueued     bool
	playedAt       time.Time
	altRequestedAt time.Time
	playConfirmed  bool
	mainRetryAt    time.Time
	wheelDelta     int
	seekAt         time.Time
}

func (p *playback) status(key string) Value { return p.cache[p.base+"/$stat/"+key] }

func (p *playback) ready(now time.Time) bool {
	card, sd := p.cache["/cards/$type"], p.status("sdstate")
	return textFresh(card, now) && card.Text == "WLIVE" &&
		textFresh(sd, now) && (sd.Text == "READY" || sd.Text == "PROTECT")
}

func (p *playback) state(now time.Time) string {
	state := p.status("state")
	if textFresh(state, now) {
		return state.Text
	}
	return ""
}

func (p *playback) index(key string, limit int, now time.Time) int {
	v := p.status(key)
	if !freshNumeric(v, now, now) || v.N < 0 || v.N > float64(limit) || v.N != float64(int(v.N)) {
		return -1
	}
	return int(v.N)
}

func (p *playback) cancel() {
	p.browseDelta, p.want, p.opening, p.wheelDelta = 0, -1, -1, 0
	p.playQueued = false
}

func (p *playback) browse(delta int, now time.Time) {
	p.overlay = now.Add(5 * time.Second)
	p.browseDelta = int(clamp(float64(p.browseDelta+delta), -100, 100))
}

func (p *playback) command(action string) bool {
	return p.send(stringPacket(p.base+"/$ctl/control", action))
}

func (p *playback) setGlobalInput(alt bool) bool {
	value := float64(0)
	if alt {
		value = 1
	}
	return p.send(packet(globalInputPath, &value, true))
}

func (p *playback) restoreMain(now time.Time) {
	if p.setGlobalInput(false) {
		p.altRequestedAt, p.playedAt, p.mainRetryAt = time.Time{}, time.Time{}, time.Time{}
		p.playConfirmed = false
	} else {
		p.mainRetryAt = now.Add(250 * time.Millisecond)
	}
}

func (p *playback) syncPlaybackInput(state string, now time.Time) {
	if !p.mainRetryAt.IsZero() {
		if !now.Before(p.mainRetryAt) && state != "" {
			p.restoreMain(now)
		}
		return
	}
	if p.altRequestedAt.IsZero() {
		return
	}
	if !p.playedAt.IsZero() {
		if state == "PLAY" && p.status("state").At.After(p.playedAt) {
			p.playConfirmed = true
		} else if (p.playConfirmed && (state == "STOP" || state == "REC")) ||
			(!p.playConfirmed && state != "" && now.Sub(p.playedAt) >= 2*time.Second) {
			p.restoreMain(now)
		}
		return
	}
	if !p.ready(now) || (state != "STOP" && state != "PPAUSE") ||
		now.Sub(p.altRequestedAt) >= time.Second {
		p.restoreMain(now)
		return
	}
	input := p.cache[globalInputPath]
	if freshNumeric(input, now, now) && input.N == 1 && input.At.After(p.altRequestedAt) {
		if p.command("PLAY") {
			p.playedAt = now
			p.overlay = time.Time{}
		} else {
			p.restoreMain(now)
		}
	}
}

func (p *playback) play(now time.Time) {
	if p.altRequestedAt.IsZero() && p.mainRetryAt.IsZero() && p.ready(now) && !p.readOnly && (p.state(now) == "STOP" || p.state(now) == "PPAUSE") {
		p.playQueued = true
		p.overlay = now.Add(5 * time.Second)
	}
}

func (p *playback) stop(now time.Time) bool {
	p.cancel()
	p.overlay = time.Time{}
	state := p.state(now)
	if p.readOnly || (state != "PLAY" && state != "PPAUSE" && p.altRequestedAt.IsZero()) {
		return false
	}
	card := p.cache["/cards/$type"]
	if textFresh(card, now) && card.Text == "WLIVE" {
		if state == "PLAY" || state == "PPAUSE" || (state == "STOP" && !p.playedAt.IsZero()) {
			p.command("STOP")
		}
		p.restoreMain(now)
	}
	return true
}

func (p *playback) jog(value int, now time.Time) {
	if p.readOnly || !p.ready(now) || p.state(now) != "PLAY" {
		return
	}
	delta := value & 63
	if value&64 != 0 {
		delta = -delta
	}
	p.wheelDelta = int(clamp(float64(p.wheelDelta+delta), -120, 120))
}

func (p *playback) tick(now time.Time) {
	state := p.state(now)
	p.syncPlaybackInput(state, now)
	if !p.ready(now) || state == "" || state == "REC" {
		p.cancel()
		if !p.catalog.IsZero() {
			delete(p.cache, p.base+"/$stat")
			delete(p.cache, p.base+"/$stat/sessionlist")
			delete(p.cache, p.base+"/$stat/snamelist")
			p.catalog = time.Time{}
		}
		return
	}
	if now.Sub(p.polled) >= 500*time.Millisecond {
		p.query(p.base + "/$stat/sessions")
		p.query(p.base + "/$stat/sessionpos")
		if state == "PLAY" {
			p.query(p.base + "/$stat/sessionlen")
		}
		p.polled = now
	}
	catalogAge := now.Sub(p.catalog)
	if (now.Before(p.overlay) && catalogAge >= time.Second) ||
		(state == "PLAY" && catalogAge >= 5*time.Second) {
		p.query(p.base + "/$stat/sessionlist")
		p.query(p.base + "/$stat/snamelist")
		p.send(stringPacket(p.base+"/$stat", "#"))
		p.catalog = now
	}
	if state == "PLAY" {
		p.browseDelta, p.want, p.opening = 0, -1, -1
		p.playQueued = false
		p.seek(now)
		return
	}
	p.wheelDelta = 0
	if !now.Before(p.overlay) {
		p.cancel()
		return
	}
	p.selectSession(state, now)
}

// WING-LIVE reports positions starting at 1. Zero means no open session.
func (p *playback) sessionIndex(count int, now time.Time) int {
	position := p.index("sessionpos", count, now)
	if position < 1 {
		return -1
	}
	return position - 1
}

func (p *playback) selectSession(state string, now time.Time) {
	count := p.index("sessions", 100, now)
	if count <= 0 {
		return
	}
	current := p.sessionIndex(count, now)
	// Wait for the console to acknowledge each open before opening another
	// session or honoring a Play press received during navigation.
	if p.opening >= 0 {
		if current == p.opening && p.status("sessionpos").At.After(p.openedAt) {
			p.opening = -1
			if p.want == current {
				p.want = -1
			}
		} else if now.Sub(p.openedAt) >= 1500*time.Millisecond {
			p.cancel()
			return
		}
	}
	if p.browseDelta != 0 && state == "STOP" {
		from := p.want
		if from < 0 {
			from = current
		}
		if from < 0 {
			from = -1
			if p.browseDelta < 0 {
				from = count
			}
		}
		p.want = int(clamp(float64(from+p.browseDelta), 0, float64(count-1)))
		if p.opening < 0 && p.want == current {
			p.want = -1
		}
		p.browseDelta = 0
	}
	if p.readOnly || p.opening >= 0 || !p.altRequestedAt.IsZero() {
		return
	}
	if p.want >= 0 && p.want != current && state == "STOP" {
		target := float64(p.want + 1)
		if p.want < count && p.send(packet(p.base+"/$ctl/opensession", &target, true)) {
			p.opening, p.openedAt = p.want, now
			p.query(p.base + "/$stat/sessionpos")
		} else {
			p.cancel()
		}
		return
	}
	if p.playQueued && current >= 0 && (p.want < 0 || p.want == current) {
		p.playQueued = false
		if p.setGlobalInput(true) {
			p.altRequestedAt = now
			p.query(globalInputPath)
		}
	}
}

func (p *playback) seek(now time.Time) {
	if p.readOnly || p.wheelDelta == 0 || now.Sub(p.seekAt) < 80*time.Millisecond {
		return
	}
	elapsed, length := p.status("etime"), p.status("sessionlen")
	if !freshNumeric(elapsed, now, now) || !elapsed.At.After(p.seekAt) ||
		!freshNumeric(length, now, now) || length.N <= 0 || length.N > 36000000 ||
		elapsed.N < 0 || elapsed.N > length.N {
		return
	}
	target := clamp(elapsed.N+float64(p.wheelDelta)*1000, 0, length.N)
	p.wheelDelta = 0
	if target == elapsed.N {
		return
	}
	p.seekAt = now
	if p.send(packet(p.base+"/$ctl/stime", &target, false)) {
		apply := float64(101)
		p.send(packet(p.base+"/$ctl/gotomarker", &apply, true))
		p.query(p.base + "/$stat/etime")
	}
}

type recordingSession struct {
	name, recordedAt string
}

func (s recordingSession) label(number int) string {
	if s.name != "" {
		return s.name
	}
	return fmt.Sprintf("Session %d", number)
}

func (p *playback) sessions(now time.Time) []recordingSession {
	count := p.index("sessions", 100, now)
	if count <= 0 {
		return nil
	}
	names := sessionNames(p.cache[p.base+"/$stat"].Text, "snamelist", count)
	if names == nil {
		names = splitSessionList(p.status("snamelist").Text, count)
	}
	dates := sessionTimestamps(p.status("sessionlist").Text, count)
	if dates == nil {
		dates = sessionTimestamps(sessionField(p.cache[p.base+"/$stat"].Text, "sessionlist"), count)
	}
	sessions := make([]recordingSession, count)
	for i := range sessions {
		if names != nil {
			sessions[i].name = names[i]
		}
		if dates != nil {
			sessions[i].recordedAt = dates[i]
		}
	}
	return sessions
}

func sessionNames(node, field string, count int) []string {
	return splitSessionList(sessionField(node, field), count)
}

// A '#' node description includes read-only values. List fields may span
// multiple lines, so consume the value through the next status field.
func sessionField(node, field string) string {
	var lines []string
	key := "$" + field
	for _, line := range strings.Split(node, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+" ") || strings.HasPrefix(line, key+"\t") {
			lines = append(lines, strings.TrimSpace(line[len(key):]))
			continue
		}
		if len(lines) > 0 {
			if strings.HasPrefix(line, "$") {
				break
			}
			lines = append(lines, line)
		}
	}
	value := strings.Join(lines, "\n")
	if end := strings.LastIndex(value, " r/o "); end >= 0 {
		return value[:end]
	}
	return value
}

const wingRecordingTimeLayout = "2006-01-02 15:04:05"

var wingRecordingTime = regexp.MustCompile(`\b[0-9]{4}-[0-9]{2}-[0-9]{2}[ \t\r\n]+[0-9]{2}:[0-9]{2}:[0-9]{2}\b`)

func sessionTimestamps(value string, count int) []string {
	// Read timestamps independently of display names and separators. Installations
	// can only pair an unindexed reply with the session list if the counts agree.
	stamps := wingRecordingTime.FindAllString(value, count+1)
	if len(stamps) != count {
		return nil
	}
	for i, stamp := range stamps {
		stamp = strings.Join(strings.Fields(stamp), " ")
		if _, err := time.Parse(wingRecordingTimeLayout, stamp); err != nil {
			stamp = ""
		}
		stamps[i] = stamp
	}
	return stamps
}

func splitSessionList(value string, count int) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	entries := []string{value}
	if count > 1 {
		separator := ","
		if strings.Count(value, "\n") == count-1 {
			separator = "\n"
		}
		entries = strings.Split(value, separator)
	}
	if len(entries) != count {
		return nil
	}
	for i := range entries {
		entries[i] = strings.Trim(strings.TrimSpace(entries[i]), "\"'")
	}
	return entries
}

func (p *playback) selected(count int, now time.Time) int {
	if p.want >= 0 && p.want < count && now.Before(p.overlay) {
		return p.want
	}
	return p.sessionIndex(count, now)
}

func (p *playback) snapshot(now time.Time) *playbackOverlay {
	if !now.Before(p.overlay) || p.state(now) == "REC" {
		return nil
	}
	frame := &playbackOverlay{Selected: -1}
	if p.ready(now) {
		sessions := p.sessions(now)
		for i, session := range sessions {
			// The WING lists newest first and labels that row with the
			// highest session number. Selection still uses OSC indices.
			frame.Sessions = append(frame.Sessions, session.label(len(sessions)-i))
			frame.RecordedAt = append(frame.RecordedAt, session.recordedAt)
		}
		frame.Selected = p.selected(len(sessions), now)
		switch p.index("sessions", 100, now) {
		case -1:
			frame.Status = "Loading recordings…"
		case 0:
			frame.Status = "No recordings"
		}
	} else {
		frame.Status = "SD card unavailable"
	}
	return frame
}

func (p *playback) nowPlaying(now time.Time) *playbackStatus {
	if p.state(now) != "PLAY" {
		return nil
	}
	status := &playbackStatus{
		Name:     "WING-LIVE",
		Elapsed:  playbackTime(p.status("etime"), now),
		Duration: playbackTime(p.status("sessionlen"), now),
	}
	sessions := p.sessions(now)
	// The browser cursor can be ahead of the console. Use the actual session.
	if current := p.sessionIndex(len(sessions), now); current >= 0 {
		status.Name = sessions[current].label(len(sessions) - current)
		status.RecordedAt = sessions[current].recordedAt
	}
	return status
}

func playbackTime(value Value, now time.Time) string {
	if !freshNumeric(value, now, now) || value.N < 0 || value.N > 36000000 {
		return "--:--:--"
	}
	seconds := int(value.N / 1000)
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}

func (p *playback) display(now time.Time) (digits [10]byte) {
	name := ""
	if p.ready(now) && !p.catalog.IsZero() {
		sessions := p.sessions(now)
		if i := p.selected(len(sessions), now); i >= 0 {
			session := sessions[i]
			name = session.label(len(sessions) - i)
			if session.name == "" && session.recordedAt != "" {
				name = session.recordedAt
			}
		}
	}
	for i := range digits {
		digits[i] = ' '
	}
	i := 0
	for _, c := range strings.ToUpper(name) {
		if i == len(digits) {
			break
		}
		switch {
		case c >= 'A' && c <= 'Z':
			digits[i] = byte(c) & 0x3f
		case c >= '0' && c <= '9', c == '-':
			digits[i] = byte(c)
		}
		i++
	}
	return digits
}
