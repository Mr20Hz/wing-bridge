package main

import (
	"crypto/sha1"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed satellite.html
var satelliteHTML []byte

type satChannel struct {
	Path, Name           string
	Color                byte
	DB                   *float64
	Mute, Solo, Selected bool
}
type satSendBus struct {
	Number int
	Name   string
}

func snapshotSendBus(bus int, cache map[string]Value, now time.Time) *satSendBus {
	target := &satSendBus{Number: bus}
	path := fmt.Sprintf("/bus/%d", bus)
	for _, key := range []string{"/$name", "/name"} {
		value := cache[path+key]
		if name := strings.TrimSpace(value.Text); name != "" && textFresh(value, now) {
			target.Name = name
			break
		}
	}
	return target
}

type satFrame struct {
	Layer, Bank                        int
	Mode, Selected, Recording, Elapsed string
	Online                             bool
	Channels                           []satChannel
	RTA                                *satRTA          `json:",omitempty"`
	EQ                                 *satEQ           `json:",omitempty"`
	Playback                           *playbackOverlay `json:",omitempty"`
	NowPlaying                         *playbackStatus  `json:",omitempty"`
	Comp                               *satComp         `json:",omitempty"`
	SendBus                            *satSendBus      `json:",omitempty"`
}
type satellite struct{ latest atomic.Pointer[satFrame] }

func (s *satellite) serve() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" || r.Method != "GET" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(satelliteHTML)
	})
	mux.HandleFunc("/ws", s.ws)
	l, e := net.Listen("tcp", "127.0.0.1:8088")
	if e != nil {
		log.Printf("Satellite disabled: %v", e)
		return
	}
	log.Print("Satellite: http://127.0.0.1:8088")
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second, MaxHeaderBytes: 8192}
	log.Printf("Satellite HTTP: %v", srv.Serve(l))
}
func (s *satellite) ws(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || r.Header.Get("Sec-WebSocket-Version") != "13" || r.Header.Get("Origin") != "http://127.0.0.1:8088" {
		http.Error(w, "invalid upgrade", 400)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	decoded, e := base64.StdEncoding.DecodeString(key)
	if e != nil || len(decoded) != 16 {
		http.Error(w, "invalid key", 400)
		return
	}
	h, ok := w.(http.Hijacker)
	if !ok {
		return
	}
	c, b, e := h.Hijack()
	if e != nil {
		return
	}
	defer c.Close()
	c.SetWriteDeadline(time.Now().Add(time.Second))
	hash := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	b.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + base64.StdEncoding.EncodeToString(hash[:]) + "\r\n\r\n")
	if b.Flush() != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var buf [1024]byte
		for {
			if _, e := c.Read(buf[:]); e != nil {
				return
			}
		}
	}()
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			f := s.latest.Load()
			if f == nil {
				continue
			}
			p, e := json.Marshal(f)
			if e != nil || len(p) > 65535 {
				continue
			}
			header := []byte{0x81, byte(len(p))}
			if len(p) >= 126 {
				header = []byte{0x81, 126, byte(len(p) >> 8), byte(len(p))}
			}
			c.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
			if _, e = c.Write(append(header, p...)); e != nil {
				return
			}
		}
	}
}
func satSnapshot(m *meters, cache map[string]Value, paths []string, layer, bank, sel int, mode, recBase string, lastReply time.Time) *satFrame {
	now := time.Now()
	f := &satFrame{Layer: layer + 1, Bank: bank, Mode: mode, Online: !lastReply.IsZero() && now.Sub(lastReply) < 2*time.Second, Channels: make([]satChannel, len(paths))}
	if sel >= 0 && sel < len(paths) {
		f.Selected = paths[sel]
	}
	if textFresh(cache[recBase+"/$stat/state"], now) {
		f.Recording = cache[recBase+"/$stat/state"].Text
		f.Elapsed = strings.TrimSpace(recordingDigits(cache[recBase+"/$stat/state"], cache[recBase+"/$stat/etime"], now))
	}
	if f.Online && isEQ(mode) {
		f.EQ = snapshotEQ(cache, f.Selected, now, lastReply)
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for i, p := range paths {
		ch := satChannel{Path: p, Color: 7, Selected: i == sel && p != ""}
		if p != "" {
			ch.Name = cache[p+"/$name"].Text
			if ch.Name == "" {
				ch.Name = cache[p+"/name"].Text
			}
			if ch.Name == "" {
				ch.Name = strings.TrimPrefix(p, "/")
			}
			v, ok := cache[p+"/$col"]
			if !ok {
				v = cache[p+"/col"]
			}
			if v.Numeric {
				ch.Color = wingColor(int(v.N))
			}
			ch.Mute = freshNumeric(cache[p+"/mute"], now, lastReply) && cache[p+"/mute"].N != 0
			ch.Solo = freshNumeric(cache[p+"/$solo"], now, lastReply) && cache[p+"/$solo"].N != 0
			if v, ok := m.values[p]; ok && now.Sub(v.at) < time.Second && f.Online {
				db := v.db
				ch.DB = &db
			}
		}
		f.Channels[i] = ch
	}
	return f
}
