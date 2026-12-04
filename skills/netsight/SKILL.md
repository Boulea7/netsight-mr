---
name: netsight
description: Install, launch, pair, and deploy NetSight MR (v0.3: the PICO Space Pro ComputerPanel paired with the netdeck-bridge companion — host:read sessions, POST /api/v1/pair/revoke, one-time media tickets, loopback-secure defaults — plus live LAN discovery and Home Assistant / Matter / Mi Home miIO / ONVIF RTSP / Smart TV / SSH-ADB-WOL protocol hubs, an optional Web client, and the Spatial Compose APK) in one command. Use when the user asks to set up NetSight MR, pair the headset panel with their computer bridge, scan their LAN in mixed reality, pair smart home hubs or IP cameras, stream live RTSP/Mac displays into Space Pro, or deploy dev.netsight.mr.
---

# NetSight MR — AI Agent Turnkey Operations Skill

Use this skill to take a user from a fresh checkout of `netsight-mr` to a **live, real-protocol Mixed Reality CyberDeck** on **PICO Space Pro** (and/or WebSpatial React 2.0) with zero fake demos and zero secret leaks.

> Full API & schema reference: [`docs/PROTOCOL.md`](../../docs/PROTOCOL.md)

## Hard Safety & Privacy Rules

1. **Zero Secret Leaks:** Never print, log, echo, or commit bearer tokens, Home Assistant LLATs, 32-hex Mi Home `miIO` tokens, ONVIF camera passwords, TV client keys, or personal LAN IPs into chat output, repo files, or screenshots. Pass secrets via environment variables; `netdeck-bridge` persists them in `~/.config/netsight-bridge/credentials.json` (`chmod 0600`) and redacts them from `GET /api/v1/hubs`.
2. **Explicit Confirmation for Tier-3 & Device Writes:** Always ask the user for explicit approval before executing Tier-3 System/Destructive actions (`lock-screen`, door locks, TV power off, ADB reboot, or custom SSH commands) or modifying physical smart-home state.
3. **Zero Toy Fallbacks:** NetSight MR v0.3.2 is 100% live-only. Never invoke legacy mock flags or synthetic grid modes (none exist). If a device has no real video feed or requires credentials, report its truthful `onboarding_status` (`LIVE_READY`, `PAIRING_REQUIRED`, or `CONFIGURED`).
4. **Preserve Wireless Space Pro Tunnels:** When running `adb`, check `adb devices -l` first and pass `-s <serial>` if multiple transports are active. Prefer `spacepro netdeck tunnel` / `ssh -R` or wireless TCP ADB over overwriting active wireless reverse ports. Never run `rm -rf`.

---

## Prerequisites Check

Verify host toolchains before building:

```bash
go version          # Go 1.26+ required for bridge/
java -version       # JDK 21 required for android/ Gradle build
node -v && npm -v   # Node 22+ required for web/ (optional if Android-only)
command -v spacepro adb ffmpeg m1ddc ddcutil || true
```

- `ffmpeg` (optional): enables continuous macOS AVFoundation live screen capture & RTSP/FLV relay transcoding.
- `m1ddc` (macOS Apple Silicon) or `ddcutil` (Linux) (optional): enables hardware DDC/CI external monitor brightness control.
- `spacepro` (optional, from `pico-space-pro-kit`): streamlines wireless Space Pro tunneling and `spacepro netdeck` management.

---

## 1. One-Command Build, Live LAN Launch & Space Pro Deploy

Run this from the repository root of `netsight-mr` to build `netdeck-bridge`, start live LAN discovery on `:9477`, forward `:9477` to PICO Space Pro loopback, build the 16 KB aligned `arm64-v8a` Release APK, install it, and launch NetSight MR on the headset:

```bash
set -euo pipefail

# 1) Build Go live multi-protocol bridge
(cd bridge && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/netdeck-bridge ./cmd/netdeck-bridge)

# 2) Start netdeck-bridge (:9477) if not already healthy.
#    v0.3 defaults to loopback 127.0.0.1:9477, which is exactly what the
#    adb reverse / ssh -R tunnel below reaches. Add "-listen :9477" only for
#    direct LAN pairing (the startup log prints a non-loopback warning).
#    Add "-discovery=false -mdns=false" for a host-metrics-only bridge.
if ! curl -fsS http://127.0.0.1:9477/api/v1/health >/dev/null 2>&1; then
  if command -v spacepro >/dev/null 2>&1; then
    spacepro netdeck run --daemon-bin "$PWD/bridge/bin/netdeck-bridge" --detach
  else
    nohup "$PWD/bridge/bin/netdeck-bridge" >/tmp/netdeck-bridge.log 2>&1 &
    for _ in $(seq 1 20); do
      curl -fsS http://127.0.0.1:9477/api/v1/health >/dev/null 2>&1 && break
      sleep 0.25
    done
  fi
fi

# 3) Forward :9477 into PICO Space Pro loopback (enables 1-tap POST /api/v1/pair/auto;
#    v0.3 auto-pair defaults to the narrow host:read scope)
if command -v spacepro >/dev/null 2>&1; then
  spacepro netdeck tunnel --port 9477
elif command -v adb >/dev/null 2>&1; then
  adb reverse tcp:9477 tcp:9477
fi

# 4) Build an installable Release APK (arm64-v8a, 16KB ELF) + install + launch.
#    Plain `assembleRelease` now emits app-release-unsigned.apk for Vibe Lab cloud
#    signing; the local side-load switch signs with the Android debug keystore and
#    produces app-release.apk. Real-device install is a user-authorized step.
(cd android && ./gradlew :app:assembleRelease -Pvibelab.localDebugSigning=true --no-daemon)
if command -v adb >/dev/null 2>&1 && adb get-state >/dev/null 2>&1; then
  adb install -r android/app/build/outputs/apk/release/app-release.apk
  adb shell am start -n dev.netsight.mr/.platform.LaunchActivity
fi
```

> **Unpair / revoke:** the panel calls `POST /api/v1/pair/revoke` with its Bearer token before clearing local credentials. From a shell, revoke the session you hold (the endpoint revokes only the presented token):
> ```bash
> curl -fsS -X POST http://127.0.0.1:9477/api/v1/pair/revoke -H "Authorization: Bearer ${NETSIGHT_TOKEN}"
> ```
> Media/WS URLs that cannot send headers use a one-time ticket (`POST /api/v1/pair/ticket`) instead of the legacy long-lived `?token=` query.

> **Note for Wireless SSH Reverse Tunnel (`spacepro-sshd`):** If forwarding over SSH instead of ADB, run `ssh -fN -R 9477:127.0.0.1:9477 spacepro` (or `spacepro netdeck tunnel --mode ssh --port 9477`). On the headset, NetSight MR automatically probes `http://127.0.0.1:9477/api/v1/health` and offers **1-Tap Auto-Pair**.

---

## 2. Loopback Auto-Pair & Live LAN Discovery

Acquire a local loopback session token (kept strictly in shell memory — never printed) and run a real 5-engine LAN discovery sweep (mDNS + SSDP + ONVIF WS-Discovery + ARP/OUI + bounded 14-port TCP probe):

```bash
set -euo pipefail

# Verify bridge health (must report mode:"live" and auto_pair_available:true on loopback)
curl -fsS http://127.0.0.1:9477/api/v1/health | python3 -m json.tool

# Loopback 1-tap auto-pair (strictly rejected with 403 from non-loopback LAN hosts).
# The agent workflow needs LAN discovery, so explicitly opt into the broad scope set;
# the headset ComputerPanel omits host_only and gets the fail-closed host:read session.
NETSIGHT_TOKEN="$(
  curl -fsS -X POST http://127.0.0.1:9477/api/v1/pair/auto \
    -H 'Content-Type: application/json' \
    -d '{"client_name":"ai-agent","platform":"cli","host_only":false}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["token"])'
)"

# Trigger live LAN scan and display a clean readiness summary
curl -fsS -X POST http://127.0.0.1:9477/api/v1/discovery/scan \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"timeout_ms":3500,"probe_ports":true}' \
| python3 -c '
import json, sys
d = json.load(sys.stdin)
print("Counts:", d["counts"])
for dev in d["devices"]:
    print(f"- [{dev[\"onboarding_status\"]}] {dev[\"id\"]} | {dev[\"name\"]} ({dev[\"kind\"]}, proto={dev[\"protocol\"]}, video={dev[\"has_video\"]})")
    if dev.get("pairing_hint"):
        print(f"    hint: {dev[\"pairing_hint\"]}")
'
```

If using `spacepro` CLI directly:

```bash
spacepro netdeck status --json
spacepro netdeck discover --json
```

---

## 3. Pair Stage-2 Protocol Hubs (Home Assistant, Matter, Mi Home, ONVIF, Smart TVs, Compute)

Ask the user for the target endpoint and credentials (stored only in env vars for the request; persisted `0600` in `~/.config/netsight-bridge/credentials.json` on success). All hub mutations require `Authorization: Bearer ${NETSIGHT_TOKEN}` (`config:write` scope).

### Home Assistant (REST + `/api/websocket`, Cameras, Auto-Detects `ha_xiaomi_home` & Matter)

```bash
# Required env vars: HA_URL (e.g. http://homeassistant.local:8123), HA_TOKEN (Long-Lived Access Token)
python3 - <<'PY' | curl -fsS -X POST http://127.0.0.1:9477/api/v1/hubs/home-assistant \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" -H 'Content-Type: application/json' --data-binary @-
import json, os
print(json.dumps({"url": os.environ["HA_URL"], "token": os.environ["HA_TOKEN"]}))
PY
```

### Matter Server (`python-matter-server` / `matter.js` `:5580`)

```bash
# Required env var: MATTER_WS_URL (e.g. ws://matter-hub.local:5580/ws)
python3 - <<'PY' | curl -fsS -X POST http://127.0.0.1:9477/api/v1/hubs/matter \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" -H 'Content-Type: application/json' --data-binary @-
import json, os
print(json.dumps({"ws_url": os.environ["MATTER_WS_URL"]}))
PY
```

### Mi Home (`miIO` Local UDP `54321`, AES-128-CBC)

```bash
# Required env vars: MIIO_IP, MIIO_TOKEN (exact 32-hex device token); optional: MIIO_NAME, MIIO_MODEL
python3 - <<'PY' | curl -fsS -X POST http://127.0.0.1:9477/api/v1/hubs/miio \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" -H 'Content-Type: application/json' --data-binary @-
import json, os
print(json.dumps({
    "name": os.environ.get("MIIO_NAME", ""),
    "ip": os.environ["MIIO_IP"],
    "token": os.environ["MIIO_TOKEN"],
    "model": os.environ.get("MIIO_MODEL", ""),
}))
PY
```

### ONVIF / RTSP IP Cameras (Clock-Skew-Safe WS-Security Digest + PTZ + HW Stream)

```bash
# Option A: Full ONVIF auto-probe (discovers RTSP StreamUri, SnapshotUri & PTZ automatically)
# Required env vars: CAM_HOST, CAM_USER, CAM_PASS; optional: CAM_NAME, CAM_PORT (default 80)
python3 - <<'PY' | curl -fsS -X POST http://127.0.0.1:9477/api/v1/hubs/onvif \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" -H 'Content-Type: application/json' --data-binary @-
import json, os
print(json.dumps({
    "name": os.environ.get("CAM_NAME", ""),
    "host": os.environ["CAM_HOST"],
    "port": int(os.environ.get("CAM_PORT", "80")),
    "username": os.environ.get("CAM_USER", ""),
    "password": os.environ.get("CAM_PASS", ""),
}))
PY

# Option B: Direct RTSP URL (pass CAM_RTSP_URL instead of probing SOAP)
# {"name": "Studio Cam", "host": "camera.local", "rtsp_url": "rtsp://camera.local:554/stream1"}
```

### Smart TVs & Audio (`webos` | `tizen` | `chromecast` | `airplay`)

For **LG webOS** (`:3000`) and **Samsung Tizen** (`:8001`), tell the user to click **Allow / Accept** on the TV screen when the pairing prompt appears; `netdeck-bridge` persists the returned `client_key` / `token` automatically.

```bash
# Required env vars: TV_PROTO (webos|tizen|chromecast|airplay), TV_HOST; optional: TV_NAME, TV_MAC
python3 - <<'PY' | curl -fsS -X POST http://127.0.0.1:9477/api/v1/hubs/tv \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" -H 'Content-Type: application/json' --data-binary @-
import json, os
print(json.dumps({
    "name": os.environ.get("TV_NAME", ""),
    "protocol": os.environ["TV_PROTO"],
    "host": os.environ["TV_HOST"],
    "mac": os.environ.get("TV_MAC", ""),
}))
PY
```

### Compute Hosts (`ssh` | `adb` | `wol`)

SSH hosts authenticate exclusively through the local `SSH_AUTH_SOCK` agent and `~/.ssh/known_hosts` (no passwords/private keys accepted).

```bash
# Required env vars: COMP_PROTO (ssh|adb|wol), COMP_HOST (or COMP_MAC for wol); optional: COMP_USER, COMP_NAME
python3 - <<'PY' | curl -fsS -X POST http://127.0.0.1:9477/api/v1/hubs/compute \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" -H 'Content-Type: application/json' --data-binary @-
import json, os
print(json.dumps({
    "name": os.environ.get("COMP_NAME", ""),
    "protocol": os.environ["COMP_PROTO"],
    "host": os.environ.get("COMP_HOST", ""),
    "user": os.environ.get("COMP_USER", ""),
    "mac": os.environ.get("COMP_MAC", ""),
}))
PY
```

### Verify Paired Hubs (Secret-Redacted)

```bash
curl -fsS http://127.0.0.1:9477/api/v1/hubs \
  -H "Authorization: Bearer ${NETSIGHT_TOKEN}" | python3 -m json.tool
```

---

## 4. Optional: Launch WebSpatial React 2.0 HUD & Stream Relays

To run the WebSpatial React 2.0 spatial web client alongside `netdeck-bridge`:

```bash
cd web && npm ci && npm run dev
# Open http://127.0.0.1:5173/ (auto-probes 127.0.0.1:9477 and supports 1-tap loopback auto-pair + WHEP WebRTC)
```

To bind an OBS HTTP-FLV feed or standalone RTSP feed directly via bridge CLI flags:

```bash
./bridge/bin/netdeck-bridge \
  --listen :9477 \
  --flv-url "http://127.0.0.1:13342/test.flv" --flv-device local-host \
  --rtsp-url "rtsp://camera.local:554/stream1" --rtsp-device camera-rtsp
```

---

## 5. Execute Safe Actions & Inspect Live Video

- **Tier 1 / Tier 2 execution** (e.g., refresh host telemetry, toggle media, adjust DDC brightness):
  ```bash
  curl -fsS -X POST http://127.0.0.1:9477/api/v1/actions/execute \
    -H "Authorization: Bearer ${NETSIGHT_TOKEN}" \
    -H 'Content-Type: application/json' \
    -d '{"device_id":"local-host","action_id":"display-info"}'
  ```
- **Tier 3 System / Destructive execution (requires explicit user confirmation FIRST):**
  1. Request single-use confirmation challenge: `POST /api/v1/actions/confirm` with `{"device_id":"...","action_id":"..."}` → returns `confirm_token` (`hold_ms: 1500`).
  2. Re-submit `POST /api/v1/actions/execute` including `"confirm_token": "<token>"`.
- **Verify real video frame (never returns fake JPEG):**
  ```bash
  curl -fsS -o /tmp/netsight-snap.jpg \
    -H "Authorization: Bearer ${NETSIGHT_TOKEN}" \
    "http://127.0.0.1:9477/api/v1/devices/local-host/snapshot.jpg"
  ```

---

## 6. Troubleshooting

| Symptom | Root Cause & Fix |
| :--- | :--- |
| `403 loopback_required` on `/api/v1/pair/auto` | Client connected over LAN IP instead of loopback. Either set up `:9477` reverse tunnel (`spacepro netdeck tunnel --port 9477` / `adb reverse tcp:9477 tcp:9477`) OR pair using the 6-digit code printed (masked) in the bridge startup log via `POST /api/v1/pair/claim`. |
| `403 insufficient_scope` (`required_scope` in body) | The token is valid but too narrow — v0.3 panel sessions default to `host:read`. The panel must keep the session and show the version/permission-mismatch state (do not clear pairing); for an agent/CLI discovery workflow, re-run loopback auto-pair with `"host_only": false`, or have the user update the companion/panel. A `401 unauthorized` is the only case that means the session is dead and must be re-paired. |
| `POST /api/v1/pair/revoke` or unpair leaves the token working | Revoke is self-service and must be called with the same Bearer token being discarded; it deletes the persisted session. Calling it without auth or with another session's token cannot revoke anything. |
| Release build has no `app-release.apk` | Plain `./gradlew :app:assembleRelease` now emits `app-release-unsigned.apk` (Vibe Lab cloud signs). For local `adb install`, add `-Pvibelab.localDebugSigning=true` to produce the debug-signed `app-release.apk`. |
| `503 video_source_unavailable` on `local-host` | macOS **Screen Recording** permission is not granted to Terminal / `netdeck-bridge`, or `ffmpeg` is missing. Grant Screen Recording in System Settings → Privacy & Security and restart the bridge. |
| `404 no_video_source` on a device | Expected truthful response when `has_video: false`. Pair an ONVIF/RTSP camera or Home Assistant camera entity to enable real video. |
| ONVIF camera auth fails with `401` | Verify camera username/password and ensure ONVIF service is enabled in the camera's web UI (`netdeck-bridge` already auto-adjusts for camera clock skew via `GetSystemDateAndTime`). |
| `ddc-brightness` reports unsupported | Install `m1ddc` (`brew install m1ddc` on Apple Silicon) or `ddcutil` on Linux; built-in laptop panels do not use external DDC/CI. |
| Android Gradle build fails with Java error | Set `JAVA_HOME` to **JDK 21** (Temurin 21) and `ANDROID_HOME` to your Android SDK path, then run `cd android && ./gradlew :app:testDebugUnitTest :app:lintDebug :app:assembleRelease --no-daemon` (add `--offline --max-workers=2` when dependencies are cached). For an installable release APK add `-Pvibelab.localDebugSigning=true`. |
