#!/bin/sh
set -eu
cd "$(dirname "$0")"
install -d /opt/wing-bridge /etc/wing-bridge
case $(uname -m) in aarch64) BIN=wing-bridge-arm64;; armv7l) BIN=wing-bridge-armv7;; *) echo 'Unsupported architecture'; exit 1;; esac
install -m755 "$BIN" /opt/wing-bridge/wing-bridge
[ -f /etc/wing-bridge/config.json ] || install -m644 config.json /etc/wing-bridge/config.json
install -m644 wing-bridge.service /etc/systemd/system/
systemctl daemon-reload
