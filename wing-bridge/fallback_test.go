package main

import (
	"testing"
	"time"
)

func TestFallback(t *testing.T) {
	n := time.Now()
	var s fallbackState
	s.reset(n)
	m := motorMark{n, 8000}
	if s.accept(n.Add(300*time.Millisecond), 5000, m, 8000) {
		t.Fatal("motor echo")
	}
	if s.accept(n.Add(time.Second), 8010, m, 8000) {
		t.Fatal("jitter")
	}
	if !s.accept(n.Add(1100*time.Millisecond), 7800, m, 8000) {
		t.Fatal("manual")
	}
	if !s.accept(n.Add(1200*time.Millisecond), 7700, m, 8000) {
		t.Fatal("continuous")
	}
	s.reset(n.Add(1250 * time.Millisecond))
	if s.accept(n.Add(1300*time.Millisecond), 7600, m, 8000) {
		t.Fatal("switch")
	}
}
