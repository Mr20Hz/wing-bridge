package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Resolve USB product identity, never ALSA enumeration order. D0 is the MCU port.
func midiDevices(sys, dev string) (string, string, error) {
	cards, err := filepath.Glob(filepath.Join(sys, "card[0-9]*"))
	if err != nil {
		return "", "", err
	}
	var ext, xt []string
	for _, card := range cards {
		id := strings.TrimPrefix(filepath.Base(card), "card")
		p, err := filepath.EvalSymlinks(filepath.Join(card, "device"))
		if err != nil {
			continue
		}
		for {
			vendor, ve := os.ReadFile(filepath.Join(p, "idVendor"))
			product, pe := os.ReadFile(filepath.Join(p, "idProduct"))
			if ve == nil && pe == nil {
				identity := strings.ToLower(strings.TrimSpace(string(vendor)) + ":" + strings.TrimSpace(string(product)))
				node := filepath.Join(dev, "midiC"+id+"D0")
				if _, e := os.Stat(node); e == nil {
					switch identity {
					case "1397:00b6":
						ext = append(ext, node)
					case "1397:00b1":
						xt = append(xt, node)
					}
				}
				break
			}
			parent := filepath.Dir(p)
			if parent == p {
				break
			}
			p = parent
		}
	}
	if len(ext) != 1 || len(xt) != 1 {
		return "", "", fmt.Errorf("USB identity: found %d Extender and %d X-Touch MCU ports; need exactly one each", len(ext), len(xt))
	}
	return ext[0], xt[0], nil
}
func connectionExpired(now, started, last time.Time) bool {
	if last.IsZero() {
		return now.Sub(started) >= 10*time.Second
	}
	return now.Sub(last) >= 5*time.Second
}
