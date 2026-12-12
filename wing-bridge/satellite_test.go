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

func TestSatelliteReportsSelectedSendBus(t *testing.T) {
	now := time.Now()
	cache := map[string]Value{
		"/bus/1/$name": {Text: "Drums", At: now},
		"/bus/2/$name": {Text: "Old name", At: now.Add(-3 * time.Second)},
		"/bus/2/name":  {Text: "  Guitar IEM  ", At: now},
	}
	for _, want := range []satSendBus{{1, "Drums"}, {2, "Guitar IEM"}, {5, ""}} {
		if got := snapshotSendBus(want.Number, cache, now); *got != want {
			t.Errorf("bus %d: got %+v, want %+v", want.Number, got, want)
		}
	}
}

func TestSatelliteMasterMeterFollowsSendBus(t *testing.T) {
	now := time.Now()
	m := &meters{values: map[string]meterSample{
		"/main/1": {db: -5, at: now},
		"/bus/2":  {db: -17, at: now},
		"/bus/4":  {db: -29, at: now},
		"/ch/1":   {db: -40, at: now},
	}}
	for _, test := range []struct {
		mode string
		bus  int
		path string
		db   float64
	}{
		{"send", 2, "/bus/2", -17},
		{"send", 4, "/bus/4", -29},
		{"send", 3, "/bus/3", 0},
		{"pan", 4, "/main/1", -5},
	} {
		paths := make([]string, 17)
		paths[0], paths[16] = "/ch/1", masterChannel(test.mode, test.bus)
		frame := satSnapshot(m, nil, paths, 0, 0, -1, test.mode, recorderBase(1), now)
		master := frame.Channels[16]
		if master.Path != test.path {
			t.Fatalf("master path = %s, want %s", master.Path, test.path)
		}
		if test.bus == 3 {
			if master.DB != nil {
				t.Fatalf("unavailable bus reused a level: %g", *master.DB)
			}
		} else if master.DB == nil || *master.DB != test.db {
			t.Fatalf("%s level = %v, want %g dB", test.path, master.DB, test.db)
		}
		if input := frame.Channels[0].DB; input == nil || *input != -40 {
			t.Fatalf("input level = %v, want -40 dB", input)
		}
	}
}
