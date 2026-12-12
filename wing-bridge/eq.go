package main

import (
	"math"
	"strings"
	"time"
)

func isEQ(m string) bool { return m == "eq" || m == "eq2" || m == "eq3" }
func eqBand(m string, i int) string {
	if i < 8 || i > 15 {
		return ""
	}
	b := []string{"l", "1", "2", ""}
	if m == "eq2" {
		b = []string{"3", "4", "h", ""}
	}
	return b[(i-8)/2]
}
func eqParam(m, ch string, i int) Param {
	if m == "eq3" && i >= 8 && i < 16 && (strings.HasPrefix(ch, "/ch/") || strings.HasPrefix(ch, "/aux/")) {
		if i < 14 {
			return Param{ch + "/eq/" + []string{"l", "1", "2", "3", "4", "h"}[i-8] + "q", .44, 10, .05}
		}
		return Param{ch + "/eq/" + []string{"leq", "heq"}[i-14], 0, 1, 1}
	}
	if m == "eq2" && i == 15 && (strings.HasPrefix(ch, "/ch/") || strings.HasPrefix(ch, "/aux/")) {
		return Param{ch + "/eq/on", 0, 1, 1}
	}
	b := eqBand(m, i)
	if b == "" || !(strings.HasPrefix(ch, "/ch/") || strings.HasPrefix(ch, "/aux/")) {
		return Param{}
	}
	if i%2 == 0 {
		return Param{ch + "/eq/" + b + "g", -15, 15, .5}
	}
	lo, hi := 20., 20000.
	if b == "l" {
		hi = 2000
	}
	if b == "h" {
		lo = 50
	}
	return Param{ch + "/eq/" + b + "f", lo, hi, 0}
}
func eqLabel(m string, i int) string {
	if m == "eq3" && i >= 8 && i < 16 {
		return []string{"Low Q", "1 Q", "2 Q", "3 Q", "4 Q", "High Q", "LowType", "Hi Type"}[i-8]
	}
	if m == "eq2" && i == 15 {
		return "EQ On"
	}
	b := eqBand(m, i)
	if b == "" {
		return ""
	}
	if b == "l" {
		b = "Low"
	}
	if b == "h" {
		b = "High"
	}
	if i%2 == 0 {
		return b + " Gain"
	}
	return b + " Freq"
}
func eqAdjust(p Param, v float64, d int) float64 {
	if p.Path == "" {
		return 0
	}
	if p.Step == 0 {
		return clamp(v*math.Pow(2, float64(d)/12), p.Min, p.Max)
	}
	return clamp(v+float64(d)*p.Step, p.Min, p.Max)
}
func eqModelOK(v Value) bool { return v.Text == "STD" && time.Since(v.At) < 2*time.Second }

func nextEQ(m string) string {
	switch m {
	case "eq":
		return "eq2"
	case "eq2":
		return "eq3"
	default:
		return "eq"
	}
}
func eqTypes(ch string) []string {
	if strings.HasPrefix(ch, "/aux/") {
		return []string{"PEQ", "SHV", "CUT"}
	}
	return []string{"PEQ", "SHV"}
}
func eqTypePath(p string) bool { return strings.HasSuffix(p, "/leq") || strings.HasSuffix(p, "/heq") }
func nextEQType(ch, current string, d int) string {
	a := eqTypes(ch)
	for i, v := range a {
		if v == current {
			return a[int(clamp(float64(i+d), 0, float64(len(a)-1)))]
		}
	}
	return ""
}
