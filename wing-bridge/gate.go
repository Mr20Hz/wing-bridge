package main

import (
	"math"
	"strings"
	"time"
)

func isGate(m string) bool { return m == "gate" }
func nextDynamics(m string) string {
	if m == "dyn2" {
		return "gate"
	}
	return nextComp(m)
}

var gateParams = []Param{{"thr", -80, 0, .5}, {"range", 3, 60, .5}, {"att", 0, 120, 1}, {"hld", 1, 200, 1}, {"rel", 4, 4000, 0}, {"acc", 0, 100, 5}, {"ratio", 0, 4, 1}, {"on", 0, 1, 1}}
var gateLabels = []string{"Thresh", "Range", "Attack", "Hold", "Release", "Accent", "Ratio", "Gate On"}
var gateRatios = []string{"1:1.5", "1:2", "1:3", "1:4", "GATE"}

func gateParam(ch string, i int) Param {
	if i < 8 || i >= 16 || !strings.HasPrefix(ch, "/ch/") {
		return Param{}
	}
	p := gateParams[i-8]
	p.Path = ch + "/gate/" + p.Path
	return p
}
func gateLabel(i int) string {
	if i < 8 || i >= 16 {
		return ""
	}
	return gateLabels[i-8]
}
func gateModelOK(v Value) bool { return v.Text == "GATE" && time.Since(v.At) < 2*time.Second }
func gateAdjust(p Param, v float64, d int) float64 {
	if strings.HasSuffix(p.Path, "/rel") {
		return clamp(v*math.Pow(1000, float64(d)/129), p.Min, p.Max)
	}
	return clamp(v+float64(d)*p.Step, p.Min, p.Max)
}
func gateRatioIndex(v string) int {
	for i, s := range gateRatios {
		if strings.EqualFold(v, s) {
			return i
		}
	}
	return -1
}
func nextGateRatio(v string, d int) string {
	i := gateRatioIndex(v)
	if i < 0 {
		return ""
	}
	return gateRatios[int(clamp(float64(i+d), 0, 4))]
}
