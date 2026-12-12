package main

import (
	"testing"
	"time"
)

func TestGainGesture(t *testing.T) {
	n := time.Now()
	p := inputGain("/ch/1")
	p.Step = 0.5
	g := gainGesture{}
	g.adjust(p, 20, 1, n)
	g.markSent(n)
	g.adjust(p, 20, 1, n.Add(time.Millisecond))
	g.adjust(p, 20, 2, n.Add(2*time.Millisecond))
	if g.target != 21.5 || g.due(n.Add(19*time.Millisecond)) || !g.due(n.Add(20*time.Millisecond)) {
		t.Fatal(g)
	}
	g.reply(Value{N: 20.5, Numeric: true, At: n.Add(3 * time.Millisecond)})
	if g.confirmed {
		t.Fatal("stale reply")
	}
	g.markSent(n.Add(20 * time.Millisecond))
	g.reply(Value{N: 21.5, Numeric: true, At: n.Add(21 * time.Millisecond)})
	if !g.finished(n.Add(303 * time.Millisecond)) {
		t.Fatal(g)
	}
	g.adjust(p, 22, -100, n.Add(time.Second))
	if g.target != 21 {
		t.Fatal(g)
	}
}

func TestLocalGainGrid(t *testing.T) {
	p := inputGain("/ch/1")
	p.Step = 2.5
	g := gainGesture{}
	n := time.Now()
	g.adjust(p, 15, 1, n)
	if g.target != 17.5 {
		t.Fatal(g)
	}
	g.adjust(p, 15, 2, n)
	if g.target != 20 {
		t.Fatal(g)
	}
	g.adjust(p, 15, -1, n)
	if g.target != 17.5 {
		t.Fatal(g)
	}
	g = gainGesture{}
	g.adjust(p, 45, -1, n)
	if g.target != 42.5 {
		t.Fatal(g)
	}
}
