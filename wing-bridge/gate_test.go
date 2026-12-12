package main

import (
	"testing"
	"time"
)

func TestGate(t *testing.T) {
	if nextDynamics("pan") != "dyn" || nextDynamics("dyn") != "dyn2" || nextDynamics("dyn2") != "gate" || nextDynamics("gate") != "dyn" {
		t.Fatal("cycle")
	}
	for i, k := range []string{"thr", "range", "att", "hld", "rel", "acc", "ratio", "on"} {
		if gateParam("/ch/9", i+8).Path != "/ch/9/gate/"+k {
			t.Fatal(k)
		}
	}
	if gateParam("/aux/1", 8).Path != "" || gateParam("/ch/9", 7).Path != "" {
		t.Fatal("scope")
	}
	if nextGateRatio("1:4", 1) != "GATE" || nextGateRatio("gate", -1) != "1:4" || nextGateRatio("unknown", 1) != "" {
		t.Fatal("ratio")
	}
	if gateAdjust(gateParam("/ch/1", 8), -80, -1) != -80 || gateAdjust(gateParam("/ch/1", 12), 4000, 1) != 4000 {
		t.Fatal("clamp")
	}
	if !gateModelOK(Value{Text: "GATE", At: time.Now()}) || gateModelOK(Value{Text: "DUCK", At: time.Now()}) || gateModelOK(Value{Text: "GATE", At: time.Now().Add(-3 * time.Second)}) {
		t.Fatal("model")
	}
}
