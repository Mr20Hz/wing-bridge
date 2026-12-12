package main

import (
	"testing"
	"time"
)

func TestSelectionSync(t *testing.T) {
	var s selectionSync
	now := time.Now()
	s.receive(8, now)
	if s.path != "/ch/8" {
		t.Fatal(s)
	}
	if s.press("/ch/9", now) != 9 {
		t.Fatal(s)
	}
	s.receive(8, now)
	if s.path != "/ch/9" {
		t.Fatal(s)
	}
	s.receive(9, now)
	s.press("/ch/9", now)
	s.receive(9, now)
	if s.path != "" {
		t.Fatal(s)
	}
	s.receive(10, now)
	if s.path != "/ch/10" {
		t.Fatal(s)
	}
}

func TestSelectionReplyIndex(t *testing.T) {
	for _, tc := range []struct {
		v    Value
		want int
	}{
		{Value{Text: "9", N: 8, Numeric: true}, 9},
		{Value{Text: "1", N: 0, Numeric: true}, 1},
		{Value{Text: "40", N: 39, Numeric: true}, 40},
		{Value{N: 9, Numeric: true}, 9},
		{Value{Text: "invalid", N: 8, Numeric: true}, 0},
	} {
		if got := selectionReplyIndex(tc.v); got != tc.want {
			t.Fatalf("%+v: got %d want %d", tc.v, got, tc.want)
		}
	}
	var s selectionSync
	now := time.Now()
	s.press("/ch/9", now)
	s.receive(selectionReplyIndex(Value{Text: "9", N: 8, Numeric: true}), now.Add(time.Second))
	if s.path != "/ch/9" {
		t.Fatal(s)
	}
}
