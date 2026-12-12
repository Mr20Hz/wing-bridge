package main

import "testing"

func TestComp(t *testing.T) {
	p := compParam("dyn", "/ch/9", 9)
	if p.Path != "/ch/9/dyn/ratio" || compAdjust(p, 2, 1) != 2.5 {
		t.Fatal(p)
	}
	if !compInteger(compParam("dyn", "/ch/9", 15).Path) || compParam("dyn", "/ch/9", 7).Path != "" || nextComp("dyn") != "dyn2" {
		t.Fatal("mapping")
	}
	if eqParam("eq", "/ch/1", 12).Path != "/ch/1/eq/2g" || eqParam("eq2", "/ch/1", 8).Path != "/ch/1/eq/3g" {
		t.Fatal("eq order")
	}
}
