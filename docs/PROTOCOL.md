# NetSight MR — `netdeck-bridge` v1 Wire Protocol & Extensibility Spec

**Version:** `0.1.0`  
**Default Port:** `:9477`  
**mDNS Service Type:** `_netsight._tcp` (RFC 6762 / 6763 DNS-SD, TXT keys: `version`, `mode`, `api=/api/v1`, `ws=/ws/telemetry`)  
**Security Boundary:** Ephemeral 6-digit pairing code → Bearer session token; YAML allowlist enforcement; Tier-3 single-use hold-to-confirm tokens.

---

## 1. Authentication & Pairing

Protected endpoints accept the Bearer token in **either** form (browser `WebSocket` and `<img src="...mjpeg">` require the query parameter):

- `Authorization: Bearer <token>`
- `?token=<token>`

### `GET /api/v1/health` (Public)

Returns bridge availability, mode, and optional demo pairing hint (strictly omitted in `live` mode).

```json
{
  "status": "ok",
  "ok": true,
  "service": "netdeck-bridge",
  "version": "0.1.0",
  "mode": "demo",
  "pair_required": true,
  "devices_count": 4,
  "ws_path": "/ws/telemetry",
  "demo_pair_code": "123456"
}
```

### `POST /api/v1/pair/claim` (Public)

Exchanges the 6-digit ephemeral pairing code for a scoped session token. Rate-limited on repeated invalid guesses.

Request:
```json
{
  "code": "123456",
  "client_name": "netsight-web",
  "platform": "webspatial"
}
```

Response (`200 OK`):
```json
{
  "token": "<session-bearer-token>",
  "expires_at": "2026-12-03T12:00:00Z",
  "scopes": ["telemetry:read", "stream:read", "actions:execute"],
  "session_id": "sess_...",
  "mode": "demo"
}
```

Errors: `401 invalid_pairing_code` | `401 pairing_code_expired` | `429 rate_limited`.

---

## 2. Devices & Video Streams

### `GET /api/v1/devices` (`telemetry:read`)

Returns current mode, RAM budget, host telemetry snapshot, and all allowlisted `DeviceNode` objects.

```json
{
  "mode": "demo",
  "timestamp": "2026-12-03T04:00:00Z",
  "ram_budget": {
    "available": 12.0,
    "available_int": 12,
    "max": 12,
    "recharge_per_sec": 1.0,
    "updated_at": "2026-12-03T04:00:00Z"
  },
  "host": {
    "cpu_percent": 28.4,
    "ram_percent": 56.2,
    "ram_used_gb": 18.0,
    "ram_total_gb": 32.0,
    "gpu_percent": 19.5,
    "thermal_c": 49.5,
    "thermal_state": "nominal",
    "active_app": "NetSight Spatial Deck",
    "active_track": "Neon Grid // Signal 04",
    "media_playing": true,
    "display_brightness": 85,
    "uptime_sec": 42
  },
  "devices": []
}
```

Canonical demo device IDs and kinds:

| `id` | `kind` | Description |
| :--- | :--- | :--- |
| `workstation-mac` | `workstation` | Primary Spatial Compute Host |
| `console-deck` | `media` | Audio & Media Control Deck |
| `room-lighting` | `smart_node` | Ambient IoT Environment Controller |
| `camera-uplink` | `camera` | Live Optical Sensor Feed |

### `GET /api/v1/devices/:id` (`telemetry:read`)

Returns `{ "device": DeviceNode, "ram_budget": RamBudget, "timestamp": "<RFC3339>" }` or `404 device_not_found`.

### `GET /api/v1/devices/:id/snapshot.jpg` (`stream:read`)

Returns a single `image/jpeg` frame (`640×360` procedural tactical HUD in `--demo`, or relayed/captured live frame).

### `GET /stream/:deviceId.mjpeg` (`stream:read`)

Returns `Content-Type: multipart/x-mixed-replace; boundary=netsightframe`. Optional query parameter `?fps=10`.
Supports `--demo` procedural HUD frames, `--live-screen` (macOS `screencapture`), `--flv-url` (OBS HTTP-FLV), `--rtsp-url` (IP camera RTSP/RTSPS), and per-device `stream_source` in YAML.

---

## 3. RAM Budget, Signal Actions & Tier-3 Confirmation

### Action Tiers

| Tier | Label | Default RAM Cost | Safety Gate |
| :--- | :--- | :---: | :--- |
| `1` | `Recon` | `2` | Immediate execution |
| `2` | `Control` | `4` | Immediate execution |
| `3` | `System` | `6` | Mandatory `requires_confirm: true` + single-use `confirm_token` (`hold_ms: 1200`) |

### `POST /api/v1/actions/confirm` (`actions:execute`)

Pre-issues a single-use `(session_id, device_id, action_id)` confirmation token before or during a hold-to-confirm gesture.

Request:
```json
{
  "device_id": "camera-uplink",
  "action_id": "isolate-node"
}
```

Response (`200 OK`):
```json
{
  "confirm_token": "<ephemeral-confirm-token>",
  "expires_at": "2026-12-03T04:01:00Z",
  "device_id": "camera-uplink",
  "action_id": "isolate-node",
  "hold_ms": 1200
}
```

### `POST /api/v1/actions/execute` (`actions:execute`)

Request:
```json
{
  "device_id": "workstation-mac",
  "action_id": "trigger-dim",
  "confirm_token": "",
  "params": {}
}
```

Response (`200 OK`):
```json
{
  "execution_id": "exec_...",
  "ok": true,
  "device_id": "workstation-mac",
  "action_id": "trigger-dim",
  "label": "Trigger Dim",
  "tier": 2,
  "ram_cost": 4,
  "ram_budget": { "available": 8.0, "available_int": 8, "max": 12, "recharge_per_sec": 1.0 },
  "cooldown_until": "2026-12-03T04:00:05Z",
  "output": "...",
  "device_state": {},
  "device": {},
  "timestamp": "2026-12-03T04:00:00Z"
}
```

Error Statuses:

- `401 unauthorized` — missing or invalid Bearer token
- `403 action_not_allowlisted` — device or action is absent from YAML allowlist
- `428 confirmation_required` — Tier-3 action missing valid `confirm_token`; response includes a fresh `confirm_token`, `expires_at`, and `hold_ms`
- `429 cooldown_active` — includes `retry_after_ms` and `ram_budget`
- `429 insufficient_ram` — includes `required_ram` and `ram_budget`
- `502 execution_failed` — underlying handler returned an error

---

## 4. WebSocket Real-Time Telemetry (`WS /ws/telemetry`)

Authenticate using `Authorization: Bearer <token>` or `ws://<host>:9477/ws/telemetry?token=<token>`.
Immediately upon handshake, the server pushes a full `telemetry` snapshot envelope.

### Server Envelope

```json
{
  "type": "telemetry",
  "seq": 1,
  "timestamp": "2026-12-03T04:00:00Z",
  "payload": {
    "mode": "demo",
    "host": {},
    "ram_budget": {},
    "devices": [],
    "recent_events": []
  }
}
```

Message `type` values:
- `telemetry` — periodic host + RAM + devices + recent events state
- `action_event` — immediate push whenever an action succeeds (`payload` is `ActionEvent`)
- `pong` — reply to client `{ "type": "ping" }`
- `error` — protocol error envelope

---

## 5. YAML Allowlist & Extensibility Hooks

`netdeck-bridge` executes **only** actions explicitly defined in YAML (`bridge/config.example.yaml`).
Built-in handlers: `telemetry`, `snapshot`, `display`, `media`, `webhook` (uses `auth_token_env` env var name, never raw secrets), `spacepro`, `simgrid`, and `shell` (invoked directly via `exec.CommandContext`, never `sh -c`; blocks `sh`, `bash`, `zsh`, `rm`, `sudo`, and metacharacters).

### Go Bridge Plugin Interface (`bridge/internal/actions`)

Register custom adapters (MQTT, Home Assistant, ONVIF-RTSP, OBS, SSH) on `Engine.RegisterAdapter`:

```go
type SignalAdapter interface {
	Name() string
	Execute(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error)
}
```

### Android Spatial Client Extension Hooks (`android/.../plugin` & `.../spatial`)

- `dev.netsight.mr.plugin.SignalAdapter` + `SignalAdapterRegistry` — plug in direct local protocol adapters alongside `SimGridSignalAdapter` and `NetDeckBridgeSignalAdapter`.
- `dev.netsight.mr.spatial.SpatialDeviceDetectorHook` — plug in on-device SpatialML / LiteRT NPU object detectors (`monitor`, `camera`, `speaker`) to auto-suggest `WorldAnchor` bindings.
