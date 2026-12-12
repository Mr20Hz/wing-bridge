package main

import (
	"encoding/binary"
	"testing"
)

func TestDecodeRTA(t *testing.T) {
	b := make([]byte, 244)
	binary.BigEndian.PutUint32(b, 0x52544101)
	binary.BigEndian.PutUint16(b[4:], 0xf000)
	s := decodeRTA(b)
	if s == nil || s.Raw[0] != -4096 {
		t.Fatal(s)
	}
	if decodeRTA(b[:243]) != nil {
		t.Fatal("length")
	}
	b[0] = 0
	if decodeRTA(b) != nil {
		t.Fatal("id")
	}
}
