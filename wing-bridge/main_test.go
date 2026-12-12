package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestDecode(t *testing.T) {
	b := append(oscstr("/ch/1/fdr"), oscstr(",sff")...)
	b = append(b, oscstr("-1.0")...)
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(.725))
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(-1))
	p, v := decode(b)
	if p != "/ch/1/fdr" || v.N != -1 || math.Abs(v.Raw-.725) > 0.00001 {
		t.Fatal(p, v)
	}
}
func TestPacket(t *testing.T) {
	v := float64(1)
	p, r := decode(packet("/ch/1/mute", &v, true))
	if p != "/ch/1/mute" || r.N != 1 {
		t.Fatal(p, r)
	}
}
func TestEffectiveName(t *testing.T) {
	b := append(oscstr("/ch/1/$name"), oscstr(",s")...)
	b = append(b, oscstr("Kick")...)
	p, v := decode(b)
	if p != "/ch/1/$name" || v.Text != "Kick" {
		t.Fatal(p, v)
	}
	if lcdText("Lead Vox") != "Lead Vo" || lcdText("Kick") != "Kick   " {
		t.Fatal("lcd")
	}
}

func TestWingColors(t *testing.T) {
	for i, w := range map[int]byte{0: 6, 2: 4, 3: 7, 4: 2, 6: 3, 8: 1, 11: 7} {
		if got := wingColor(i); got != w {
			t.Errorf("color %d: %d", i, got)
		}
	}
}

func TestLCDRows(t *testing.T) {
	m := &Midi{pending: map[string]string{}, wake: make(chan struct{}, 1)}
	var rows [2]string
	for i := 0; i < 8; i++ {
		rows[0] += lcdText("Kick")
		rows[1] += lcdText("0")
	}
	m.lcdRows(rows)
	for _, k := range []string{"lcd0", "lcd1"} {
		b := []byte(m.pending[k])
		if len(b) != 64 || b[4] != 0x15 || b[63] != 0xf7 {
			t.Fatal(k, b)
		}
	}
	if m.pending["lcd1"][6] != 56 {
		t.Fatal("offset")
	}
	m.send("f0", 0xe0, 1, 2)
	m.send("f0", 0xe0, 3, 4)
	if len(m.pending) != 3 || m.pending["f0"][1] != 3 || priority("f0", m.pending["f0"]) != 0 {
		t.Fatal("coalescing")
	}
	m.cancelFader(0)
	if _, ok := m.pending["f0"]; ok {
		t.Fatal("cancel")
	}
}
