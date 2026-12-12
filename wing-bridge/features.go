package main

import (
	"fmt"
	"strings"
	"time"
)

func inputGain(ch string) Param {
	if !strings.HasPrefix(ch, "/ch/") {
		return Param{}
	}
	return Param{ch + "/in/set/$g", -3, 45.5, 1}
}
func recorderBase(slot int) string {
	if slot != 2 {
		slot = 1
	}
	return fmt.Sprintf("/cards/wlive/%d", slot)
}
func textFresh(v Value, now time.Time) bool {
	return v.Text != "" && !v.At.IsZero() && now.Sub(v.At) < 2*time.Second
}
func recorderAction(note int, state, sd, card Value, now time.Time, readonly bool) string {
	if readonly || !textFresh(state, now) || !textFresh(card, now) || card.Text != "WLIVE" {
		return ""
	}
	switch note {
	case 0x5f:
		if state.Text == "STOP" && textFresh(sd, now) && sd.Text == "READY" {
			return "REC"
		}
	case 0x5d:
		if state.Text == "REC" {
			return "STOP"
		}
	}
	return ""
}
func stringPacket(path, value string) []byte {
	return append(append(oscstr(path), oscstr(",s")...), oscstr(value)...)
}
func gainSource(ch string, cache map[string]Value, now time.Time) string {
	if inputGain(ch).Path == "" {
		return ""
	}
	alt := cache[ch+"/in/set/altsrc"]
	if !freshNumeric(alt, now, now) {
		return ""
	}
	path := ch + "/in/conn/grp"
	if alt.N == 1 {
		path = ch + "/in/conn/altgrp"
	}
	v := cache[path]
	if !textFresh(v, now) {
		return ""
	}
	switch v.Text {
	case "LCL", "A", "B", "C":
		return v.Text
	}
	return ""
}

// MCU V-Pot boost/cut-independent wrap mode: fill from the left.
func gainRing(p Param, v float64) byte {
	return wrapRing(byte(1 + int(clamp((v-p.Min)/(p.Max-p.Min), 0, 1)*10)))
}
func wrapRing(level byte) byte {
	if level == 0 {
		return 0
	}
	return 0x20 | level
}

// MCU time display uses right-to-left CC 0x40..0x49.
func recordingDigits(state, elapsed Value, now time.Time) string {
	if !textFresh(state, now) || state.Text != "REC" {
		return "          "
	}
	if !elapsed.Numeric || !finite(elapsed.N) || elapsed.N < 0 || elapsed.N > 36000000 || elapsed.At.IsZero() || now.Sub(elapsed.At) >= 2*time.Second {
		return "  -- -- --"
	}
	sec := int(elapsed.N / 1000)
	return fmt.Sprintf("  %02d %02d %02d", sec/3600, sec/60%60, sec%60)
}

func gainSupported(ch string, cache map[string]Value, now time.Time) bool {
	return gainSource(ch, cache, now) != ""
}

func inputTrim(ch string) Param {
	if inputGain(ch).Path == "" {
		return Param{}
	}
	return Param{ch + "/in/set/trim", -18, 18, 0.1}
}
func isTrimPath(path string) bool { return strings.HasSuffix(path, "/in/set/trim") }
func gainParam(ch string, trim bool) Param {
	if trim {
		return inputTrim(ch)
	}
	return inputGain(ch)
}
func gainParamSupported(ch, path string, cache map[string]Value, now time.Time) bool {
	if path == "" {
		return false
	}
	if isTrimPath(path) {
		return inputTrim(ch).Path == path
	}
	return gainSupported(ch, cache, now)
}
func gainLabel(p Param, v float64) string {
	prefix := "G"
	if isTrimPath(p.Path) {
		prefix = "T"
	}
	return fmt.Sprintf("%s%+05.1f", prefix, v)
}

// X-Touch upper row below F1–F8, from left to right: SHIFT, OPTION,
// READ/OFF, WRITE. MCU note order differs from the physical layout.
var iemShortcutNotes = [...]byte{0x46, 0x47, 0x4a, 0x4b}

func iemShortcut(offset, note int) int {
	if offset != 8 {
		return 0
	}
	for i, shortcut := range iemShortcutNotes {
		if note == int(shortcut) {
			return i + 1
		}
	}
	return 0
}
