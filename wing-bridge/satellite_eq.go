package main

import (
	"strings"
	"time"
)

type satBand struct {
	F, G, Q float64
	Type    string
}
type satEQ struct {
	Model   string
	Enabled bool
	Bands   []satBand
	Ready   bool
}

func satEQPaths(ch string) []string {
	if !strings.HasPrefix(ch, "/ch/") && !strings.HasPrefix(ch, "/aux/") {
		return nil
	}
	p := ch + "/eq/"
	a := []string{p + "on", p + "leq", p + "heq"}
	for _, b := range []string{"l", "1", "2", "3", "4", "h"} {
		for _, k := range []string{"f", "g", "q"} {
			a = append(a, p+b+k)
		}
	}
	return a
}
func snapshotEQ(c map[string]Value, ch string, now, last time.Time) *satEQ {
	if len(satEQPaths(ch)) == 0 {
		return nil
	}
	p := ch + "/eq/"
	e := &satEQ{}
	m := c[p+"mdl"]
	if !textFresh(m, now) {
		return e
	}
	e.Model = m.Text
	if m.Text != "STD" {
		return e
	}
	on := c[p+"on"]
	if !freshNumeric(on, now, last) {
		return e
	}
	e.Enabled = on.N != 0
	for _, b := range []string{"l", "1", "2", "3", "4", "h"} {
		f, g, q := c[p+b+"f"], c[p+b+"g"], c[p+b+"q"]
		if !freshNumeric(f, now, last) || !freshNumeric(g, now, last) || !freshNumeric(q, now, last) || f.N <= 0 || q.N <= 0 {
			return e
		}
		t := "PEQ"
		if b == "l" || b == "h" {
			v := c[p+b+"eq"]
			if !textFresh(v, now) {
				return e
			}
			t = v.Text
			if t != "PEQ" && t != "SHV" {
				return e
			}
		}
		e.Bands = append(e.Bands, satBand{f.N, g.N, q.N, t})
	}
	e.Ready = true
	return e
}
