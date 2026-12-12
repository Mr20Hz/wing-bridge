package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestConnectionExpired(t *testing.T) {
	n := time.Now()
	if connectionExpired(n, n.Add(-9*time.Second), time.Time{}) || !connectionExpired(n, n.Add(-10*time.Second), time.Time{}) || connectionExpired(n, n, n.Add(-4*time.Second)) || !connectionExpired(n, n, n.Add(-5*time.Second)) {
		t.Fatal("timeout")
	}
}
func TestMidiIdentity(t *testing.T) {
	root := t.TempDir()
	sys := filepath.Join(root, "sys")
	dev := filepath.Join(root, "dev")
	os.MkdirAll(sys, 0755)
	os.MkdirAll(dev, 0755)
	add := func(id, vendor, pid, product string) {
		p := filepath.Join(root, "usb"+id)
		os.MkdirAll(p, 0755)
		os.WriteFile(filepath.Join(p, "product"), []byte(product), 0644)
		os.WriteFile(filepath.Join(p, "idVendor"), []byte(vendor+"\n"), 0644)
		os.WriteFile(filepath.Join(p, "idProduct"), []byte(pid+"\n"), 0644)
		iface := filepath.Join(p, "interface")
		os.MkdirAll(iface, 0755)
		card := filepath.Join(sys, "card"+id)
		os.MkdirAll(card, 0755)
		os.Symlink(iface, filepath.Join(card, "device"))
		os.WriteFile(filepath.Join(dev, "midiC"+id+"D0"), nil, 0644)
	}
	add("9", "1397", "00b6", "X-Touch-Ext")
	add("2", "1397", "00b1", "X-Touch")
	add("7", "1234", "00b6", "X-Touch-Ext")
	a, b, e := midiDevices(sys, dev)
	if e != nil || a != filepath.Join(dev, "midiC9D0") || b != filepath.Join(dev, "midiC2D0") {
		t.Fatalf("%s %s %v", a, b, e)
	}
	add("3", "1397", "00b1", "X-Touch")
	if _, _, e = midiDevices(sys, dev); e == nil {
		t.Fatal("ambiguous identity accepted")
	}
}
