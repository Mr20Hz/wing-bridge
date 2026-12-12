package main

import (
	"math"
	"time"
)

// One pending absolute target per WING gain endpoint. Never use an old reply
// as the base of an active gesture.
type gainGesture struct {
	target           float64
	moved, sent      time.Time
	dirty, confirmed bool
}

func (g *gainGesture) adjust(p Param, actual float64, d int, now time.Time) {
	if g.moved.IsZero() {
		g.target = actual
	}
	if d == 0 {
		return
	}
	step := p.Step
	if d > 0 {
		d = 1
	} else {
		d = -1
	}
	g.target = clamp(math.Round(g.target/step)*step+float64(d)*step, math.Ceil(p.Min/step)*step, math.Floor(p.Max/step)*step)
	g.moved = now
	g.dirty = true
	g.confirmed = false
}
func (g *gainGesture) due(now time.Time) bool {
	return g.dirty && now.Sub(g.sent) >= 20*time.Millisecond
}
func (g *gainGesture) markSent(now time.Time) { g.sent = now; g.dirty = false; g.confirmed = false }
func (g *gainGesture) reply(v Value) {
	if !g.dirty && !g.sent.IsZero() && !v.At.Before(g.sent) && v.Numeric && math.Abs(v.N-g.target) < 0.05 {
		g.confirmed = true
	}
}
func (g *gainGesture) finished(now time.Time) bool {
	return !g.dirty && g.confirmed && now.Sub(g.moved) >= 300*time.Millisecond
}
