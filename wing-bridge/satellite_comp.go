package main

import (
	"fmt"
	"math"
	"time"
)

const (
	compPlotMin = -72
	compPlotMax = 12
)

type satCompSetting struct {
	Label, Value string
}

type satComp struct {
	Channel, Model string
	Ready, Enabled bool
	Threshold      float64
	Min, Max       int
	Curve          []float64
	Settings       []satCompSetting
}

func satCompPaths(mode, ch string) []string {
	// Keep the other page current so the curve and settings remain available
	// when DYN 2 is active. The control loop already polls the active page.
	other := nextComp(mode)
	var paths []string
	for i := range compPages[compPage(other)] {
		if path := compParam(other, ch, i+8).Path; path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func snapshotComp(cache map[string]Value, ch string, now, last time.Time) *satComp {
	c := &satComp{Channel: ch, Min: compPlotMin, Max: compPlotMax}
	if compParam("dyn", ch, 8).Path == "" {
		return c
	}
	if name := cache[ch+"/$name"].Text; name != "" {
		c.Channel = name
	} else if name := cache[ch+"/name"].Text; name != "" {
		c.Channel = name
	}
	model := cache[ch+"/dyn/mdl"]
	if !textFresh(model, now) {
		return c
	}
	c.Model = model.Text
	if c.Model != "COMP" {
		return c
	}

	values := make(map[string]float64, 10)
	for pageIndex, page := range compPages {
		for i, param := range page {
			value := cache[ch+"/dyn/"+param.Path]
			label := compLabels[pageIndex][i]
			formatted := "—"
			if freshNumeric(value, now, last) && value.N >= param.Min && value.N <= param.Max {
				values[param.Path] = value.N
				formatted = formatCompSetting(param.Path, value.N)
			}
			c.Settings = append(c.Settings, satCompSetting{Label: label, Value: formatted})
		}
	}
	on, onOK := values["on"]
	c.Enabled = onOK && on != 0
	threshold, thresholdOK := values["thr"]
	ratio, ratioOK := values["ratio"]
	gain, gainOK := values["gain"]
	mix, mixOK := values["mix"]
	knee, kneeOK := values["knee"]
	c.Ready = onOK && (!c.Enabled || (thresholdOK && ratioOK && gainOK && mixOK && kneeOK))
	if !c.Ready {
		return c
	}
	c.Threshold = threshold
	c.Curve = make([]float64, compPlotMax-compPlotMin+1)
	for i := range c.Curve {
		input := float64(compPlotMin + i)
		c.Curve[i] = input
		if c.Enabled {
			c.Curve[i] = compOutputDB(input, threshold, ratio, gain, mix/100, knee*2)
		}
	}
	return c
}

func formatCompSetting(path string, value float64) string {
	switch path {
	case "thr", "gain":
		return fmt.Sprintf("%+.1f dB", value)
	case "ratio":
		return fmt.Sprintf("%.3g:1", value)
	case "att", "rel", "hld":
		return fmt.Sprintf("%.4g ms", value)
	case "mix":
		return fmt.Sprintf("%g%%", value)
	case "on", "auto":
		if value != 0 {
			return "ON"
		}
		return "OFF"
	default:
		return fmt.Sprintf("%g", value)
	}
}

// compOutputDB models the static transfer. The WING exposes knee as a
// 0–5 index, so the plotted soft-knee width is estimated at 2 dB per step.
func compOutputDB(input, threshold, ratio, makeup, wet, kneeWidth float64) float64 {
	delta := input - threshold
	slopeChange := 1/ratio - 1
	reduction := slopeChange * math.Max(delta, 0)
	if kneeWidth > 0 && math.Abs(delta) < kneeWidth/2 {
		knee := delta + kneeWidth/2
		reduction = slopeChange * knee * knee / (2 * kneeWidth)
	}
	return input + 20*math.Log10(1-wet+wet*math.Pow(10, (reduction+makeup)/20))
}
