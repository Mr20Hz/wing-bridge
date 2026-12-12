package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

const selectionPath = "/$ctl/$stat/selidx"

// Only input channel indices are established; other groups remain local.
func nativeSelectionIndex(path string) int {
	var n int
	if _, err := fmt.Sscanf(path, "/ch/%d", &n); err == nil && n >= 1 && n <= 40 && path == fmt.Sprintf("/ch/%d", n) {
		return n
	}
	return 0
}

type selectionSync struct {
	path     string
	observed int
	pending  int
	until    time.Time
}

func (s *selectionSync) receive(n int, now time.Time) {
	if n < 1 || n > 76 {
		return
	}
	if s.pending != 0 && now.Before(s.until) && n != s.pending {
		return
	}
	s.pending = 0
	if n == s.observed {
		return
	}
	s.observed = n
	s.path = ""
	if n <= 40 {
		s.path = fmt.Sprintf("/ch/%d", n)
	}
}
func (s *selectionSync) press(path string, now time.Time) int {
	if path == "" {
		return 0
	}
	if s.path == path {
		s.path = ""
		return 0
	}
	s.path = path
	n := nativeSelectionIndex(path)
	if n != 0 {
		s.pending = n
		s.until = now.Add(500 * time.Millisecond)
	}
	return n
}

// WING enum replies carry a one-based display string and a zero-based absolute integer.
// Plain integer replies retain the documented one-based representation.
func selectionReplyIndex(v Value) int {
	if !v.Numeric {
		return 0
	}
	if v.Text != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v.Text))
		if err == nil && n >= 1 && n <= 76 {
			return n
		}
		return 0
	}
	if v.N >= 1 && v.N <= 76 && v.N == float64(int(v.N)) {
		return int(v.N)
	}
	return 0
}
