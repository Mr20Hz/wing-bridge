package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

type Param struct {
	Path           string
	Min, Max, Step float64
}
type Config struct {
	Wing, Extender, XTouch       string
	ReadOnly                     bool
	ManualMidiPaths              bool
	DebugGain                    bool
	EnableSatellite              bool
	RTAExternalSource            bool
	RecordingSDCard              int
	DisableMetering              bool
	DisableExtenderTouchFallback bool
	Layers                       [][]string
	Modes                        map[string][]Param
}

func oscstr(s string) []byte {
	b := append([]byte(s), 0)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}
func packet(p string, v *float64, integer bool) []byte {
	b := oscstr(p)
	if v == nil {
		return b
	}
	tag := ",f"
	n := math.Float32bits(float32(*v))
	if integer {
		tag = ",i"
		n = uint32(int32(*v))
	}
	b = append(b, oscstr(tag)...)
	return binary.BigEndian.AppendUint32(b, n)
}
func str(b []byte) (string, []byte) {
	for i, c := range b {
		if c == 0 {
			n := (i + 4) &^ 3
			if n > len(b) {
				break
			}
			return string(b[:i]), b[n:]
		}
	}
	return "", nil
}

type Value struct {
	Text    string
	N, Raw  float64
	Numeric bool
	At      time.Time
}

func decode(b []byte) (string, Value) {
	p, b := str(b)
	t, b := str(b)
	v := Value{At: time.Now()}
	// WING-LIVE may encode a catalog as several OSC strings.
	var list []string
	isSessionList := strings.HasPrefix(p, "/cards/wlive/") &&
		(strings.HasSuffix(p, "/$stat/sessionlist") || strings.HasSuffix(p, "/$stat/snamelist"))
	for _, c := range strings.TrimPrefix(t, ",") {
		switch c {
		case 's':
			v.Text, b = str(b)
			if isSessionList {
				if b == nil {
					return "", Value{}
				}
				list = append(list, v.Text)
			}
		case 'f', 'i':
			if len(b) < 4 {
				return "", Value{}
			}
			n := binary.BigEndian.Uint32(b)
			b = b[4:]
			x := float64(int32(n))
			if c == 'f' {
				x = float64(math.Float32frombits(n))
			}
			if v.Numeric == false {
				v.Raw = x
			}
			v.N = x
			v.Numeric = true
		default:
			return "", Value{}
		}
	}
	if len(list) > 1 {
		v.Text = strings.Join(list, "\n")
	}
	return p, v
}
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func freshNumeric(v Value, now, lastReply time.Time) bool {
	return v.Numeric && finite(v.N) && finite(v.Raw) && now.Sub(v.At) < 2*time.Second && now.Sub(lastReply) < 2*time.Second
}
func clamp(x, a, b float64) float64 { return math.Max(a, math.Min(b, x)) }

type Midi struct {
	f         *os.File
	offset    int
	mu        sync.Mutex
	sent      map[string]string
	pending   map[string]string
	wake      chan struct{}
	lastSysEx time.Time
	motors    [9]motorMark
}

func (m *Midi) send(key string, b ...byte) {
	m.mu.Lock()
	m.pending[key] = string(b)
	m.mu.Unlock()
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func priority(key string, data string) int {
	if strings.HasPrefix(key, "f") || key == "master" {
		return 0
	}
	if len(data) > 0 && data[0] == 0xf0 {
		return 2
	}
	return 1
}

// Only the writer goroutine accesses the physical output and sent cache.
func (m *Midi) writer() {
	for {
		m.mu.Lock()
		key, data, best := "", "", 3
		for k, v := range m.pending {
			if m.sent[k] == v {
				delete(m.pending, k)
				continue
			}
			p := priority(k, v)
			if p == 2 && time.Since(m.lastSysEx) < 20*time.Millisecond {
				continue
			}
			if p < best || (p == best && k < key) {
				key, data, best = k, v, p
			}
		}
		if key != "" {
			if len(data) == 3 && data[0] >= 0xe0 && data[0] <= 0xe8 {
				m.motors[data[0]-0xe0] = motorMark{time.Now(), int(data[1]) + 128*int(data[2])}
			}
			delete(m.pending, key)
		}
		waiting := len(m.pending) > 0
		m.mu.Unlock()
		if key == "" {
			if waiting {
				select {
				case <-m.wake:
				case <-time.After(20*time.Millisecond - time.Since(m.lastSysEx)):
				}
			} else {
				<-m.wake
			}
			continue
		}
		n, e := m.f.Write([]byte(data))
		if best == 2 {
			m.lastSysEx = time.Now()
		}
		if e != nil || n != len(data) {
			log.Fatalf("MIDI %s %s: wrote %d/%d: %v", m.f.Name(), key, n, len(data), e)
		}
		m.mu.Lock()
		m.sent[key] = data
		m.mu.Unlock()
	}
}

func (m *Midi) motorState(i int) motorMark { m.mu.Lock(); defer m.mu.Unlock(); return m.motors[i] }
func (m *Midi) manualFader(i int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprint("f", i)
	if i == 8 {
		key = "master"
	}
	delete(m.pending, key)
	delete(m.sent, key)
}

func (m *Midi) cancelFader(i int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprint("f", i)
	if i == 8 {
		key = "master"
	}
	delete(m.pending, key)
}

func lcdText(s string) string {
	var b []byte
	for _, r := range s {
		if len(b) == 7 {
			break
		}
		if r < 32 || r > 126 {
			r = '?'
		}
		b = append(b, byte(r))
	}
	for len(b) < 7 {
		b = append(b, ' ')
	}
	return string(b)
}
func (m *Midi) lcdRows(rows [2]string) {
	for row, text := range rows {
		x := []byte{0xf0, 0, 0, 0x66, 0x14, 0x12, byte(row * 56)}
		if m.offset == 0 {
			x[4] = 0x15
		}
		x = append(x, []byte(text)...)
		m.send(fmt.Sprintf("lcd%d", row), append(x, 0xf7)...)
	}
}

type Event struct {
	m *Midi
	b []byte
}

func (m *Midi) read(out chan<- Event) {
	var status byte
	var data []byte
	sysex := false
	buf := make([]byte, 128)
	for {
		n, e := m.f.Read(buf)
		if e != nil {
			log.Fatal(e)
		}
		for _, b := range buf[:n] {
			if b >= 0xf8 {
				continue
			}
			if b == 0xf0 {
				sysex = true
				status = 0
				continue
			}
			if b == 0xf7 {
				sysex = false
				continue
			}
			if sysex {
				continue
			}
			if b&128 != 0 {
				status = b
				data = nil
				continue
			}
			if status < 0x80 || status >= 0xf0 {
				continue
			}
			data = append(data, b)
			size := 2
			if status&0xe0 == 0xc0 {
				size = 1
			}
			if len(data) == size {
				out <- Event{m, append([]byte{status}, data...)}
				data = nil
			}
		}
	}
}
func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: wing-bridge config.json")
	}
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		log.Fatal(e)
	}
	var c Config
	if e = json.Unmarshal(b, &c); e != nil {
		log.Fatal(e)
	}
	if len(c.Layers) == 0 {
		log.Fatal("no layers")
	}
	addr, e := net.ResolveUDPAddr("udp", c.Wing)
	if e != nil {
		log.Fatal(e)
	}
	conn, e := net.DialUDP("udp", nil, addr)
	if e != nil {
		log.Fatal(e)
	}
	defer conn.Close()
	if !c.ManualMidiPaths {
		c.Extender, c.XTouch, e = midiDevices("/sys/class/sound", "/dev/snd")
		if e != nil {
			log.Fatal(e)
		}
	}
	if c.Extender == c.XTouch {
		log.Fatal("duplicate MIDI paths")
	}
	events := make(chan Event, 256)
	var ms []*Midi
	for i, p := range []string{c.Extender, c.XTouch} {
		f, e := os.OpenFile(p, os.O_RDWR, 0)
		if e != nil {
			log.Fatal(e)
		}
		m := &Midi{f: f, offset: i * 8, sent: map[string]string{}, pending: map[string]string{}, wake: make(chan struct{}, 1)}
		ms = append(ms, m)
		log.Printf("MIDI opened %s offset=%d", p, m.offset)
		go m.read(events)
		go m.writer()
	}
	log.Printf("WING bridge 0.12.4.1: target=%s readonly=%v", c.Wing, c.ReadOnly)
	for _, m := range ms {
		var rows [2]string
		for j := 0; j < 8; j++ {
			rows[0] += lcdText(fmt.Sprintf("CH %d", m.offset+j+1))
			rows[1] += lcdText("START")
		}
		m.lcdRows(rows)
	}
	log.Print("Startup display test: holding CH / START for 3 seconds")
	time.Sleep(3 * time.Second)
	for n := len(events); n > 0; n-- {
		<-events
	}
	type reply struct {
		p string
		v Value
	}
	rx := make(chan reply, 1024)
	go func() {
		b := make([]byte, 32768)
		for {
			n, e := conn.Read(b)
			if e != nil {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			p, v := decode(b[:n])
			if p != "" {
				rx <- reply{p, v}
			}
		}
	}()
	meter := &meters{values: map[string]meterSample{}}
	activeMeters := map[int]context.CancelFunc{}
	cache := map[string]Value{}
	layer, bank, bus := 0, 0, 1
	selection := selectionSync{}
	mode := "pan"
	recBase := recorderBase(c.RecordingSDCard)
	var lastRec time.Time
	var lastEQPress, lastDynPress time.Time
	flip := false
	previousMode := "pan"
	enterSend := func() {
		if mode == "send" {
			return
		}
		previousMode = mode
		mode = "send"
		if layer > 2 {
			layer, bank = 0, 0
		}
	}
	var blocked [17]bool
	var previousTargets [17]string
	touch := [17]bool{}
	var fallback [8]fallbackState
	for i := range fallback {
		fallback[i].reset(time.Now())
	}
	fallbackEnabled := !c.DisableExtenderTouchFallback
	resetControls := func() {

		for _, m := range ms {
			for j := 0; j < 8; j++ {
				m.cancelFader(j)
			}
			if m.offset == 8 {
				m.cancelFader(8)
			}
		}
	}
	last := [17]time.Time{}
	lastReply := time.Time{}
	started := time.Now()
	lastWrite := map[string]time.Time{}
	gains := map[string]*gainGesture{}
	trimMode := map[string]bool{}
	channel := func(i int) string {
		l := c.Layers[layer]
		j := bank + i
		if j < 0 || j >= len(l) {
			return ""
		}
		return l[j]
	}
	updateMeters := func() {
		if !c.DisableMetering {
			paths := make([]string, 16)
			for i := range paths {
				paths[i] = channel(i)
			}
			if c.EnableSatellite {
				paths = append(paths, "/main/1")
			}
			meter.setLayer(addr.IP, paths, activeMeters)
		}
	}
	var sat *satellite
	var rta rtaStream
	rtaRequested := ""
	if c.EnableSatellite {
		sat = &satellite{}
		go sat.serve()
	}
	updateMeters()
	selected := func() string { return selection.path }
	selectedSlot := func() int {
		for i := 0; i < 16; i++ {
			if selection.path != "" && channel(i) == selection.path {
				return i
			}
		}
		return -1
	}
	sendParam := func(i int) Param {
		ch := channel(i)
		if !strings.HasPrefix(ch, "/ch/") && !strings.HasPrefix(ch, "/aux/") {
			return Param{}
		}
		return Param{fmt.Sprintf("%s/send/%d/lvl", ch, bus), -144, 10, 1}
	}
	param := func(i int) Param {
		ch := channel(i)
		if mode == "gain" {
			return gainParam(ch, trimMode[ch])
		}
		if mode == "send" {
			return Param{}
		}
		if mode == "pan" || ((isEQ(mode) || isComp(mode) || isGate(mode)) && i < 8) {
			if ch == "" {
				return Param{}
			}
			return Param{ch + "/pan", -100, 100, 2}
		}
		if isEQ(mode) {
			return eqParam(mode, selected(), i)
		}
		if isGate(mode) {
			return gateParam(selected(), i)
		}
		if isComp(mode) {
			return compParam(mode, selected(), i)
		}
		if selected() == "" {
			return Param{}
		}
		ps := c.Modes[mode]
		if i >= len(ps) {
			return Param{}
		}
		p := ps[i]
		p.Path = selected() + p.Path
		return p
	}
	fader := func(i int) Param {
		if i == 16 {
			if mode == "send" {
				return Param{fmt.Sprintf("/bus/%d/fdr", bus), -144, 10, 1}
			}
			return Param{"/main/1/fdr", -144, 10, 1}
		}
		if mode == "send" {
			return sendParam(i)
		}
		ch := channel(i)
		if ch == "" {
			return Param{}
		}
		return Param{ch + "/fdr", -144, 10, 1}
	}
	fresh := func(p string) bool {
		v, ok := cache[p]
		return ok && freshNumeric(v, time.Now(), lastReply)
	}
	write := func(p string, v float64, integer bool) {
		if p == "" || c.ReadOnly || !fresh(p) || math.IsNaN(v) || math.IsInf(v, 0) {
			return
		}
		if time.Since(lastWrite[p]) < 15*time.Millisecond {
			return
		}
		lastWrite[p] = time.Now()
		b := packet(p, &v, integer)
		n, err := conn.Write(b)
		if err != nil || n != len(b) {
			log.Printf("OSC write %s: wrote %d/%d: %v", p, n, len(b), err)
		}
	}
	query := func(p string) {
		if p != "" {
			conn.Write(packet(p, nil, false))
		}
	}
	player := playback{
		base: recBase, cache: cache, query: query, readOnly: c.ReadOnly,
		want: -1, opening: -1,
		send: func(data []byte) bool {
			n, err := conn.Write(data)
			if err != nil || n != len(data) {
				log.Printf("Playback OSC: wrote %d/%d: %v", n, len(data), err)
				return false
			}
			return true
		},
	}
	for i := range previousTargets {
		previousTargets[i] = fader(i).Path
	}
	refresh := func() {
		gains = map[string]*gainGesture{}
		for i := range previousTargets {
			target := fader(i).Path
			if target != previousTargets[i] {
				blocked[i] = touch[i]
				if i < 8 {
					fallback[i].reset(time.Now())
				}
				previousTargets[i] = target
			}
		}
		resetControls()
		updateMeters()
		log.Printf("Layer %d bank %d mode %s", layer+1, bank, mode)
		for i := 0; i < 16; i++ {
			if ch := channel(i); ch != "" {
				query(ch + "/$name")
				query(ch + "/name")
				query(ch + "/$col")
				query(ch + "/col")
			}
		}
	}
	poll := time.NewTicker(10 * time.Millisecond)
	draw := time.NewTicker(25 * time.Millisecond)
	idx := 0
	lastRecTimePoll := time.Time{}
	for {
		select {
		case r := <-rx:
			if !lastReply.IsZero() && time.Since(lastReply) >= 2*time.Second {
				log.Fatal("WING OSC resumed after stale interval; restarting for clean synchronization")
			}
			if r.p != "/*" && !strings.HasSuffix(r.p, "*") && (!r.v.Numeric || (finite(r.v.N) && finite(r.v.Raw))) {
				cache[r.p] = r.v
				if r.p == selectionPath {
					selection.receive(selectionReplyIndex(r.v), time.Now())
				}
				lastReply = time.Now()
				if g := gains[r.p]; g != nil {
					g.reply(r.v)
					if c.DebugGain {
						log.Printf("GAIN RX path=%s actual=%.2f target=%.2f confirmed=%v", r.p, r.v.N, g.target, g.confirmed)
					}
				}
			}
		case <-poll.C:
			now := time.Now()
			if connectionExpired(now, started, lastReply) {
				log.Fatal("WING OSC timeout; restarting session")
			}
			for path, g := range gains {
				ch := strings.TrimSuffix(strings.TrimSuffix(path, "/in/set/$g"), "/in/set/trim")
				if mode != "gain" || c.ReadOnly || !fresh(path) || !gainParamSupported(ch, path, cache, now) || now.Sub(g.moved) > 2*time.Second {
					if c.DebugGain {
						log.Printf("GAIN reset path=%s confirmed=%v", path, g.confirmed)
					}
					delete(gains, path)
					continue
				}
				if g.finished(now) {
					delete(gains, path)
					continue
				}
				if g.due(now) {
					b := packet(path, &g.target, false)
					n, err := conn.Write(b)
					if err == nil && n == len(b) {
						g.markSent(now)
						query(path)
					}
					if c.DebugGain {
						log.Printf("GAIN TX path=%s target=%.2f bytes=%d err=%v", path, g.target, n, err)
					}
				}
			}
			player.tick(now)
			recState := player.state(now)
			if now.Sub(lastRecTimePoll) >= 250*time.Millisecond && (recState == "REC" || recState == "PLAY") {
				query(recBase + "/$stat/etime")
				lastRecTimePoll = time.Now()
			}
			paths := []string{selectionPath, fader(16).Path, recBase + "/$stat/state", recBase + "/$stat/sdstate", "/cards/$type"}
			if isEQ(mode) && selected() != "" {
				paths = append(paths, selected()+"/eq/mdl")
				if sat != nil {
					paths = append(paths, satEQPaths(selected())...)
					paths = append(paths, "/cfg/rta/$src", "/cfg/rta/$tap", "/cfg/rta/rtasrc")
				}
			}
			if isGate(mode) && selected() != "" {
				paths = append(paths, selected()+"/gate/mdl")
			}
			if isComp(mode) && selected() != "" {
				paths = append(paths, selected()+"/dyn/mdl")
				if sat != nil {
					paths = append(paths, satCompPaths(mode, selected())...)
				}
			}
			if mode == "send" {
				paths = append(paths, fmt.Sprintf("/bus/%d/$name", bus), fmt.Sprintf("/bus/%d/name", bus))
			}
			for i := 0; i < 16; i++ {
				ch := channel(i)
				if ch != "" {
					paths = append(paths, ch+"/fdr", ch+"/mute", ch+"/$name", ch+"/name", ch+"/$col", ch+"/col", ch+"/$solo")
				}
				paths = append(paths, param(i).Path)
				if mode == "gain" && inputGain(ch).Path != "" {
					paths = append(paths, inputGain(ch).Path, inputTrim(ch).Path, ch+"/in/set/altsrc", ch+"/in/conn/grp", ch+"/in/conn/altgrp")
				}
				if mode == "send" {
					paths = append(paths, fader(i).Path)
				}
				if mode == "send" && sendParam(i).Path != "" {
					paths = append(paths, fmt.Sprintf("%s/send/%d/on", ch, bus))
				}
			}
			for k := 0; k < 4; k++ {
				query(paths[idx%len(paths)])
				idx++
			}
		case <-draw.C:
			if sat != nil {
				paths := make([]string, 17)
				for i := 0; i < 16; i++ {
					paths[i] = channel(i)
				}
				paths[16] = "/main/1"
				f := satSnapshot(meter, cache, paths, layer, bank, selectedSlot(), mode, recBase, lastReply)
				f.Selected = selected()
				now := time.Now()
				f.Playback = player.snapshot(now)
				f.NowPlaying = player.nowPlaying(now)
				if f.Online && isComp(mode) {
					f.Comp = snapshotComp(cache, f.Selected, now, lastReply)
				}
				if f.Online && mode == "send" {
					f.SendBus = snapshotSendBus(bus, cache, now)
				}
				if f.Online && isEQ(mode) {
					f.EQ = snapshotEQ(cache, f.Selected, time.Now(), lastReply)
				}
				active := f.Online && isEQ(mode)
				rta.active(active, addr.IP)
				if active {
					f.RTA = rta.snapshot(cache, time.Now(), lastReply)
					if c.RTAExternalSource && !c.ReadOnly && f.Selected != rtaRequested && strings.HasPrefix(f.Selected, "/ch/") {
						var n int
						if _, err := fmt.Sscanf(f.Selected, "/ch/%d", &n); err == nil && n >= 1 && n <= 40 {
							v := float64(n)
							conn.Write(packet("/cfg/rta/rtasrc", &v, true))
							rtaRequested = f.Selected
						}
					}
				} else {
					rtaRequested = ""
				}
				sat.latest.Store(f)
			}
			for _, m := range ms {
				var rows [2]string
				colors := []byte{0xf0, 0, 0, 0x66, 0x14, 0x72}
				if m.offset == 0 {
					colors[4] = 0x15
				}
				for j := 0; j < 8; j++ {
					i := m.offset + j
					ch := channel(i)
					if !c.DisableMetering {
						m.send(fmt.Sprint("meter", j), 0xd0, byte(j<<4)|meterLevel(meter.get(ch)))
					}
					p := fader(i)
					v := cache[p.Path]
					if fresh(p.Path) && !touch[i] && time.Since(last[i]) > 350*time.Millisecond {
						raw := v.Raw
						if p.Min != -144 {
							raw = (v.N - p.Min) / (p.Max - p.Min)
						}
						n := int(clamp(raw, 0, 1) * 16383)
						m.send(fmt.Sprint("f", j), byte(0xe0+j), byte(n&127), byte(n>>7))
					}
					mutePath := ch + "/mute"
					muteOn := cache[mutePath].N != 0 && fresh(mutePath)
					if mode == "send" {
						mutePath = fmt.Sprintf("%s/send/%d/on", ch, bus)
						muteOn = sendParam(i).Path != "" && fresh(mutePath) && cache[mutePath].N == 0
					}
					for _, a := range []struct {
						key int
						on  bool
					}{{16, muteOn}, {8, cache[ch+"/$solo"].N != 0 && fresh(ch+"/$solo")}, {24, ch == selected() && ch != ""}} {
						vel := byte(0)
						if a.on {
							vel = 127
						}
						m.send(fmt.Sprint("led", a.key+j), 0x90, byte(a.key+j), vel)
					}
					q := param(i)
					w := cache[q.Path]
					if g := gains[q.Path]; mode == "gain" && g != nil {
						w.N = g.target
						w.Text = fmt.Sprintf("%.1f", g.target)
					}
					ring := byte(0)
					if fresh(q.Path) && q.Max > q.Min {
						ring = byte(1 + int(clamp((w.N-q.Min)/(q.Max-q.Min), 0, 1)*10))
						if (isEQ(mode) || isComp(mode) || isGate(mode)) && i >= 8 {
							ring = byte(1 + int(clamp(w.Raw, 0, 1)*10))
						}
					}
					if isGate(mode) && i == 14 {
						ring = 0
						if time.Since(w.At) < 2*time.Second && gateRatioIndex(w.Text) >= 0 {
							ring = byte(1 + gateRatioIndex(w.Text)*10/4)
						}
					}
					if mode == "gain" {
						ring = 0
						if fresh(q.Path) && q.Max > q.Min && gainParamSupported(ch, q.Path, cache, time.Now()) {
							ring = gainRing(q, w.N)
						}
					}
					m.send(fmt.Sprint("ring", j), 0xb0, byte(0x30+j), ring)
					name := cache[ch+"/$name"].Text
					if name == "" {
						name = cache[ch+"/name"].Text
					}
					if name == "" {
						name = strings.TrimPrefix(ch, "/")
					}
					label := mode
					if mode == "gain" {
						label = "NO GAIN"
						if trimMode[ch] {
							label = "NO TRIM"
						}
					}
					if mode == "send" {
						label = fmt.Sprintf("B%02d --", bus)
					}
					if mode == "send" {
						q = fader(i)
						w = cache[q.Path]
					}
					if fresh(q.Path) && (mode != "gain" || gainParamSupported(ch, q.Path, cache, time.Now())) {
						label = w.Text
						if label == "" {
							label = fmt.Sprintf("%.1f", w.N)
						}
					}
					if mode == "gain" && fresh(q.Path) && gainParamSupported(ch, q.Path, cache, time.Now()) {
						label = gainLabel(q, w.N)
					}
					if time.Since(lastReply) > 2*time.Second {
						label = "OFFLINE"
					}
					if mode == "send" && i == 8 {
						label = fmt.Sprintf("B%02d %s", bus, label)
					}
					if isEQ(mode) && i >= 8 {
						name = eqLabel(mode, i)
						if eqTypePath(q.Path) && time.Since(w.At) < 2*time.Second {
							label = w.Text
						}
						if !eqModelOK(cache[selected()+"/eq/mdl"]) {
							label = "NO STD"
						}
					}
					if isGate(mode) && i >= 8 {
						name = gateLabel(i)
						if i == 14 && time.Since(w.At) < 2*time.Second {
							label = w.Text
						}
						if !gateModelOK(cache[selected()+"/gate/mdl"]) {
							label = "NO GATE"
						}
					}
					if isComp(mode) && i >= 8 {
						name = compLabel(mode, i)
						if !compModelOK(cache[selected()+"/dyn/mdl"]) {
							label = "NO COMP"
						}
					}
					rows[0] += lcdText(name)
					rows[1] += lcdText(label)
					cv, ok := cache[ch+"/$col"]
					if !ok {
						cv = cache[ch+"/col"]
					}
					color := byte(7)
					if cv.Numeric {
						color = wingColor(int(cv.N))
					}
					if ch == "" {
						color = 0
					}
					colors = append(colors, color)
				}
				m.lcdRows(rows)
				m.send("colors", append(colors, 0xf7)...)
				if m.offset == 0 {
					for note := 0; note < iemBusCount; note++ {
						vel := byte(0)
						if mode == "send" && bus == note+1 {
							vel = 127
						}
						m.send(fmt.Sprintf("iem%d", note), 0x90, byte(note), vel)
					}
				}
				if m.offset == 8 {
					vel := byte(0)
					if mode == "send" {
						vel = 127
					}
					m.send("ledflip", 0x90, 0x32, vel)
					gainVel := byte(0)
					if mode == "gain" {
						gainVel = 127
					}
					m.send("ledgain", 0x90, 0x28, gainVel)
					recVel := byte(0)
					state := cache[recBase+"/$stat/state"]
					if textFresh(state, time.Now()) && state.Text == "REC" {
						recVel = 127
					}
					m.send("ledrec", 0x90, 0x5f, recVel)
					now := time.Now()
					playVel := byte(0)
					if player.state(now) == "PLAY" {
						playVel = 127
					}
					m.send("ledplay", 0x90, transportPlay, playVel)
					digits := player.display(now)
					if recVel != 0 {
						copy(digits[:], recordingDigits(state, cache[recBase+"/$stat/etime"], now))
					}
					for j := 0; j < 10; j++ {
						m.send(fmt.Sprint("time", j), 0xb0, byte(0x40+j), digits[9-j])
					}
					eqVel := byte(0)
					if isEQ(mode) {
						eqVel = 127
					}
					m.send("ledeq", 0x90, 0x2c, eqVel)
					dynVel := byte(0)
					if isComp(mode) || isGate(mode) {
						dynVel = 127
					}
					m.send("leddyn", 0x90, 0x2d, dynVel)
				}
				if m.offset == 8 && fresh(fader(16).Path) && !touch[16] && time.Since(last[16]) > 350*time.Millisecond {
					n := int(clamp(cache[fader(16).Path].Raw, 0, 1) * 16383)
					m.send("master", 0xe8, byte(n&127), byte(n>>7))
				}
			}
		case ev := <-events:
			if time.Since(lastReply) >= 2*time.Second {
				continue
			}
			if len(ev.b) != 3 {
				continue
			}
			s, a, z := ev.b[0], int(ev.b[1]), int(ev.b[2])
			i := ev.m.offset + a%8
			if s&0xf0 == 0xe0 {
				j := int(s & 15)
				if j > 8 || j == 8 && ev.m.offset == 0 {
					continue
				}
				i = ev.m.offset + j
				last[i] = time.Now()
				if blocked[i] {
					continue
				}
				p := fader(i)
				if !touch[i] {
					if i >= 8 || !fallbackEnabled || c.ReadOnly || !fresh(p.Path) {
						continue
					}
					v := cache[p.Path]
					if v.At.Before(fallback[i].switched) {
						continue
					}
					expected := v.Raw
					if p.Min != -144 {
						expected = (v.N - p.Min) / (p.Max - p.Min)
					}
					mark := ev.m.motorState(j)
					n := int(clamp(expected, 0, 1) * 16383)
					if !mark.at.IsZero() {
						n = mark.target
					}
					if !fallback[i].accept(time.Now(), a+128*z, mark, n) {
						continue
					}
				}
				ev.m.manualFader(j)
				raw := float64(a+128*z) / 16383
				v := p.Min + raw*(p.Max-p.Min)
				if p.Min == -144 {
					switch {
					case raw >= .75:
						v = (raw - .75) * 40
					case raw >= .5:
						v = (raw - .75) * 40
					case raw >= .25:
						v = (raw-.5)*80 - 10
					case raw >= .0625:
						v = (raw-.25)*160 - 30
					default:
						v = -144 + raw*1344
					}
				}
				write(p.Path, v, false)
				continue
			}
			if s == 0xb0 && a == transportWheel && ev.m.offset == 8 {
				player.jog(z, time.Now())
				continue
			}
			if s == 0xb0 && a >= 16 && a < 24 {
				i = ev.m.offset + a - 16
				p := param(i)
				d := z & 63
				if z&64 != 0 {
					d = -d
				}
				if mode == "send" && i == 8 {
					if d != 0 {
						bus = int(clamp(float64(bus+d), 1, 16))
						refresh()
					}
					continue
				}
				if mode != "send" {
					if isEQ(mode) && i >= 8 {
						if !eqModelOK(cache[selected()+"/eq/mdl"]) {
							continue
						}
						if eqTypePath(p.Path) {
							v := cache[p.Path]
							if !c.ReadOnly && time.Since(v.At) < 2*time.Second && time.Since(lastReply) < 2*time.Second && time.Since(lastWrite[p.Path]) >= 15*time.Millisecond {
								target := nextEQType(selected(), v.Text, d)
								if target != "" && target != v.Text {
									lastWrite[p.Path] = time.Now()
									if _, err := conn.Write(append(append(oscstr(p.Path), oscstr(",s")...), oscstr(target)...)); err != nil {
										log.Printf("OSC EQ type: %v", err)
									}
								}
							}
						} else {
							write(p.Path, eqAdjust(p, cache[p.Path].N, d), strings.HasSuffix(p.Path, "/eq/on"))
						}
					} else if isGate(mode) && i >= 8 {
						if p.Path == "" || !gateModelOK(cache[selected()+"/gate/mdl"]) {
							continue
						}
						if i == 14 {
							v := cache[p.Path]
							if !c.ReadOnly && time.Since(v.At) < 2*time.Second && time.Since(lastReply) < 2*time.Second && time.Since(lastWrite[p.Path]) >= 15*time.Millisecond {
								target := nextGateRatio(v.Text, d)
								if target != "" && !strings.EqualFold(target, v.Text) {
									lastWrite[p.Path] = time.Now()
									if _, err := conn.Write(append(append(oscstr(p.Path), oscstr(",s")...), oscstr(target)...)); err != nil {
										log.Printf("OSC gate ratio: %v", err)
									}
								}
							}
						} else {
							write(p.Path, gateAdjust(p, cache[p.Path].N, d), i == 15)
						}
					} else if isComp(mode) && i >= 8 {
						if compModelOK(cache[selected()+"/dyn/mdl"]) {
							write(p.Path, compAdjust(p, cache[p.Path].N, d), compInteger(p.Path))
						}
					} else {
						if mode == "gain" {
							now := time.Now()
							if d == 0 || c.ReadOnly || !fresh(p.Path) || !gainParamSupported(channel(i), p.Path, cache, now) {
								if c.DebugGain {
									log.Printf("GAIN ignored path=%s delta=%d fresh=%v", p.Path, d, fresh(p.Path))
								}
								continue
							}
							g := gains[p.Path]
							if g == nil {
								g = &gainGesture{}
								gains[p.Path] = g
							}
							if !isTrimPath(p.Path) {
								p.Step = 0.5
								if gainSource(channel(i), cache, now) == "LCL" {
									p.Step = 2.5
								}
							}
							g.adjust(p, cache[p.Path].N, d, now)
							if c.DebugGain {
								log.Printf("GAIN MIDI path=%s delta=%d actual=%.2f target=%.2f", p.Path, d, cache[p.Path].N, g.target)
							}
							continue
						}
						write(p.Path, clamp(cache[p.Path].N+float64(d)*p.Step, p.Min, p.Max), false)
					}
				}
				continue
			}
			if s&0xf0 != 0x90 && s&0xf0 != 0x80 {
				continue
			}
			on := s&0xf0 == 0x90 && z > 0
			if a >= 0x68 && a <= 0x70 {
				j := a - 0x68
				if j == 8 && ev.m.offset == 0 {
					continue
				}
				touch[ev.m.offset+j] = on
				if ev.m.offset == 0 {
					fallback[j].reset(time.Now())
				}
				if !on {
					blocked[ev.m.offset+j] = false
				}
				if on {
					ev.m.cancelFader(j)
				}
				continue
			}
			if !on {
				continue
			}
			if target := iemShortcut(ev.m.offset, a); target != 0 {
				if mode != "send" || bus != target {
					bus = target
					enterSend()
					refresh()
				}
				continue
			}
			ch := channel(i)
			switch {
			case a >= 0x20 && a <= 0x27 && mode == "gain":
				if inputGain(ch).Path == "" {
					continue
				}
				delete(gains, inputGain(ch).Path)
				delete(gains, inputTrim(ch).Path)
				trimMode[ch] = !trimMode[ch]
				query(param(i).Path)
				continue
			case a >= 8 && a < 16:
				if ch == "" {
					continue
				}
				write(ch+"/$solo", 1-cache[ch+"/$solo"].N, true)
			case a >= 16 && a < 24:
				if ch == "" {
					continue
				}
				if mode == "send" {
					if sendParam(i).Path != "" {
						p := fmt.Sprintf("%s/send/%d/on", ch, bus)
						write(p, 1-cache[p].N, true)
					}
				} else {
					write(ch+"/mute", 1-cache[ch+"/mute"].N, true)
				}
			case a >= 24 && a < 32:
				n := selection.press(ch, time.Now())
				if n != 0 && !c.ReadOnly {
					v := float64(n)
					if _, err := conn.Write(packet(selectionPath, &v, true)); err != nil {
						log.Printf("SELECT: %v", err)
					}
					query(selectionPath)
				}
				refresh()
			case a >= 0x36 && a <= 0x3d:
				if a-0x36 < len(c.Layers) {
					if mode == "send" && a-0x36 > 2 {
						continue
					}
					layer = a - 0x36
					bank = 0
					refresh()
				}
			default:
				switch a {
				case transportPrevious, transportNext:
					if ev.m.offset == 8 && time.Since(lastRec) >= time.Second {
						delta := -1
						if a == transportNext {
							delta = 1
						}
						player.browse(delta, time.Now())
					}
					continue
				case transportPlay:
					if ev.m.offset == 8 && time.Since(lastRec) >= time.Second {
						player.play(time.Now())
					}
					continue
				case transportStop, transportRecord:
					if ev.m.offset == 8 && a == transportStop && player.stop(time.Now()) {
						lastRec = time.Now()
						continue
					}
					if a == transportRecord && time.Since(player.playedAt) < time.Second {
						continue
					}
					if ev.m.offset != 8 || time.Since(lastRec) < time.Second {
						continue
					}
					action := recorderAction(a, cache[recBase+"/$stat/state"], cache[recBase+"/$stat/sdstate"], cache["/cards/$type"], time.Now(), c.ReadOnly)
					if action != "" {
						player.cancel()
						player.overlay = time.Time{}
						lastRec = time.Now()
						if _, err := conn.Write(stringPacket(recBase+"/$ctl/control", action)); err != nil {
							log.Printf("Recorder: %v", err)
						} else {
							log.Printf("Recorder command %s %s", recBase, action)
						}
					}
					continue
				case 0x28:
					if mode == "gain" {
						mode = "pan"
					} else {
						mode = "gain"
						trimMode = map[string]bool{}
					}
				case 0x29:
					enterSend()
				case 0x2a:
					mode = "pan"
				case 0x2b:
					mode = "insert"
				case 0x2c:
					if ev.m.offset != 8 || time.Since(lastEQPress) < 150*time.Millisecond {
						continue
					}
					lastEQPress = time.Now()
					mode = nextEQ(mode)
				case 0x2d:
					if ev.m.offset != 8 || time.Since(lastDynPress) < 150*time.Millisecond {
						continue
					}
					lastDynPress = time.Now()
					mode = nextDynamics(mode)
				case 0x2e:
					bank -= 16
				case 0x2f:
					bank += 16
				case 0x30:
					if mode == "send" {
						bus = int(clamp(float64(bus-1), 1, 16))
					} else {
						bank--
					}
				case 0x31:
					if mode == "send" {
						bus = int(clamp(float64(bus+1), 1, 16))
					} else {
						bank++
					}
				case 0x32:
					flip = !flip
					if mode == "send" {
						mode = previousMode
						flip = false
					} else {
						enterSend()
						flip = true
					}
				default:
					continue
				}
				bank = int(clamp(float64(bank), 0, float64(len(c.Layers[layer])-1)))
				refresh()
			}
		}
	}
}

func wingColor(i int) byte {
	switch i {
	case 0:
		return 6
	case 2:
		return 4
	case 3:
		return 7
	case 4:
		return 2
	case 6:
		return 3
	case 8:
		return 1
	}
	return 7
}
