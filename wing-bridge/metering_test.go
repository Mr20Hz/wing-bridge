package main

import (
	"encoding/binary"
	"testing"
)

func TestMeterPacket(t *testing.T) {
	m := &meters{values: map[string]meterSample{}}
	b := make([]byte, 644)
	binary.BigEndian.PutUint32(b, 1)
	v := int16(-12 * 256)
	binary.BigEndian.PutUint16(b[8:], uint16(v))
	v = -20 * 256
	binary.BigEndian.PutUint16(b[10:], uint16(v))
	if !m.ingest(b) || m.get("/ch/1") != -12 {
		t.Fatal("decode")
	}
	if m.ingest(b[:20]) {
		t.Fatal("truncated")
	}
	if meterLevel(-128) != 0 || meterLevel(0) != 12 {
		t.Fatal("scale")
	}
}

func TestMeterScale(t *testing.T) {
	for _, tc := range []struct {
		db   float64
		want byte
	}{{-128, 0}, {-72, 1}, {-40, 4}, {-26, 6}, {-18, 8}, {-12, 9}, {-6, 10}, {-3, 11}, {0, 12}} {
		if got := meterLevel(tc.db); got != tc.want {
			t.Errorf("%v dB: got %d want %d", tc.db, got, tc.want)
		}
	}
}
