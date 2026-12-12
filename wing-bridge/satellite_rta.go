package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"
)

type rtaSample struct {
	Raw [120]int16
	At  time.Time
}
type satRTA struct {
	Raw         [120]int16
	Source      int
	SourceKnown bool
	Tap         string
}
type rtaStream struct {
	latest atomic.Pointer[rtaSample]
	cancel context.CancelFunc
	done   chan struct{}
}

func decodeRTA(b []byte) *rtaSample {
	if len(b) != 244 || binary.BigEndian.Uint32(b) != 0x52544101 {
		return nil
	}
	s := &rtaSample{At: time.Now()}
	for i := range s.Raw {
		s.Raw[i] = int16(binary.BigEndian.Uint16(b[4+2*i:]))
	}
	return s
}

// Called only by the main event loop; never waits for network I/O.
func (r *rtaStream) active(on bool, ip net.IP) {
	if !on {
		if r.cancel != nil {
			r.cancel()
			r.cancel = nil
		}
		r.latest.Store(nil)
		return
	}
	if r.cancel != nil {
		return
	}
	if r.done != nil {
		select {
		case <-r.done:
		default:
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	r.done = make(chan struct{})
	done := r.done
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			_ = r.session(ctx, ip)
			r.latest.Store(nil)
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
}
func (r *rtaStream) session(ctx context.Context, ip net.IP) error {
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
	go io.Copy(io.Discard, c)
	send := func(b []byte) error {
		c.SetWriteDeadline(time.Now().Add(time.Second))
		n, e := c.Write(b)
		if e == nil && n != len(b) {
			return io.ErrShortWrite
		}
		return e
	}
	p := u.LocalAddr().(*net.UDPAddr).Port
	if e = send(meterFrame([]byte{0xd3, byte(p >> 8), byte(p)})); e != nil {
		return e
	}
	req := meterFrame([]byte{0xd4, 0x52, 0x54, 0x41, 1, 0xdc, 0xaa, 0xde})
	last := time.Now()
	renew := time.Time{}
	b := make([]byte, 4096)
	for ctx.Err() == nil {
		if time.Since(renew) >= 2*time.Second {
			if e = send(req); e != nil {
				return e
			}
			renew = time.Now()
		}
		u.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
		n, a, e := u.ReadFromUDP(b)
		if e == nil && a.IP.Equal(ip) && ctx.Err() == nil {
			if s := decodeRTA(b[:n]); s != nil {
				r.latest.Store(s)
				last = s.At
			}
		}
		if time.Since(last) > 6*time.Second {
			return fmt.Errorf("RTA timeout")
		}
	}
	return nil
}
func (r *rtaStream) snapshot(cache map[string]Value, now, last time.Time) *satRTA {
	s := r.latest.Load()
	if s == nil || now.Sub(s.At) > time.Second {
		return nil
	}
	v := cache["/cfg/rta/$src"]
	t := cache["/cfg/rta/$tap"]
	out := &satRTA{Raw: s.Raw}
	if freshNumeric(v, now, last) && v.N >= 0 && v.N <= 76 {
		out.Source = int(v.N)
		out.SourceKnown = true
	}
	if textFresh(t, now) {
		out.Tap = t.Text
	}
	return out
}
