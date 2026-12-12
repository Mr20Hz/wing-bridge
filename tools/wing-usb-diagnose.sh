#!/bin/bash
OUT="$(dirname "$(realpath "$0")")/wing-usb-diagnose.log"
{
 date
 echo '=== Service ==='; sudo journalctl -u wing-bridge -n 60 --no-pager
 echo '=== USB ==='; lsusb
 echo '=== MIDI ==='; amidi -l
 echo '=== by-id ==='; ls -l /dev/snd/by-id/
 echo '=== by-path ==='; ls -l /dev/snd/by-path/
 for c in /sys/class/sound/card[0-9]*; do
  echo "=== $c ==="
  udevadm info -a -p "$(readlink -f "$c")" | grep -E 'ATTRS\{(product|manufacturer|idVendor|idProduct|serial)\}'
 done
} 2>&1 | tee "$OUT"
echo "Log: $OUT"
