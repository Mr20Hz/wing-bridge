package main

import (
	"math"
	"testing"
	"time"
)

func TestModeEntryAndCycles(t *testing.T) {
	for _, m := range []string{"pan", "send", "insert", "gain"} {
		if nextEQ(m) != "eq" || nextDynamics(m) != "dyn" {
			t.Fatal(m)
		}
	}
	for _, m := range []string{"dyn", "dyn2", "gate"} {
		if nextEQ(m) != "eq" {
			t.Fatal(m)
		}
	}
	for _, m := range []string{"eq", "eq2", "eq3"} {
		if nextDynamics(m) != "dyn" {
			t.Fatal(m)
		}
	}
}
func TestFreshNumeric(t *testing.T) {
	now := time.Now()
	v := Value{Numeric: true, N: 1, Raw: .5, At: now}
	if !freshNumeric(v, now, now) {
		t.Fatal("fresh")
	}
	if freshNumeric(v, now, now.Add(-3*time.Second)) {
		t.Fatal("offline")
	}
	v.At = now.Add(-3 * time.Second)
	if freshNumeric(v, now, now) {
		t.Fatal("stale")
	}
	v.At = now
	v.N = math.NaN()
	if freshNumeric(v, now, now) {
		t.Fatal("NaN")
	}
	v.N = 1
	v.Raw = math.Inf(1)
	if freshNumeric(v, now, now) {
		t.Fatal("Inf")
	}
}
func TestCancelMotorPreservesOtherMessages(t *testing.T) {
	m := &Midi{pending: map[string]string{}, wake: make(chan struct{}, 1)}
	m.send("f0", 0xe0, 1, 2)
	m.send("master", 0xe8, 1, 2)
	m.send("ring", 0xb0, 0x30, 1)
	m.cancelFader(0)
	m.cancelFader(8)
	if len(m.pending) != 1 || m.pending["ring"] == "" {
		t.Fatal(m.pending)
	}
}
