# NetSight MR — `netdeck-bridge` Wire Protocol & Adapter Specification

**Protocol Version:** `0.3.2` (current iteration line; aligned with the bridge `ServiceVersion` in `bridge/internal/server/server.go` and the Android `versionName` in `android/app/build.gradle.kts`, locked by `internal/server/version_test.go`). The v0.3 iteration landed on the integration branch `claude/ns-xr-iterate` by merging zones A–E: `POST /api/v1/pair/revoke`, `POST /api/v1/pair/ticket`, `GET /api/v1/pair/code` (loopback code view), the `403 insufficient_scope` error body, short-lived one-time `?ticket=` media/WS auth, per-source rate-limit buckets with code rotation, security headers, CORS origin allowlist, the loopback listen default, masked pairing-code logs, null-for-unavailable telemetry and Windows protected-DACL state files. Sections below mark these as **v0.3**.
**Default Port:** `:9477` (v0.3 default bind is `127.0.0.1:9477`; pass `-listen :9477` for explicit LAN exposure)  
**mDNS Service Type:** `_netsight._tcp` (RFC 6762 / 6763 DNS-SD, TXT keys: `version=0.3.2`, `mode=live`, `api=/api/v1`, `ws=/ws/telemetry`; mDNS is only advertised when the bridge listens on a non-loopback address)  
**Persistent State Directory:** `~/.config/netsight-bridge/` (`0700` dir, `0600` JSON files on macOS/Linux; on Windows `%USERPROFILE%\.config\netsight-bridge` is protected by a DACL granting full control only to the account running the bridge; override with `--state-dir` or `NETSIGHT_STATE_DIR`; keep it out of cloud-synced folders — see the State directory privacy note in section 2)  
**Security Boundary:** Strict loopback-only 1-tap auto-pair (`127.0.0.1` / `::1`, loopback + loopback/empty Origin) OR rate-limited (per source IP) 6-digit LAN pairing code → scoped Bearer session token; v0.3 auto-pair defaults to the narrow `host:read` scope (`host_only` omitted = true, fail-closed); YAML allowlist enforcement; `0600` local credential storage (never echoed in `GET`); Tier-3 single-use `confirm_token` (`hold_ms: 1500` Hold-to-Breach); clients revoke their own session via `POST /api/v1/pair/revoke` before clearing local pairing.

> All IPv4 examples below use RFC 5737 documentation addresses (`192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24`), `127.0.0.1`, or `.local` hostnames.

---

## 1. CLI Flags (`netdeck-bridge`)

```text
netdeck-bridge [flags]
  --listen string              HTTP/WebSocket listen address
                               (v0.3 default: config server.listen or 127.0.0.1:9477;
                                use ":9477" or "0.0.0.0:9477" for explicit LAN exposure;
                                an explicit -listen wins over the config file, detected via flag.Visit)
  --config string              Optional path to YAML allowlist/config file
  --state-dir string           Directory for chmod 0600 credentials, anchors & sessions
                               (default ~/.config/netsight-bridge or $NETSIGHT_STATE_DIR)
  --pair-code string           Optional explicit 6-digit pairing code. Without this flag the
                               bridge mints a random ephemeral code (600s TTL) and rotates it
                               automatically before expiry (30s check, 60s lead). An explicit
                               --pair-code is fixed for the whole process lifetime and is not
                               blocked by the TTL; the startup log always masks the code (******)
  --capture-input string       macOS AVFoundation video capture input (default "Capture screen 0:none")
  --flv-url string             Optional OBS HTTP-FLV or MJPEG relay source URL
  --flv-device string          Device ID bound to --flv-url relay frames (default "local-host")
  --rtsp-url string            Optional IP camera RTSP/RTSPS relay source URL
  --rtsp-device string         Device ID bound to --rtsp-url relay frames (default "camera-rtsp")
  --mdns                       Advertise _netsight._tcp via zero-dependency mDNS (default true;
                               skipped automatically when listening on loopback)
  --discovery                  Discover LAN devices on startup and during background refreshes
                               (default true; set -discovery=false for a host-metrics-only bridge)
  --scan-interval duration     Background LAN discovery refresh interval, 0 disables (default 60s)
  --telemetry-interval duration Telemetry WebSocket push interval override (default 0 = built-in cadence)
  --version                    Print "netdeck-bridge <ServiceVersion>" and exit
```

Flag consistency is checked against `bridge/cmd/netdeck-bridge/main.go` (`flag.String/Bool/Duration` definitions). The README's Windows host-only command uses `-listen 127.0.0.1:9477 -discovery=false -mdns=false`, all valid flags.

---

## 2. Authentication, Scopes & Pairing

Protected endpoints accept the session Bearer token via the `Authorization: Bearer <token>` header. **v0.3 (T13):** business/JSON APIs accept only the header; the long-lived `?token=<token>` query parameter is rejected on `/api/v1/host`, `/api/v1/devices*`, `/api/v1/discovery/*`, `/api/v1/hubs*`, `/api/v1/anchors*` and `/api/v1/actions/*`. Header-less endpoints that cannot set `Authorization` (browser `<img>`/`EventSource`/raw WebSocket URLs — `/stream/:deviceId.mjpeg`, `/api/v1/devices/:id/snapshot.jpg` and `/ws/telemetry`) accept either the Bearer header or a **short-lived, single-use ticket** obtained from `POST /api/v1/pair/ticket` (see below); the legacy long-lived `?token=` query form is no longer accepted there either.

Every JSON response carries `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer` (including auth failures and WebSocket upgrades). CORS is an exact-origin allowlist from `server.cors_allow_origin` (built-in defaults `http://localhost:5173`, `http://127.0.0.1:5173`, `http://localhost:4173`, `http://127.0.0.1:4173`); it never defaults to `*`.

Issued session scopes:

| Scope | Grants Access To |
| :--- | :--- |
| `host:read` | `GET /api/v1/host` (paired computer status) |
| `telemetry:read` | `GET /api/v1/devices`, `GET /api/v1/devices/:id`, `GET\|POST /api/v1/discovery/scan`, `GET /api/v1/hubs`, `GET /api/v1/anchors`, `WS /ws/telemetry`; sessions holding `telemetry:read` are also accepted on `GET /api/v1/host` for v0.2 companion compatibility |
| `stream:read` | `GET /stream/:deviceId.mjpeg`, `GET /api/v1/devices/:id/snapshot.jpg`, `POST /api/v1/devices/:id/whep` |
| `actions:execute` | `POST /api/v1/actions/confirm`, `POST /api/v1/actions/execute` |
| `config:write` | `POST\|DELETE /api/v1/hubs/*`, `POST /api/v1/anchors`, `DELETE /api/v1/anchors/:deviceId` |

Active sessions persist across bridge restarts in `~/.config/netsight-bridge/sessions.json` (`0600`, default TTL `604800s` / 7 days).

**State directory privacy (v0.3, T18).** The state directory (`~/.config/netsight-bridge/`, on Windows `%USERPROFILE%\.config\netsight-bridge`) stores pairing session tokens (`sessions.json`), paired hub/device credentials (`credentials.json`), discovered-device snapshots and spatial anchors as JSON. On macOS/Linux the directory is mode `0700` and every file is mode `0600`; on Windows the bridge sets a protected DACL granting full control only to the Windows account running it (verified with `icacls`; the DACL is encoded in `bridge/internal/store/store_acl.go` and applied by `store_windows.go`). Do not place this directory inside a cloud-synced folder (OneDrive, Dropbox, iCloud Drive, …), a shared/network drive, or a backup set that syncs to other accounts: the DACL limits other local users but sync agents run as the same user and can upload the secrets. Override the location with `--state-dir` or `NETSIGHT_STATE_DIR`.

### Authentication error contract (v0.3, T01/B1/B2)

Clients must distinguish credential failure from scope mismatch instead of treating every 4xx as “pairing expired”:

- **`401 Unauthorized`** — missing, malformed, unknown or expired session token. Body:
  ```json
  { "ok": false, "error": "unauthorized", "message": "valid Bearer session token required; pair via POST /api/v1/pair/claim or loopback POST /api/v1/pair/auto" }
  ```
  The panel clears the stored session and returns to the pairing flow only on this response.
- **`403 Forbidden` with `error: "insufficient_scope"`** — the token is valid but lacks the required scope (for example a narrow `host:read` panel session calling a device/hub endpoint, or an older client against a narrowed route). Body:
  ```json
  { "ok": false, "error": "insufficient_scope",
    "message": "session lacks required scope: telemetry:read",
    "required_scope": "telemetry:read",
    "session_scopes": ["host:read"] }
  ```
  The panel keeps the session and shows a dedicated “version / permission mismatch” state with an upgrade hint; it must not clear the pairing or jump to the pair page.
- Malformed JSON bodies on pairing endpoints return **`400`** `{ "ok": false, "error": "invalid_json", "message": "..." }` (previously a malformed auto-pair body could fall through to a fail-open broad scope).

### Session revocation and media tickets (v0.3, T01/T13/B3)

- **`POST /api/v1/pair/revoke`** (authenticated; any valid session) — the client revokes the very Bearer session it presents (self-service; a token in the body cannot revoke another session). Called best-effort by the Android/Web panel before clearing local pairing state on “Unpair”. Response `200`:
  ```json
  { "ok": true, "revoked": true, "session_id": "sess_..." }
  ```
  Revocation deletes the persisted session; a later request with the same token yields `401 unauthorized`. The route accepts only `POST` (other methods get `405`).
- **`POST /api/v1/pair/ticket`** (authenticated) — mints a short-lived, single-use ticket inheriting the caller’s scopes for header-less media/WS URLs. Response `200`:
  ```json
  { "ok": true, "ticket": "<one-time-ticket>", "session_id": "sess_...",
    "expires_at": "2026-12-04T12:01:00Z", "ttl_seconds": 60,
    "usage": "append ?ticket=<ticket> to the /ws/telemetry or /stream/<id>.mjpeg URL; single use" }
  ```
  Tickets are consumed once and expire shortly after minting; they never replace the Bearer header for normal JSON APIs.

### Paired computer panel

The PICO and WebSpatial system status panels send `"host_only": true` when pairing. Updated companions issue a `host:read` session. `GET /api/v1/host` returns the paired computer's name, model, OS and CPU, memory and GPU readings. Sensors can be unavailable. A host-only session cannot enumerate other devices, configure a hub or execute an action. Prior paired sessions with `telemetry:read` may also read this endpoint.

The panels read one snapshot at a time. The next read starts five seconds after a successful response, or ten seconds after a temporary failure. History uses the local receipt time. Utilization is reported in percentage points to one decimal place. The existing `ram_used_gb` and `ram_total_gb` fields carry GiB (2³⁰ bytes).

When a v0.2 companion returns HTTP 404 for the host endpoint, the panel reads only the host object from its existing authenticated devices response. Each pairing starts by checking the host endpoint again. If a cached inventory endpoint becomes restricted or disappears after a companion upgrade, the panel checks the narrower host endpoint on that same origin. An interrupted connection retains the pairing; a rejected session requires pairing again. Local browser auto-pair requires a loopback origin.

### `GET /api/v1/health` (Public)

Reports bridge availability, truthful device readiness counts, and whether loopback 1-tap auto-pair is permitted for this caller. Never exposes pairing codes or secrets. **v0.3 (T13/M10):** the public health response no longer includes `hostname` or `bridge_id`; the machine name is returned only by the authenticated `GET /api/v1/host` (or a user-set display name).

```json
{
  "status": "ok",
  "ok": true,
  "service": "netdeck-bridge",
  "version": "0.3.2",
  "mode": "live",
  "pair_required": true,
  "auto_pair_available": true,
  "devices_count": 7,
  "live_ready_count": 3,
  "pairing_required_count": 2,
  "configured_count": 2,
  "ws_path": "/ws/telemetry",
  "discovery_path": "/api/v1/discovery/scan"
}
```

`auto_pair_available` is true only when the request comes from loopback (`127.0.0.1`/`::1`) and the Origin check passes (native clients send no Origin; browser callers must send a loopback/empty Origin).

### `POST /api/v1/pair/auto` (Public, STRICT Loopback Only)

Issues a persistent session token in 1 tap when called over loopback (`127.0.0.1` or `::1`), e.g. from PICO Space Pro via wireless `adb reverse tcp:9477 tcp:9477` or `spacepro-sshd` `ssh -R 9477:127.0.0.1:9477`, or from a local WebSpatial browser.

Any request originating from a non-loopback LAN address is strictly rejected with **`403 Forbidden` (`loopback_required`)**.

Request:
```json
{
  "client_name": "netsight-spacepro",
  "platform": "pico-os-6",
  "host_only": true
}
```

`host_only` is optional and **defaults to `true`** (fail-closed): the issued session carries only `["host:read"]`, matching the current ComputerPanel. An explicit `"host_only": false` requests the legacy broad scope set (`telemetry:read`, `stream:read`, `actions:execute`, `config:write`) for older full-featured clients. A malformed/non-object JSON body returns `400 invalid_json`.

Response (`200 OK`):
```json
{
  "token": "<session-bearer-token>",
  "expires_at": "2026-12-10T12:00:00Z",
  "scopes": ["host:read"],
  "session_id": "sess_...",
  "mode": "live",
  "auto_paired": true
}
```

Repeated claims from the same `client_name` + platform invalidate the previous session for that client (T01 claim idempotency/lifecycle), so a re-pair does not leave multiple live tokens for one panel.

### `POST /api/v1/pair/claim` (Public, Remote LAN 6-Digit Pairing)

Exchanges the ephemeral 6-digit pairing code printed at bridge startup (masked in the v0.3 startup log) for a scoped session token. Failed attempts are rate-limited per source IP with a smaller global ceiling (T17). The request may include `"host_only": true` (default for the panel); the response scopes then are `["host:read"]`.

Request:
```json
{
  "code": "482913",
  "client_name": "netsight-web",
  "platform": "webspatial",
  "host_only": true
}
```

Response (`200 OK`):
```json
{
  "token": "<session-bearer-token>",
  "expires_at": "2026-12-10T12:00:00Z",
  "scopes": ["host:read"],
  "session_id": "sess_...",
  "mode": "live"
}
```

Errors: `400 invalid_json` | `401 invalid_pairing_code` | `401 pairing_code_expired` | `429 rate_limited`. A valid token lacking the scope for a route returns `403 insufficient_scope` with the body contract above.

### Pairing rate limits, code lifecycle and local code view (v0.3, T17)

- **Per-source failure buckets.** Failed claim attempts are counted by the direct peer IP (`r.RemoteAddr` with port stripped; `X-Forwarded-For` is not trusted because the bridge sits behind no controlled proxy). Each source may make at most `MaxFailedTries` (default **12**) failures per `FailWindow` (default **60s**, sliding); once exceeded, every claim from that source — even with the correct code — returns `429 {"ok":false,"error":"rate_limited",...}` until the window slides. A global backstop `GlobalMaxFailedTries` (default **60** per window across all sources) prevents unbounded bucket growth; when it triggers, all sources receive 429. The old single global bucket (one LAN peer locking out every source) is gone. Panels treat 429 as transient: show “too many attempts, try again later” and keep the current session/input; 429 never clears the local session.
- **Code lifecycle.** A random ephemeral code has a 600s TTL; the manager rotates it automatically every 30s when the current code is within 60s of expiry, and the previous code immediately becomes invalid. An explicit `--pair-code` is a **fixed** code: its expiry is zero-valued, claim skips the TTL check, and it stays valid for the process lifetime (and across restarts when the same flag is supplied). All startup/rotation log lines print the code masked as `******`.
- **`GET /api/v1/pair/code`** (new, loopback only) — returns the current code to an operator on the companion machine: `200 {"ok":true,"code":"<6-digit>","fixed":true}` (ephemeral codes also include `expires_at`). It applies the same loopback + Origin double check as `/pair/auto` (non-loopback or a cross-origin browser Origin → `403 loopback_required`; loopback with no Origin, e.g. curl, is allowed). It is not rate-limited and does not mint a session; LAN clients still receive the code verbally or from the operator's screen.

---

## 3. Live LAN Discovery & Device Schema

### Discovery Engines (`bridge/internal/discovery`)

1. **mDNS / DNS-SD Browser** (`DefaultMDNSServices`): `_home-assistant._tcp`, `_matter._tcp`, `_matterc._udp`, `_miio._udp`, `_airplay._tcp`, `_googlecast._tcp`, `_rtsp._tcp`, `_ssh._tcp`, `_adb-tls-connect._tcp`, `_hap._tcp`. (Android on-device `NsdManager` additionally scans `_netsight._tcp` and `_gazedrop._tcp`.)
2. **SSDP / UPnP Multicast** (`239.255.255.250:1900`): `M-SEARCH` + HTTP `LOCATION` XML metadata enrichment (`friendlyName`, `manufacturer`, `modelName`, `UDN`).
3. **ONVIF WS-Discovery** (`239.255.255.250:3702`): SOAP 1.2 Probe for `dn:NetworkVideoTransmitter`.
4. **OS ARP + OUI Fingerprinting**: Reads OS ARP cache, normalizes MAC addresses to `AA:BB:CC:DD:EE:FF`, resolves vendor OUI.
5. **Bounded TCP Quick-Probe** (`DefaultProbePorts`): `22` (SSH), `80` (HTTP/ONVIF), `443` (HTTPS), `554` (RTSP), `3000`/`3001` (LG webOS SSAP), `5555` (ADB TCP), `6466` (Android TV Remote v2), `8001`/`8002` (Samsung Tizen), `8009` (Google CastV2 TLS), `8123` (Home Assistant), `8554` (RTSP alt / MediaMTX), `5900` (VNC / Screen Sharing).

### Truthful Onboarding Statuses

| `onboarding_status` | Meaning |
| :--- | :--- |
| `LIVE_READY` | Immediately inspectable/controllable without additional hub pairing (e.g., `local-host`, Chromecast CastV2, open AirPlay `/info`, SSH with `SSH_AUTH_SOCK`). |
| `PAIRING_REQUIRED` | Real physical device detected on LAN that requires credentials, a token, or an on-TV confirmation prompt (e.g., Home Assistant, ONVIF camera, Mi Home `miIO`, LG webOS, Samsung Tizen). Includes `pairing_hint`. |
| `CONFIGURED` | Successfully paired through Stage-2 Protocol Hubs or static YAML allowlist and ready for full telemetry/control. |

### `GET /api/v1/discovery/scan` & `POST /api/v1/discovery/scan` (`telemetry:read`)

- `GET /api/v1/discovery/scan`: Returns cached latest sweep; pass `?refresh=true` to trigger a fresh live scan.
- `POST /api/v1/discovery/scan`: Always runs a live scan. Optional JSON body:

```json
{
  "timeout_ms": 3500,
  "probe_ports": true
}
```

Response (`200 OK`):
```json
{
  "ok": true,
  "scan_id": "scan_...",
  "scanning": false,
  "scanned_at": "2026-12-03T12:00:00Z",
  "duration_ms": 3210,
  "counts": {
    "total": 7,
    "live_ready": 3,
    "pairing_required": 2,
    "configured": 2
  },
  "devices": []
}
```

### `GET /api/v1/devices` (`telemetry:read`)

Returns live bridge mode, RAM budget, real OS host telemetry, readiness counts, and all active `DeviceNode` objects.

```json
{
  "mode": "live",
  "timestamp": "2026-12-03T12:00:00Z",
  "ram_budget": {
    "available": 12.0,
    "available_int": 12,
    "max": 12,
    "recharge_per_sec": 1.0,
    "updated_at": "2026-12-03T12:00:00Z"
  },
  "host": {
    "hostname": "studio-mac",
    "model": "Mac16,9",
    "os": "darwin/arm64",
    "cpu_percent": 18.4,
    "load_avg_1m": 2.15,
    "ram_percent": 54.1,
    "ram_used_gb": 26.0,
    "ram_total_gb": 48.0,
    "gpu_percent": null,
    "gpu_available": false,
    "thermal_c": null,
    "thermal_available": false,
    "thermal_state": "nominal",
    "active_app": "Terminal",
    "active_track": "",
    "media_playing": false,
    "volume_percent": 45,
    "muted": false,
    "display_brightness": 80,
    "displays": [],
    "uptime_sec": 3420
  },
  "counts": {
    "total": 4,
    "live_ready": 2,
    "pairing_required": 1,
    "configured": 1
  },
  "devices": []
}
```

> **Truthful Sensors:** Unavailable OS sensors (such as `gpu_percent`, `thermal_c`, or `display_brightness` without DDC/CI support) serialize explicitly as `null` alongside `gpu_available: false` / `thermal_available: false` — never fabricated from CPU load.

### Canonical `DeviceNode` Fields

```json
{
  "id": "onvif-203-0-113-20",
  "name": "Studio Entrance Cam",
  "kind": "camera",
  "subtitle": "ONVIF / RTSP · 203.0.113.20",
  "status": "configured",
  "onboarding_status": "CONFIGURED",
  "pairing_hint": "",
  "protocol": "onvif",
  "protocols": ["onvif", "rtsp"],
  "host": "203.0.113.20",
  "ip": "203.0.113.20",
  "port": 80,
  "open_ports": [80, 554],
  "mac": "00:11:22:33:44:55",
  "vendor": "Camera Vendor",
  "model": "IPC-4K",
  "manufacturer": "Camera Vendor",
  "area": "Studio",
  "signal_strength": 96,
  "latency_ms": 4,
  "has_video": true,
  "stream_url": "/stream/onvif-203-0-113-20.mjpeg",
  "snapshot_url": "/api/v1/devices/onvif-203-0-113-20/snapshot.jpg",
  "rtsp_url": "rtsp://203.0.113.20:554/stream1",
  "hls_url": "",
  "whep_url": "",
  "sources": ["onvif", "mdns"],
  "state": {},
  "metrics": {},
  "actions": [],
  "anchor": null,
  "discovered_at": "2026-12-03T11:55:00Z",
  "last_seen_at": "2026-12-03T12:00:00Z"
}
```

`kind` values: `workstation` | `media` | `tv` | `speaker` | `smart_node` | `camera` | `hub` | `compute`.  
`status` values: `online` | `offline` | `pairing_required` | `configured` | `dimmed` | `isolated` | `alert`.

### `GET /api/v1/devices/:id` (`telemetry:read`)

Returns `{ "device": DeviceNode, "ram_budget": RamBudget, "timestamp": "<RFC3339>" }` or `404 device_not_found`.

---

## 4. Real Live Video Streams & WebRTC (WHEP)

NetSight MR **never** generates synthetic/procedural JPEG frames. Devices with `has_video: false` (or unreachable upstream feeds) return honest JSON errors (`404 no_video_source` or `503 video_source_unavailable`) **before** any multipart header is sent.

### `GET /api/v1/devices/:id/snapshot.jpg` (`stream:read`)

Returns a single real `image/jpeg` frame from:
1. Registered upstream RTSP/ONVIF/HTTP-FLV/MJPEG relay or direct ONVIF `GetSnapshotUri` / Home Assistant `camera_proxy`, OR
2. Live macOS AVFoundation screen capture (`--capture-input`) / `screencapture` fallback for `local-host`.

### `GET /stream/:deviceId.mjpeg` (`stream:read`)

Streams `Content-Type: multipart/x-mixed-replace; boundary=netsightframe` using real frames.
- Optional query params: `?fps=1..30` (default `15`), `?max_frames=<N>`.
- Space Pro native `NetSightVideoStream` prefers direct Qualcomm hardware-accelerated `Media3 ExoPlayer` decoding (`rtsp_url` → `hls_url` → `/stream/:id.mjpeg` fallback).

### `POST /api/v1/devices/:id/whep` (`stream:read`)

Standard WHEP WebRTC SDP exchange (`Content-Type: application/sdp` offer body → `201 Created` `Content-Type: application/sdp` answer body) backed by Home Assistant's `camera/webrtc_offer` WebSocket command.
- Errors: `400 invalid_sdp` | `501 webrtc_unavailable` (when device has no WHEP backend; fall back to `rtsp_url` / `stream_url`) | `502 webrtc_offer_failed`.

---

## 5. Stage-2 Protocol Hubs (`config:write`)

All user-paired credentials are stored locally in `~/.config/netsight-bridge/credentials.json` with strict `0600` permissions and are **strictly redacted** from `GET /api/v1/hubs` (tokens, passwords, and TV client keys are never returned over HTTP).

### `GET /api/v1/hubs` (`telemetry:read`)

```json
{
  "home_assistant": { "configured": true, "connected": true, "url": "http://homeassistant.local:8123", "entity_count": 18, "error": "" },
  "matter": { "configured": true, "connected": true, "ws_url": "ws://matter-hub.local:5580/ws", "node_count": 6, "error": "" },
  "miio_devices": [{ "id": "miio-198-51-100-40", "name": "Desk Lamp", "ip": "198.51.100.40", "model": "yeelink.light.lamp4", "configured": true }],
  "onvif_cameras": [{ "id": "onvif-203-0-113-20", "name": "Studio Cam", "host": "203.0.113.20", "port": 80, "configured": true, "has_stream": true, "has_ptz": true }],
  "smart_tvs": [{ "id": "webos-192-0-2-30", "name": "Living Room OLED", "protocol": "webos", "host": "192.0.2.30", "port": 3000, "paired": true }],
  "compute_hosts": [{ "id": "ssh-studio-box", "name": "Linux Build Box", "protocol": "ssh", "host": "buildbox.local", "port": 22, "user": "dev", "mac": "AA:BB:CC:DD:EE:FF" }]
}
```

### Hub Pairing & Removal Endpoints (`config:write`)

| Endpoint | Method | JSON Request Body | Behavior |
| :--- | :--- | :--- | :--- |
| `/api/v1/hubs/home-assistant` | `POST` | `{ "url": "http://homeassistant.local:8123", "token": "<LLAT>" }` | Authenticates via REST + `/api/websocket`, subscribes to `state_changed`, maps Areas, registers HA cameras + auto-detects `ha_xiaomi_home` & HA Matter entities |
| `/api/v1/hubs/home-assistant` | `DELETE` | — | Disconnects WS, clears credentials, removes HA devices |
| `/api/v1/hubs/matter` | `POST` | `{ "ws_url": "ws://matter-hub.local:5580/ws" }` | Connects to `python-matter-server` / `matter.js` (`start_listening`) and imports live Matter nodes |
| `/api/v1/hubs/matter` | `DELETE` | — | Disconnects Matter WS and removes nodes |
| `/api/v1/hubs/miio` | `POST` | `{ "id"?, "name"?, "ip": "198.51.100.40", "port"?: 54321, "token": "<32-hex>", "model"? }` | Performs UDP `54321` `0x2131` hello handshake + AES-128-CBC `miIO.info` probe before saving |
| `/api/v1/hubs/miio/:id` | `DELETE` | — | Deletes stored MiIO device |
| `/api/v1/hubs/onvif` | `POST` | `{ "id"?, "name"?, "host": "203.0.113.20", "port"?: 80, "xaddr"?, "username"?, "password"?, "rtsp_url"? }` | Runs `GetSystemDateAndTime` (clock-skew sync) → `GetCapabilities` → `GetProfiles` → `GetStreamUri` / `GetSnapshotUri` (or validates direct `rtsp_url`) and registers live stream relay |
| `/api/v1/hubs/onvif/:id` | `DELETE` | — | Unregisters stream relay and deletes camera |
| `/api/v1/hubs/tv` | `POST` | `{ "id"?, "name"?, "protocol": "webos"\|"tizen"\|"chromecast"\|"airplay", "host": "192.0.2.30", "port"?, "client_key"?, "token"?, "mac"? }` | Performs real webOS SSAP (`:3000`) or Tizen WS (`:8001`) pairing handshake (persisting `client_key`/`token`) or registers CastV2 (`:8009`) / AirPlay (`:7000`) |
| `/api/v1/hubs/tv/:id` | `DELETE` | — | Deletes stored TV target |
| `/api/v1/hubs/compute` | `POST` | `{ "id"?, "name"?, "protocol": "ssh"\|"adb"\|"wol", "host", "port"?, "user"?, "mac"? }` | Registers SSH (`:22`, uses local `SSH_AUTH_SOCK`), ADB (`:5555`), or Wake-on-LAN (`MAC`) host |
| `/api/v1/hubs/compute/:id` | `DELETE` | — | Deletes stored compute host |

---

## 6. Stage-3 Persistent Spatial Anchors

Persisted in `~/.config/netsight-bridge/anchors.json` (`0600`) and synchronized with PICO Space Pro's `WorldTrackingManager`.

- **`GET /api/v1/anchors`** (`telemetry:read`) → `{ "anchors": [SpatialAnchor...] }`
- **`POST /api/v1/anchors`** (`config:write`) → `{ "ok": true, "anchor": SpatialAnchor }`
- **`DELETE /api/v1/anchors/:deviceId`** (`config:write`) → `{ "ok": true, "device_id": "<id>" }`

`SpatialAnchor` schema:
```json
{
  "device_id": "onvif-203-0-113-20",
  "world_anchor_uuid": "550e8400-e29b-41d4-a716-446655440000",
  "label": "Studio Entrance Cam",
  "kind": "camera",
  "world_x": 1.24,
  "world_y": 2.15,
  "world_z": -2.80,
  "qx": 0.0,
  "qy": 0.0,
  "qz": 0.0,
  "qw": 1.0,
  "viewport_x": 0.62,
  "viewport_y": 0.34,
  "room_id": "studio-main"
}
```

---

## 7. RAM Budget, Signal Actions & 1.5s Hold-to-Breach

### Tactical Action Tiers

| Tier | Label | Default RAM Cost | Safety Gate |
| :--- | :--- | :---: | :--- |
| `1` | `Recon` | `2` | Immediate execution (read telemetry, display/device info, snapshots, `sysinfo`) |
| `2` | `Control` | `4` | Immediate execution (lights/switches/media/volume/DDC brightness/PTZ/WOL) |
| `3` | `System` | `6` | Mandatory `requires_confirm: true` + single-use `confirm_token` (`hold_ms: 1500` **Hold-to-Breach** pinch/trigger gate) |

### `POST /api/v1/actions/confirm` (`actions:execute`)

Pre-issues a single-use `(session_id, device_id, action_id)` confirmation token when the user begins a 1.5s Hold-to-Breach gesture.

Request:
```json
{
  "device_id": "local-host",
  "action_id": "lock-screen"
}
```

Response (`200 OK`):
```json
{
  "confirm_token": "<ephemeral-confirm-token>",
  "expires_at": "2026-12-03T12:01:00Z",
  "device_id": "local-host",
  "action_id": "lock-screen",
  "hold_ms": 1500
}
```

### `POST /api/v1/actions/execute` (`actions:execute`)

Request:
```json
{
  "device_id": "local-host",
  "action_id": "ddc-brightness",
  "confirm_token": "",
  "params": { "brightness": 65 }
}
```

Response (`200 OK`):
```json
{
  "execution_id": "exec_...",
  "ok": true,
  "device_id": "local-host",
  "action_id": "ddc-brightness",
  "label": "Set Monitor Brightness",
  "tier": 2,
  "ram_cost": 4,
  "ram_budget": { "available": 8.0, "available_int": 8, "max": 12, "recharge_per_sec": 1.0, "updated_at": "2026-12-03T12:00:00Z" },
  "cooldown_until": "2026-12-03T12:00:03Z",
  "output": "DDC brightness set to 65%",
  "device_state": {},
  "device": {},
  "timestamp": "2026-12-03T12:00:00Z"
}
```

Error Statuses:
- `401 unauthorized` — missing or invalid Bearer token
- `403 insufficient_scope` — session lacks required scope
- `403 action_not_allowlisted` — device or action absent from active discovered/paired/allowlisted registry
- `428 confirmation_required` — Tier-3 action missing valid `confirm_token`; response includes fresh `confirm_token`, `expires_at`, and `hold_ms: 1500`
- `429 cooldown_active` — includes `retry_after_ms` and `ram_budget`
- `429 insufficient_ram` — includes `required_ram` and `ram_budget`
- `502 execution_failed` — underlying protocol adapter returned a live error

---

## 8. WebSocket Real-Time Telemetry (`WS /ws/telemetry`)

Authenticate with `Authorization: Bearer <token>` when the client can set headers, or with a short-lived one-time ticket: first call `POST /api/v1/pair/ticket` with the Bearer token, then connect to `ws://<host>:9477/ws/telemetry?ticket=<ticket>` (v0.3/T13; the legacy long-lived `?token=<token>` WS query is no longer accepted). The ticket inherits the session scopes and is consumed on first use.  
Immediately upon handshake, the server sends a full `telemetry` snapshot envelope and maintains 20-second ping keepalives.

```json
{
  "type": "telemetry",
  "seq": 1,
  "timestamp": "2026-12-03T12:00:00Z",
  "payload": {
    "mode": "live",
    "host": {},
    "ram_budget": {},
    "devices": [],
    "recent_events": []
  }
}
```

Server envelope `type` values:
- `telemetry` — periodic real host telemetry + RAM budget + live devices + recent action events
- `action_event` — immediate push whenever an action completes (`payload` is `ActionEvent`)
- `discovery_update` — pushed on LAN discovery sweep completion, protocol hub updates, and anchor mutations
- `device_state` — real-time entity state push (e.g., Home Assistant `state_changed` event stream)
- `pong` — reply to client `{ "type": "ping" }`

---

## 9. Security Model, Extensibility & Ecosystem Interop

### YAML Allowlist & Shell Guardrails

Static overrides in `bridge/config.example.yaml` enforce:
- Secrets **never** live in YAML — use `auth_token_env` (env var name) or `/api/v1/hubs/*` (`0600` local store).
- `shell` handler invokes allowlisted binaries directly via `exec.CommandContext` (never `sh -c`) and rejects shells (`sh`, `bash`, `zsh`), `rm`, `sudo`, and shell metacharacters.
- `ssh` adapter authenticates solely via local `SSH_AUTH_SOCK` agent + `known_hosts` — never accepts or stores raw SSH passwords or private keys.

### Go Protocol Adapter Interface (`bridge/internal/adapters`)

Register custom protocol adapters on `adapters.Registry`:

```go
type Adapter interface {
	Name() string
	Protocols() []string
	Status() AdapterStatus
	Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error)
}
```

### Android Spatial Extension Hooks (`dev.netsight.mr`)

- `dev.netsight.mr.plugin.SignalAdapter` + `SignalAdapterRegistry` — register local spatial adapters alongside `NetDeckBridgeSignalAdapter`.
- `dev.netsight.mr.spatial.SpatialDeviceDetectorHook` — plug in on-device PICO `SpatialML` / LiteRT NPU object detection to suggest `WorldTrackingManager` bindings.
- **GazeDrop XR Deep-Link Handoff:** Eligible LAN peers expose 1-tap `gazedrop://beam?peer=<id>&host=<host>&name=<name>&kind=<kind>` handoff straight into GazeDrop XR.
