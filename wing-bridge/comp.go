package main

import (
	"math"
	"strings"
	"time"
)

func isComp(m string) bool { return m == "dyn" || m == "dyn2" }
func nextComp(m string) string {
	if m == "dyn" {
		return "dyn2"
	}
	return "dyn"
}
func compModelOK(v Value) bool { return v.Text == "COMP" && time.Since(v.At) < 2*time.Second }

var compPages = [][]Param{{{"thr", -60, 0, .5}, {"ratio", 1.1, 100, 0}, {"att", 0, 120, 1}, {"rel", 4, 4000, 0}, {"gain", -6, 12, 2.5}, {"mix", 0, 100, 1}, {"knee", 0, 5, 1}, {"on", 0, 1, 1}}, {{"hld", 1, 200, 1}, {"auto", 0, 1, 1}}}
var compLabels = [][]string{{"Thresh", "Ratio", "Attack", "Release", "Makeup", "Mix", "Knee", "Comp On"}, {"Hold", "Auto"}}

func compPage(m string) int {
	if m == "dyn2" {
		return 1
	}
	return 0
}
func compParam(m, ch string, i int) Param {
	a := compPages[compPage(m)]
	if i < 8 || i-8 >= len(a) || !(strings.HasPrefix(ch, "/ch/") || strings.HasPrefix(ch, "/aux/")) {
		return Param{}
	}
	p := a[i-8]
	p.Path = ch + "/dyn/" + p.Path
	return p
}
func compLabel(m string, i int) string {
	a := compLabels[compPage(m)]
	if i < 8 || i-8 >= len(a) {
		return ""
	}
	return a[i-8]
}
func compInteger(p string) bool {
	return strings.HasSuffix(p, "/on") || strings.HasSuffix(p, "/auto") || strings.HasSuffix(p, "/knee")
}
func compAdjust(p Param, v float64, d int) float64 {
	if strings.HasSuffix(p.Path, "/ratio") {
		a := []float64{1.1, 1.2, 1.3, 1.5, 1.7, 2, 2.5, 3, 3.5, 4, 5, 6, 8, 10, 20, 50, 100}
		j := 0
		for i, x := range a {
			if math.Abs(x-v) < math.Abs(a[j]-v) {
				j = i
			}
		}
		return a[int(clamp(float64(j+d), 0, float64(len(a)-1)))]
	}
	if strings.HasSuffix(p.Path, "/rel") {
		return clamp(v*math.Pow(1000, float64(d)/129), p.Min, p.Max)
	}
	return clamp(v+float64(d)*p.Step, p.Min, p.Max)
}
