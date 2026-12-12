package main

import "testing"

func TestGainSteps(t *testing.T) {
	for _, m := range []string{"eq", "eq2"} {
		for _, i := range []int{8, 10, 12} {
			p := eqParam(m, "/ch/9", i)
			if eqAdjust(p, 0, 1) != .5 || eqAdjust(p, 0, -1) != -.5 || eqAdjust(p, 14.9, 1) != 15 {
				t.Fatal(p)
			}
		}
	}
	p := compParam("dyn", "/ch/9", 12)
	if compAdjust(p, 0, 1) != 2.5 || compAdjust(p, 0, -1) != -2.5 || compAdjust(p, 11, 1) != 12 {
		t.Fatal(p)
	}
}
