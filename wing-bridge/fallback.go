package main

import "time"

const motorGuard = 700 * time.Millisecond
const fallbackQuiet = 180 * time.Millisecond
const fallbackDeadband = 48

type motorMark struct {
	at     time.Time
	target int
}
type fallbackState struct {
	switched, echo, manual time.Time
	anchor                 int
	anchored               bool
}

func (s *fallbackState) reset(now time.Time) { *s = fallbackState{switched: now} }
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// Conservative heuristic: never interpret motion during motor settling as manual.
func (s *fallbackState) accept(now time.Time, raw int, motor motorMark, expected int) bool {
	if now.Sub(s.switched) < motorGuard || (!motor.at.IsZero() && now.Sub(motor.at) < motorGuard) {
		s.echo = now
		s.anchored = false
		return false
	}
	if now.Sub(s.echo) < fallbackQuiet {
		s.echo = now
		return false
	}
	if now.Sub(s.manual) < 350*time.Millisecond {
		s.manual = now
		return true
	}
	if !s.anchored {
		s.anchor = expected
		s.anchored = true
	}
	if absInt(raw-s.anchor) < fallbackDeadband {
		return false
	}
	s.manual = now
	s.anchor = raw
	return true
}
