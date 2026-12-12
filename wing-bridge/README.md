# WING Bridge 0.9.5 – Integration
Pi 4, Extender links, X-Touch rechts, MCU USB, WING OSC UDP 2223. Ohne externe Go-Abhängigkeiten. Polling statt exklusiver OSC-Subscription.

## Installation
Beide Controller auf MCU/USB stellen, Mixing Station auf dem Pi beenden. `ls -l /dev/snd/midi*` und `amidi -l` (Paket alsa-utils) zur Zuordnung nutzen. `sudo sh install.sh`, dann `sudo nano /etc/wing-bridge/config.json`: IP und Raw-MIDI-Geräte eintragen. Möglichst stabile udev-Symlinks verwenden. `sudo systemctl start wing-bridge`; `journalctl -u wing-bridge -f`.
ReadOnly ist absichtlich true. Erst Anzeigen und Fader-Rückmeldung ohne Beschallung prüfen, danach ReadOnly auf false setzen und Dienst neu starten. Autostart: `sudo systemctl enable wing-bridge`.

## Mapping
Fader (nur bei Touch), Mute, Solo, lokales Select, Pan, F1–F8 Layer, Bank/Channel, Flip, Send (Channel links/rechts wählt Bus), EQ und EQ2, Dynamics. EQ/Dynamics-Pfade sind vorläufige Konfigurationskandidaten, müssen am Pult verifiziert werden; frische numerische Antwort ist Voraussetzung für Schreibzugriff. Gain und Insert sind noch nicht implementiert. Metering und Kanalfarben implementiert. Kein Webinterface, kein Recorder. REC unbelegt. LCD zeigt Kanalname und aktuellen Encoderwert. Sends on Fader auf Hardware mit 0.8.4 abgenommen; 0.8.5 entfernt Diagnoseausgaben. Kein Anspruch auf Live-Tauglichkeit. Fader-Kennlinie ist angenähert. Bei fehlender Antwort keine Schreibzugriffe auf den betroffenen Parameter. USB-Fehler führen zum Dienstneustart. Bei Layerwechsel Fader erst nach Synchronisation benutzen. Keine exklusiven OSC-Subscriptions.

## Build
`go test ./...`; `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o wing-bridge-arm64 .`; für 32 Bit `GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0 go build -o wing-bridge-armv7 .`.

Protokollreferenz: https://mediadl.musictribe.com/download/software/behringer/WING/WING%20Remote%20Protocols.pdf

## Release 0.8.5
Keine funktionalen Änderungen gegenüber 0.8.4. Touch-Schutz bleibt aktiv. Extender-Touch-Sensoren teilweise unzuverlässig (3/8 im Test); persistente USB-Zuordnung und vollständiger Metering-Layertest stehen aus. Im Send-Modus wählt der erste Encoder am X-Touch den Zielbus; Fader steuern Sends, Masterfader den Bus-Master.

## 0.9.1 – Standard EQ
Select an input or AUX channel on either surface. EQ (MCU 0x2b) toggles pages: Low, band 1, band 4, High; then bands 2 and 3. X-Touch encoder pairs edit gain and frequency. Extender retains pan. PAN exits. Faders retain normal channel level. Only fresh STD model replies permit EQ writes. Existing configuration is preserved; EQ mapping is built in. Q, bypass, other EQ models and output EQ are deferred. Hardware testing pending.

## 0.9.2
EQ uses MCU 0x2c, PLUGIN uses 0x2b. EQ cycles pages 1, 2, 3; entry from other modes starts on page 1. 150 ms duplicate press suppression. Page 2 encoder 8 controls EQ on/off by rotation. Page 3 encoders 1–6 control Low, 1–4, High Q; encoders 7–8 control low/high filter type (PEQ/SHV, plus CUT for AUX). Type names displayed; LED rings for string parameters depend on numeric feedback. Standard EQ only. Hardware test pending.

## 0.9.3
EQ pages reordered Low/1/2 and 3/4/High. DYN cycles COMP pages on X-Touch; Extender remains PAN. Page 1 threshold, ratio, attack, release, makeup, mix, knee, on. Page 2 hold, auto. COMP model only; no automatic model switching. Ratio numeric OSC as documented for COMP; hardware validation pending.

## 0.9.3.1
EQ gain step 0.5 dB; compressor makeup gain step 2.5 dB (5x). Other parameters unchanged.

## 0.9.4 – Gate
DYN cycles COMP page 1, COMP page 2, GATE, then COMP page 1. PAN exits. Gate page encoders: threshold, range, attack, hold, release, accent, ratio, on/off. Standard GATE model on input channels only; no model switching. Ratio uses OSC string, hold uses /hld per WING 3.0.5 channel table. Hardware validation pending. Gain steps from 0.9.3.1 retained.

## 0.9.5 – Integration
0.9.4 hardware acceptance confirmed by user, including gain steps. No new features. Reject non-finite numeric OSC feedback, guard empty channel mute/solo and invalid encoder ranges. Added regression tests for mode entry, freshness and motor queue cancellation. Existing historical release notes above describe their original test status. Polling remains four queries per 10 ms tick (up to 400 queries/s); physical MIDI throughput and end-to-end concurrency require hardware testing. A motor write already dequeued cannot be cancelled by cancelFader; hardware transition tests remain necessary. Reconnect and persistent USB mapping remain 0.10.

### 0.9.5.1 – experimental Extender touch fallback
Enabled by default for all eight Extender strips, including existing configs. Set `"DisableExtenderTouchFallback": true` to restore strict touch handling. X-Touch is unchanged. Untouched movement is ignored for 700 ms after a motor command or target change, with 180 ms quiet time after suppressed motion and a 48-unit deadband. This is heuristic, not a guarantee: slow or delayed motor feedback can be misclassified; manual movement during settling can be ignored. Test at low monitoring levels before use.

### 0.9.5.3 – Gain / WING-LIVE
GAIN (0x28) toggles global input preamp gain for both surfaces. PAN exits. Uses channel /in/set/$g with fresh LCL/A/B/C routing only; AUX/digital sources excluded. Nominal step 1 dB, hardware quantization may differ. Shared preamps affect all channels using that source. No phantom or digital trim changes.
REC (0x5f) starts WING-LIVE from STOP/READY; STOP (0x5d) stops recording only. REC LED follows fresh reported state. RecordingSDCard: 1 (default) or 2; existing config need not change. No playback or automatic start; no retry. Hardware validation pending.

### 0.9.5.4 – Gain / recording display
Gain uses 0.5 dB per event, without encoder acceleration; MCU wrap rings show gain from left to right. Recording time is polled from the configured WING-LIVE slot's `$stat/etime` (milliseconds) up to four times per second and displayed as HH MM SS on the X-Touch numeric display. Stale time shows dashes; stopped recorder clears the display. Hardware validation pending.

### 0.9.5.5 – Gain fix / universal wrap rings
Restore the previously working 1 dB gain increment, but limit each MIDI encoder event to one increment regardless of acceleration. All active rotary rings use left-to-right wrap mode, including PAN, EQ, dynamics, gate and send bus selection. Unsupported or stale parameters remain dark. Recording display unchanged. Hardware validation pending.

### 0.9.5.6
Restore 0.9.5.3 rotary delta handling and non-gain ring rendering. Retain gain wrap ring and recording time display. Hardware verification pending.

### 0.9.5.9
Based on 0.9.5.7, discards the direct source resolver from 0.9.5.8. Local gain uses a 2.5 dB grid; AES50 retains 0.5 dB (not hardware verified). One step per nonzero MIDI event, preserving accumulated targets and 20 ms send scheduling. Existing gain range is retained and rounded inward to the grid. Recording and other modes unchanged. Hardware validation pending.

### 0.9.5.10
In GAIN mode, push an individual V-Pot to toggle its channel between analog gain and digital trim. G/T prefixes identify the active parameter. Trim uses 0.1 dB per event, with a conservative -18 to +18 dB range. The gain grid from 0.9.5.9 is unchanged. Entering GAIN via its button resets all channel toggles. Switching parameters cancels any unsent target for that channel; no write is generated by the push itself. Hardware verification of trim OSC path and range is pending.

## 0.10.0 – Stability & Resilience
Based on hardware-accepted 0.9.5.10. No intentional mapping changes. Gain/trim tracing defaults off; set `DebugGain: true` in JSON for diagnostics. USB MCU D0 ports are discovered by USB product identity via sysfs at each startup, independently of ALSA card numbers. Missing/ambiguous identities fail closed. If actual USB descriptors differ, inspect `lsusb` and `cat /sys/class/sound/card*/id`; use `ManualMidiPaths: true` with verified stable device paths as an explicit override. Existing config is preserved. USB read/write errors and OSC loss trigger full process restart under systemd (5s retry, unlimited attempts). OSC initial timeout 10s after startup display; established timeout 5s, with restart also on resumed replies after a stale interval of 2s. No queued control actions are replayed. Restart resets UI to F1/PAN, clears cache, touch and gain state; recording is not automatically started or stopped. Native metering retains its own retry logic. Both controllers must be present. USB descriptor matching, unplug/replug, network interruption, motor settling and recording continuity need hardware acceptance. This is supervised session recovery, not seamless hotplug.

## 0.10.1 – USB identity fix
Match nearest USB device by VID:PID (1397:00b6 Extender, 1397:00b1 X-Touch), not product name. IDs verified from Raspberry Pi diagnostic log. D0 remains the MCU port. ManualMidiPaths must be false or omitted for automatic detection. Other recovery behavior unchanged. Hardware retest pending.

## 0.12.1 Satellite (experimental)
Based on 0.10.1. Optional, disabled by default. Install bridge as usual, then `sudo sh install-satellite.sh`, restart bridge. Run `wing-satellite` as the logged-in desktop user (not root). Chromium and a running graphical desktop are required. Close with Alt+F4. No automatic GUI startup yet. Loopback HTTP/WebSocket port 8088. Metering only; other modes show mode name and meters. Main metering adds a native subscription when enabled; main and other non-input meter groups still need hardware validation. No RTA or dynamics visualization yet. To revert, install 0.10.1 again; config field is ignored by older version. To disable telemetry set EnableSatellite false and restart bridge.

## 0.12.3 – Live RTA (experimental)
Native RTA stream only while Satellite EQ mode is active. Separate TCP/UDP session; existing meter sessions unchanged. GTK Satellite displays raw spectrum with provisional logarithmic bin placement and raw/256 scaling, not calibrated dBFS. Source status is polled, not synchronized to individual audio frames. Default is passive. Optional config `RTAExternalSource: true` enables one source write per input selection in EQ mode (not in ReadOnly mode). Enable ONLY when the console is manually locked; no automatic lock detection or lock control exists. Source writes are not automatically restored. Disable this option before unlocking the console. Browser fallback does not render RTA. Hardware integration untested.

## 0.12.4 – Native SELECT sync (experimental)
Input channels 1–40 synchronize via /$ctl/$stat/selidx. Other groups are local until index mapping is verified. Repeated SELECT clears local selection only; no undocumented zero is sent. Selection persists across layers. Satellite 0.12.3 is compatible. Keep RTAExternalSource false for passive RTA. Hardware confirmation pending.

## 0.12.4.1 – SELECT feedback index fix
Prefer numeric display string in WING selection replies over absolute enum index. Plain integer replies retain previous mapping. Hardware reply format remains to be confirmed.

## WING-LIVE playback

Playback uses the SD slot configured by `RecordingSDCard`. On the X-Touch, use
`<<` and `>>` while stopped to select a session. The Satellite shows the SD
recording list for five seconds and highlights the selection. The X-Touch
timecode display shows the first ten supported characters of the session name
when available. The list falls back to the recording timestamp or session
number if the WING does not return the names. The recording timer takes
priority while recording.

Press PLAY to start the selected session and STOP to end playback or recording.
The X-Touch PLAY LED lights while the WING reports active playback.
During playback, the Satellite displays the active session name and elapsed
time / total duration. Turn the jog wheel for jumps of one second per step. Card
writes are disabled in ReadOnly mode. Playback uses the WING's existing
routing and WING-LIVE playback settings. Verify session selection, display and
seeking on the console before using playback during a rehearsal.

## Satellite compressor view

The GTK Satellite and browser view show the selected input or AUX channel's
standard COMP on both DYN pages. The static input/output curve uses the current
threshold, ratio, makeup gain, mix and an estimated soft-knee width. Attack,
release, hold and auto are displayed as settings. Bypass shows unity. The
curve is a model of the settings and does not display live gain reduction.

## IEM bus shortcuts

On the X-Touch, the first four buttons directly beneath F1–F8 open Sends on
Faders for buses 1–4. From left to right the buttons are SHIFT (Bard),
OPTION (Freddy), READ/OFF (Tim), and WRITE (Hendrik).
The lit shortcut follows the active bus. The X-Touch FLIP button still exits
Sends on Faders, and the first X-Touch rotary still switches buses. The
Satellite shows the number and WING name of the current target bus, including
after rotary changes. The Satellite master meter follows that bus in Sends on
Faders and returns to Main on exit.

### Global inputs during playback

PLAY switches the WING global input to ALT before starting playback. STOP
returns it to MAIN. The Bridge also restores MAIN when it sees playback end
or the start times out. This uses the WING's existing Global Input Select
Enable channel mask. Set those channels' ALT sources to the matching
WING-LIVE returns on the console. If WING-LIVE's own Auto Play setting is
configured, use KEEP or ALT so it agrees with the Bridge.

### Satellite autostart on Raspberry Pi OS Desktop

After installing the Satellite, run these commands as the desktop user:

```sh
mkdir -p ~/.config/autostart
install -m 644 wing-satellite/wing-satellite.desktop ~/.config/autostart/
```

The Satellite starts fullscreen when that user's graphical session starts.
For startup without a manual login, enable Desktop Autologin on the Pi.
