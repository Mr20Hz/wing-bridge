#!/usr/bin/env bash
set -euo pipefail
IP=${1:-192.168.178.22}
if ! command -v tcpdump >/dev/null; then
  echo 'Bitte zuerst installieren: sudo apt-get install tcpdump' >&2
  exit 1
fi
sudo -v
echo '30 Sekunden Mitschnitt. Bitte jetzt Signal auf Kick und Bass geben.'
rc=0
sudo timeout -s INT 30 tcpdump -i any -nn -s 0 -U -w - "host $IP and (tcp port 2222 or (udp and not port 2223))" > wing-meter-capture.pcap || rc=$?
if [[ $rc != 0 && $rc != 124 ]]; then exit "$rc"; fi
ls -lh wing-meter-capture.pcap
