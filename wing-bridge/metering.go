package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

type meterSample struct {
	db float64
	at time.Time
}
type meters struct {
	mu     sync.RWMutex
	values map[string]meterSample
}
type meterGroup struct {
	token        byte
	prefix       string
	count, words int
}

// Keep each UDP datagram below typical Ethernet MTU.
var meterGroups = []meterGroup{{0xa0, "ch", 40, 8}, {0xa1, "aux", 8, 8}, {0xa2, "bus", 16, 8}, {0xa3, "main", 4, 8}, {0xa4, "mtx", 8, 8}, {0xa5, "dca", 8, 4}}

func masterChannel(mode string, bus int) string {
	if mode == "send" {
		return fmt.Sprintf("/bus/%d", bus)
	}
	return "/main/1"
}

func meterFrame(payload []byte) []byte {
	b := []byte{0xdf, 0xd3}
	for _, v := range payload {
		b = append(b, v)
		if v == 0xdf {
			b = append(b, v)
		}
	}
	return append(b, 0xdf, 0xd1)
}
func meterRequest(g meterGroup, id byte) []byte {
	b := []byte{0xd4, 0, 0, 0, id, 0xdc, g.token}
	for i := 0; i < g.count; i++ {
		b = append(b, byte(i))
	}
	return meterFrame(append(b, 0xde))
}
func (m *meters) ingest(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	id := binary.BigEndian.Uint32(b)
	if id == 0 || id > uint32(len(meterGroups)) {
		return false
	}
	g := meterGroups[id-1]
	if len(b) != 4+2*g.words*g.count {
		return false
	}
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := 0; i < g.count; i++ {
		p := 4 + 2*(i*g.words+2)
		l := int16(binary.BigEndian.Uint16(b[p:]))
		r := int16(binary.BigEndian.Uint16(b[p+2:]))
		if r > l {
			l = r
		}
		m.values[fmt.Sprintf("/%s/%d", g.prefix, i+1)] = meterSample{float64(l) / 256, now}
	}
	return true
}
func (m *meters) get(path string) float64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v := m.values[path]
	if time.Since(v.at) > time.Second {
		return -128
	}
	return v.db
}

// Map WING levels to the controller LEDs. Intermediate steps are biased
// 3 dB earlier to make normal signal levels easier to see.
func meterLevel(db float64) byte {
	var level byte
	for _, t := range []float64{-72, -63, -51, -43, -35, -29, -24, -21, -15, -9, -3, 0} {
		if db >= t {
			level++
		}
	}
	return level
}

// setLayer is called only by the main event loop.
func (m *meters) setLayer(ip net.IP, paths []string, active map[int]context.CancelFunc) {
	wanted := map[int]bool{}
	for _, path := range paths {
		for i, g := range meterGroups {
			if strings.HasPrefix(path, "/"+g.prefix+"/") {
				wanted[i] = true
			}
		}
	}
	for i, cancel := range active {
		if !wanted[i] {
			cancel()
			delete(active, i)
		}
	}
	for i := range wanted {
		if _, ok := active[i]; !ok {
			ctx, cancel := context.WithCancel(context.Background())
			active[i] = cancel
			go m.run(ctx, ip, i)
		}
	}
}
func (m *meters) run(ctx context.Context, ip net.IP, group int) {
	for ctx.Err() == nil {
		if err := m.session(ctx, ip, group); err != nil && ctx.Err() == nil {
			log.Printf("Metering %s: %v; retry in 3s", meterGroups[group].prefix, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
func (m *meters) session(ctx context.Context, ip net.IP, group int) error {
	u, e := net.ListenUDP("udp4", nil)
	if e != nil {
		return e
	}
	defer u.Close()
	c, e := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), "2222"))
	if e != nil {
		return e
	}
	defer c.Close()
	port := u.LocalAddr().(*net.UDPAddr).Port
	// Drain native TCP responses without interfering with UDP reads.
	go func() {
		b := make([]byte, 4096)
		for {
			if _, e := c.Read(b); e != nil {
				return
			}
		}
	}()
	send := func(b []byte) error { c.SetWriteDeadline(time.Now().Add(time.Second)); _, e := c.Write(b); return e }
	if e = send(meterFrame([]byte{0xd3, byte(port >> 8), byte(port)})); e != nil {
		return e
	}
	if e = send(meterRequest(meterGroups[group], byte(group+1))); e != nil {
		return e
	}
	log.Printf("Metering %s: UDP port %d, native TCP connected", meterGroups[group].prefix, port)
	b := make([]byte, 4096)
	last, renew := time.Now(), time.Now()
	seen := false

	for ctx.Err() == nil {
		u.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, a, e := u.ReadFromUDP(b)
		if e == nil && a.IP.Equal(ip) && n >= 4 && binary.BigEndian.Uint32(b[:n]) == uint32(group+1) && ctx.Err() == nil && m.ingest(b[:n]) {
			last = time.Now()
			if !seen {
				log.Printf("Metering %s: valid UDP frames received", meterGroups[group].prefix)
				seen = true
			}
		}
		if time.Since(last) > 6*time.Second {
			return fmt.Errorf("no valid meter frames")
		}
		if time.Since(renew) > 2*time.Second {
			if e = send(meterRequest(meterGroups[group], byte(group+1))); e != nil {
				return e
			}
			renew = time.Now()
		}
	}
	return ctx.Err()
}
