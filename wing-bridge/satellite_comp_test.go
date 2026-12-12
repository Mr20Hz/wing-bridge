package main

import (
	"math"
	"testing"
	"time"
)

func TestCompressorTransfer(t *testing.T) {
	for _, test := range []struct {
		name                   string
		input, wet, knee, want float64
	}{
		{"below threshold", -40, 1, 0, -37},
		{"above threshold", -8, 1, 0, -14},
		{"dry", -8, 0, 0, -8},
		{"parallel", -8, 0.5, 0, -8 + 20*math.Log10((1+math.Pow(10, -6.0/20))/2)},
		{"soft knee center", -20, 1, 8, -17.75},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := compOutputDB(test.input, -20, 4, 3, test.wet, test.knee)
			if math.Abs(got-test.want) > 1e-9 {
				t.Fatalf("output = %g, want %g", got, test.want)
			}
		})
	}
}

func TestSatelliteCompSnapshot(t *testing.T) {
	now := time.Now()
	ch := "/ch/1"
	cache := map[string]Value{
		ch + "/$name":   {Text: "Vocal"},
		ch + "/dyn/mdl": {Text: "COMP", At: now},
	}
	for path, number := range map[string]float64{
		"thr": -20, "ratio": 4, "gain": 3, "mix": 100, "knee": 0, "on": 1,
		"att": 10, "rel": 50, "hld": 20, "auto": 0,
	} {
		cache[ch+"/dyn/"+path] = Value{Numeric: true, N: number, At: now}
	}
	comp := snapshotComp(cache, ch, now, now)
	if comp.Channel != "Vocal" || !comp.Ready || !comp.Enabled ||
		comp.Curve[-8-comp.Min] != -14 || len(comp.Settings) != 10 {
		t.Fatalf("active COMP: %+v", comp)
	}

	cache[ch+"/dyn/ratio"] = Value{Numeric: true, N: 4, At: now.Add(-3 * time.Second)}
	comp = snapshotComp(cache, ch, now, now)
	if comp.Ready || len(comp.Curve) != 0 || comp.Settings[1].Value != "—" {
		t.Fatalf("stale parameter: %+v", comp)
	}

	cache[ch+"/dyn/on"] = Value{Numeric: true, N: 0, At: now}
	comp = snapshotComp(cache, ch, now, now)
	if !comp.Ready || comp.Enabled || comp.Curve[-8-comp.Min] != -8 {
		t.Fatalf("bypass: %+v", comp)
	}

	cache[ch+"/dyn/mdl"] = Value{Text: "B160", At: now}
	comp = snapshotComp(cache, ch, now, now)
	if comp.Model != "B160" || comp.Ready || len(comp.Curve) != 0 {
		t.Fatalf("unsupported model: %+v", comp)
	}
}

func TestSatelliteCompPollsOtherPage(t *testing.T) {
	paths := satCompPaths("dyn2", "/aux/1")
	if len(paths) != len(compPages[0]) || paths[0] != "/aux/1/dyn/thr" {
		t.Fatalf("DYN 2 inactive paths: %v", paths)
	}
	paths = satCompPaths("dyn", "/ch/1")
	if len(paths) != len(compPages[1]) || paths[0] != "/ch/1/dyn/hld" {
		t.Fatalf("DYN 1 inactive paths: %v", paths)
	}
}
