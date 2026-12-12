#!/usr/bin/env bash
set -euo pipefail
sudo systemctl stop wing-bridge
trap 'sudo systemctl start wing-bridge' EXIT
for dev in hw:3,0,0 hw:4,0,0; do
 echo "Testing $dev"
 for level in 0 3 6 9 12 9 6 3 0; do
  for ch in {0..7}; do
   printf -v byte '%02X' "$((ch*16+level))"
   amidi -p "$dev" -S "D0 $byte"
  done
  sleep 0.5
 done
 done
