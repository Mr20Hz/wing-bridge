package main

import (
	"testing"
	"time"
)

func TestSatelliteSnapshot(t *testing.T) {
	now := time.Now()
	m := &meters{values: map[string]meterSample{"/ch/1": {-12, now}, "/ch/2": {-5, now.Add(-2 * time.Second)}}}
	c := map[string]Value{"/ch/1/$name": {Text: "KICK", At: now}}
	f := satSnapshot(m, c, []string{"/ch/1", "/ch/2", ""}, 0, 0, 0, "pan", "/rec", now)
	if !f.Online || f.Channels[0].DB == nil || *f.Channels[0].DB != -12 || f.Channels[0].Name != "KICK" || !f.Channels[0].Selected || f.Channels[1].DB != nil || f.Channels[2].DB != nil {
		t.Fatalf("bad snapshot: %+v", f)
	}
	f = satSnapshot(m, c, []string{"/ch/1"}, 0, 0, 0, "pan", "/rec", now.Add(-3*time.Second))
	if f.Online || f.Channels[0].DB != nil {
		t.Fatal("stale data displayed")
	}
}
