#!/bin/sh
set -eu
BROWSER=$(command -v chromium || command -v chromium-browser || true)
[ -n "$BROWSER" ] || { echo 'Chromium fehlt'; exit 1; }
exec "$BROWSER" --kiosk --no-first-run --disable-session-crashed-bubble --user-data-dir="$HOME/.local/share/wing-satellite/chromium" http://127.0.0.1:8088/
