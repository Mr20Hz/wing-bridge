# Wing-satellite — RC1 baseline

- Bridge: 0.12.4.1 (Go, Raspberry Pi ARM64/ARMv7).
- Satellite: 0.12.3 (Python GTK3/Cairo).
- User confirmed functionality. Feature freeze until rehearsal feedback after 2026-12-16. Do not implement backlog without explicit approval.
- Original release archives in releases/ are immutable. Source trees are extracted without modification.
- Preserve existing configuration during installation. Extender left, X-Touch right. Bridge has priority over visualization; Satellite is passive via local WebSocket. Keep RTAExternalSource false by default.
- Run bridge tests with `cd wing-bridge && go test ./... && go vet ./...`. Build with CGO_ENABLED=0 GOOS=linux GOARCH=arm64 or GOARCH=arm GOARM=7. Validate Satellite with `python3 -m py_compile wing-satellite/wing-satellite.py` from repository root. Hardware validation must be reported separately.
- Do not change working SELECT synchronization, touch fallback, recording, or polling behavior without regression tests.
- See docs/BACKLOG.md and the original README in wing-bridge/.
