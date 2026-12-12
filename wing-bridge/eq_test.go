package main

import "testing"

func TestEQ(t *testing.T) {
	if p := eqParam("eq", "/ch/1", 8); p.Path != "/ch/1/eq/lg" || eqAdjust(p, 15, 3) != 15 {
		t.Fatal(p)
	}
	if p := eqParam("eq2", "/ch/2", 10); p.Path != "/ch/2/eq/4g" {
		t.Fatal(p)
	}
	if eqParam("eq", "/dca/1", 8).Path != "" {
		t.Fatal("DCA")
	}
}

func TestExtendedEQ(t *testing.T) {
	if nextEQ("pan") != "eq" || nextEQ("eq") != "eq2" || nextEQ("eq2") != "eq3" || nextEQ("eq3") != "eq" {
		t.Fatal("page cycle")
	}
	if eqParam("eq3", "/ch/9", 10).Path != "/ch/9/eq/2q" || eqParam("eq2", "/ch/9", 15).Path != "/ch/9/eq/on" {
		t.Fatal("mapping")
	}
	if nextEQType("/ch/9", "SHV", 1) != "SHV" || nextEQType("/aux/1", "SHV", 1) != "CUT" || nextEQType("/ch/9", "unknown", 1) != "" {
		t.Fatal("types")
	}
}
