package main

import (
	"testing"
	"time"
)

func TestRecorder(t *testing.T) {
	n := time.Now()
	v := func(s string) Value { return Value{Text: s, At: n} }
	if recorderAction(0x5f, v("STOP"), v("READY"), v("WLIVE"), n, false) != "REC" {
		t.Fatal("rec")
	}
	if recorderAction(0x5d, v("REC"), v("READY"), v("WLIVE"), n, false) != "STOP" {
		t.Fatal("stop")
	}
	for _, x := range []string{"ERROR", "NONE", "PROTECT"} {
		if recorderAction(0x5f, v("STOP"), v(x), v("WLIVE"), n, false) != "" {
			t.Fatal(x)
		}
	}
	if recorderAction(0x5f, v("STOP"), v("READY"), v("WLIVE"), n, true) != "" {
		t.Fatal("readonly")
	}
	if recorderAction(0x5f, v("STOP"), v("READY"), v("WLIVE"), n.Add(3*time.Second), false) != "" {
		t.Fatal("stale")
	}
	p, r := decode(stringPacket(recorderBase(2)+"/$ctl/control", "REC"))
	if p != "/cards/wlive/2/$ctl/control" || r.Text != "REC" {
		t.Fatal(p, r)
	}
}
func TestInputGain(t *testing.T) {
	if inputGain("/ch/9").Path != "/ch/9/in/set/$g" || inputGain("/bus/1").Path != "" {
		t.Fatal("gain mapping")
	}
}

func TestGainRing(t *testing.T) {
	p := inputGain("/ch/1")
	if gainRing(p, p.Min) != 0x21 || gainRing(p, p.Max) != 0x2b {
		t.Fatal("ring")
	}
}
func TestRecordingDigits(t *testing.T) {
	now := time.Now()
	state := Value{Text: "REC", At: now}
	elapsed := Value{Numeric: true, N: 3723456, At: now}
	if v := recordingDigits(state, elapsed, now); v != "  01 02 03" {
		t.Fatal(v)
	}
	if v := recordingDigits(state, Value{}, now); v != "  -- -- --" {
		t.Fatal(v)
	}
	state.Text = "STOP"
	if v := recordingDigits(state, elapsed, now); v != "          " {
		t.Fatal(v)
	}
}

func TestWrapRing(t *testing.T) {
	for i := byte(0); i <= 11; i++ {
		want := i
		if i > 0 {
			want |= 0x20
		}
		if wrapRing(i) != want {
			t.Fatal(i)
		}
	}
}

func TestTrimMode(t *testing.T) {
	p := gainParam("/ch/1", true)
	if p.Path != "/ch/1/in/set/trim" || p.Step != 0.1 || gainLabel(p, 1.5) != "T+01.5" || gainLabel(inputGain("/ch/1"), 15) != "G+15.0" {
		t.Fatal(p)
	}
	if gainParam("/bus/1", true).Path != "" {
		t.Fatal("bus trim")
	}
	g := gainGesture{}
	g.adjust(p, 0, 1, time.Now())
	if g.target != 0.1 {
		t.Fatal(g)
	}
}

func TestIEMShortcutsUseFirstFourButtonsBelowFunctionRow(t *testing.T) {
	wantBuses := map[int]int{0x46: 1, 0x47: 2, 0x4a: 3, 0x4b: 4}
	for note := 0; note < 128; note++ {
		if got, want := iemShortcut(8, note), wantBuses[note]; got != want {
			t.Errorf("X-Touch note %02x: bus %d, want %d", note, got, want)
		}
		if got := iemShortcut(0, note); got != 0 {
			t.Errorf("Extender note %02x unexpectedly selects bus %d", note, got)
		}
	}
}
