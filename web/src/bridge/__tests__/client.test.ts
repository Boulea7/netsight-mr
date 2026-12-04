import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  BridgeRequestError,
  buildAuthedMediaUrl,
  buildGazeDropBeamUrl,
  buildWsUrl,
  clearStoredBridgeSession,
  isGazeDropEligible,
  loadStoredBridgeSession,
  NetdeckBridgeClient,
  RECONNECT_BACKOFF_MS,
  saveStoredBridgeSession,
} from '../client'

class FakeWebSocket {
  public static OPEN = 1
  public static CONNECTING = 0
  public readonly OPEN = 1
  public readonly CONNECTING = 0
  public readyState = 1
  public url: string
  public sent: string[] = []
  public onopen: (() => void) | null = null
  public onmessage: ((evt: MessageEvent) => void) | null = null
  public onerror: (() => void) | null = null
  public onclose: ((evt: CloseEvent) => void) | null = null

  constructor(url: string) {
    this.url = url
    queueMicrotask(() => {
      this.onopen?.()
    })
  }

  send(data: string) {
    this.sent.push(data)
  }

  close(code = 1000, reason = '') {
    this.readyState = 3
    this.onclose?.({ code, reason } as CloseEvent)
  }

  simulateServerClose(code = 1006, reason = 'transport_drop') {
    this.readyState = 3
    this.onclose?.({ code, reason } as CloseEvent)
  }
}

describe('NetdeckBridgeClient (live v2 contract)', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('builds WebSocket, MJPEG, and GazeDrop XR beam URLs without long-lived token query params (T25)', () => {
    // T25/M10: the pairing token must never appear in the URL query.
    expect(buildWsUrl('http://127.0.0.1:9477/', '/ws/telemetry', 'tok_abc')).toBe(
      'ws://127.0.0.1:9477/ws/telemetry',
    )
    expect(buildAuthedMediaUrl('http://127.0.0.1:9477', '/stream/mac-studio.mjpeg', 'tok_abc')).toBe(
      'http://127.0.0.1:9477/stream/mac-studio.mjpeg',
    )
    const trickyToken = 'tok/with+special?chars&more'
    const wsUrl = buildWsUrl('http://127.0.0.1:9477', '/ws/telemetry', trickyToken)
    const mediaUrl = buildAuthedMediaUrl('http://127.0.0.1:9477', '/stream/mac-studio.mjpeg', trickyToken)
    expect(wsUrl).not.toContain('token')
    expect(wsUrl).not.toContain(trickyToken)
    expect(mediaUrl).not.toContain('token=')
    expect(mediaUrl).not.toContain(trickyToken)
    // Existing query strings are preserved without appending credentials.
    expect(buildAuthedMediaUrl('http://127.0.0.1:9477', '/stream/x.mjpeg?fps=15', 'tok_abc')).toBe(
      'http://127.0.0.1:9477/stream/x.mjpeg?fps=15',
    )
    expect(
      buildGazeDropBeamUrl({
        id: 'mac-studio',
        ip: '192.0.2.24',
        name: 'Mac Studio',
        kind: 'workstation',
      }),
    ).toBe('gazedrop://beam?peer=mac-studio&host=192.0.2.24&name=Mac%20Studio&kind=workstation')

    expect(
      isGazeDropEligible({
        kind: 'compute',
        protocol: 'ssh',
        protocols: ['ssh'],
        subtitle: 'Linux Box',
        ip: '192.0.2.30',
      }),
    ).toBe(true)
    expect(
      isGazeDropEligible({
        kind: 'camera',
        protocol: 'onvif',
        protocols: ['onvif', 'rtsp'],
        subtitle: 'Entry Cam',
        ip: '192.0.2.40',
      }),
    ).toBe(false)
  })

  it('persists and clears bridge URL + token in localStorage', () => {
    saveStoredBridgeSession('http://127.0.0.1:9477/', 'sess_live_42')
    expect(loadStoredBridgeSession()).toEqual({
      baseUrl: 'http://127.0.0.1:9477',
      token: 'sess_live_42',
    })
    clearStoredBridgeSession()
    expect(loadStoredBridgeSession()).toEqual({
      baseUrl: 'http://127.0.0.1:9477',
      token: '',
    })
  })

  it('probes health, auto-pairs on loopback, scans discovery, manages Stage 2 hubs & Stage 3 anchors', async () => {
    const calls: Array<{ method: string; url: string; body?: string }> = []

    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      const method = init?.method ?? 'GET'
      calls.push({ method, url, body: typeof init?.body === 'string' ? init.body : undefined })

      if (url.endsWith('/api/v1/health')) {
        return new Response(
          JSON.stringify({
            status: 'ok',
            ok: true,
            service: 'netdeck-bridge',
            version: '0.2.0',
            mode: 'live',
            pair_required: true,
            auto_pair_available: true,
            bridge_id: 'br-mac-01',
            hostname: 'StudioMac.local',
            devices_count: 3,
            live_ready_count: 2,
            pairing_required_count: 1,
            ws_path: '/ws/telemetry',
            discovery_path: '/api/v1/discovery/scan',
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/pair/auto') && method === 'POST') {
        return new Response(
          JSON.stringify({
            token: 'sess_auto_01',
            expires_at: '2026-12-10T12:00:00Z',
            scopes: ['telemetry:read', 'stream:read', 'actions:execute', 'config:write'],
            session_id: 's-auto-1',
            mode: 'live',
            auto_paired: true,
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/discovery/scan') && method === 'POST') {
        const headers = new Headers(init?.headers)
        expect(headers.get('Authorization')).toBe('Bearer sess_auto_01')
        return new Response(
          JSON.stringify({
            ok: true,
            scan_id: 'scan-101',
            scanning: false,
            scanned_at: '2026-12-03T05:00:00Z',
            duration_ms: 820,
            counts: { total: 2, live_ready: 1, pairing_required: 1, configured: 0 },
            devices: [
              {
                id: 'mac-studio',
                name: 'Mac Studio',
                kind: 'workstation',
                status: 'online',
                onboarding_status: 'LIVE_READY',
                protocol: 'mac',
                protocols: ['mac', 'ssh'],
                ip: '127.0.0.1',
                has_video: true,
                stream_url: '/stream/mac-studio.mjpeg',
                snapshot_url: '/api/v1/devices/mac-studio/snapshot.jpg',
                actions: [
                  {
                    id: 'lock-screen',
                    label: 'Lock Screen',
                    tier: 3,
                    ram_cost: 6,
                    cooldown_sec: 10,
                    cooldown_remaining_ms: 0,
                    requires_confirm: true,
                    hold_ms: 1500,
                  },
                ],
              },
              {
                id: 'cam-front',
                name: 'Front Camera',
                kind: 'camera',
                status: 'pairing_required',
                onboarding_status: 'PAIRING_REQUIRED',
                pairing_hint: 'Enter ONVIF credentials in Stage 2',
                protocol: 'onvif',
                protocols: ['onvif', 'rtsp'],
                ip: '192.0.2.55',
                port: 554,
                has_video: false,
                stream_url: '',
                snapshot_url: '',
                actions: [],
              },
            ],
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/hubs') && method === 'GET') {
        return new Response(
          JSON.stringify({
            home_assistant: { configured: true, connected: true, url: 'http://ha.local:8123', entity_count: 14 },
            matter: { configured: false, connected: false },
            miio_devices: [],
            onvif_cameras: [],
            smart_tvs: [],
            compute_hosts: [],
          }),
          { status: 200 },
        )
      }
      if (url.includes('/api/v1/hubs/')) {
        return new Response(JSON.stringify({ ok: true }), { status: 200 })
      }
      if (url.endsWith('/api/v1/anchors') && method === 'POST') {
        const body = JSON.parse(String(init?.body ?? '{}'))
        return new Response(JSON.stringify({ ok: true, anchor: body }), { status: 200 })
      }
      if (url.endsWith('/api/v1/anchors/mac-studio') && method === 'DELETE') {
        return new Response(JSON.stringify({ ok: true, device_id: 'mac-studio' }), { status: 200 })
      }
      if (url.endsWith('/api/v1/actions/confirm') && method === 'POST') {
        return new Response(
          JSON.stringify({
            confirm_token: 'ctok_1500',
            expires_at: '2026-12-03T05:05:00Z',
            device_id: 'mac-studio',
            action_id: 'lock-screen',
            hold_ms: 1500,
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/actions/execute') && method === 'POST') {
        return new Response(
          JSON.stringify({
            code: 'confirmation_required',
            message: 'Hold 1.5s to confirm',
            confirm_token: 'ctok_1500',
          }),
          { status: 428 },
        )
      }
      return new Response('{}', { status: 404 })
    })

    const client = new NetdeckBridgeClient({
      baseUrl: 'http://127.0.0.1:9477',
      fetchImpl: fetchMock as unknown as typeof fetch,
      wsImpl: FakeWebSocket as unknown as typeof WebSocket,
    })

    const health = await client.checkHealth()
    expect(health.mode).toBe('live')
    expect(health.auto_pair_available).toBe(true)
    expect(health.live_ready_count).toBe(2)

    const paired = await client.autoPair('NetSight Test')
    expect(paired.token).toBe('sess_auto_01')
    expect(client.getToken()).toBe('sess_auto_01')

    const scan = await client.scanDiscovery({ method: 'POST' })
    expect(scan.counts.live_ready).toBe(1)
    expect(scan.counts.pairing_required).toBe(1)
    expect(client.getStreamUrl(scan.devices[0])).toBe(
      'http://127.0.0.1:9477/stream/mac-studio.mjpeg',
    )
    // T25: the stream URL must not carry the paired token in its query.
    expect(client.getStreamUrl(scan.devices[0])).not.toContain('sess_auto_01')
    // Devices with has_video:false must NEVER return a fake stream URL
    expect(client.getStreamUrl(scan.devices[1])).toBeUndefined()
    expect(scan.devices[0].actions[0].hold_ms).toBe(1500)

    const hubs = await client.fetchHubs()
    expect(hubs.home_assistant.connected).toBe(true)
    expect(hubs.home_assistant.entity_count).toBe(14)

    await client.saveHomeAssistant({ url: 'http://ha.local:8123', token: 'secret-tok' })
    await client.saveMatter({ ws_url: 'ws://127.0.0.1:5580/ws' })
    await client.saveMiIO({ name: 'Desk Lamp', ip: '192.0.2.70', token: '0123456789abcdef0123456789abcdef' })
    await client.saveONVIF({ name: 'Entry Cam', host: '192.0.2.55', port: 554, username: 'admin' })
    await client.saveSmartTV({ name: 'Living OLED', protocol: 'webos', host: '192.0.2.80' })
    await client.saveComputeHost({ name: 'Build Box', protocol: 'ssh', host: '192.0.2.90', user: 'dev' })

    const endpointsHit = calls.map((c) => `${c.method} ${c.url.replace('http://127.0.0.1:9477', '')}`)
    expect(endpointsHit).toContain('POST /api/v1/hubs/home-assistant')
    expect(endpointsHit).toContain('POST /api/v1/hubs/matter')
    expect(endpointsHit).toContain('POST /api/v1/hubs/miio')
    expect(endpointsHit).toContain('POST /api/v1/hubs/onvif')
    expect(endpointsHit).toContain('POST /api/v1/hubs/tv')
    expect(endpointsHit).toContain('POST /api/v1/hubs/compute')

    const pinned = await client.upsertAnchor({
      device_id: 'mac-studio',
      world_anchor_uuid: 'uuid-1',
      label: 'Mac Studio',
      kind: 'workstation',
      world_x: 0.2,
      world_y: 1.1,
      world_z: -1.4,
      viewport_x: 42,
      viewport_y: 55,
    })
    expect(pinned.ok).toBe(true)
    expect(pinned.anchor.device_id).toBe('mac-studio')
    await client.deleteAnchor('mac-studio')

    const confirm = await client.requestConfirmToken('mac-studio', 'lock-screen')
    expect(confirm.hold_ms).toBe(1500)

    await expect(client.executeAction('mac-studio', 'lock-screen')).rejects.toMatchObject({
      name: 'BridgeRequestError',
      detail: {
        status: 428,
        code: 'confirmation_required',
        message: 'Hold 1.5s to confirm',
        confirm_token: 'ctok_1500',
      },
    } satisfies Partial<BridgeRequestError>)
  })

  it('handles all v2 WS envelopes and reconnects with 1s -> 2s -> 4s -> 8s -> 15s exponential backoff', async () => {
    vi.useFakeTimers()
    try {
      const createdSockets: FakeWebSocket[] = []
      class TrackingWS extends FakeWebSocket {
        constructor(url: string) {
          super(url)
          createdSockets.push(this)
        }
      }

      const client = new NetdeckBridgeClient({
        baseUrl: 'http://127.0.0.1:9477',
        token: 'tok_ws_live',
        wsImpl: TrackingWS as unknown as typeof WebSocket,
      })

      const onTelemetry = vi.fn()
      const onActionEvent = vi.fn()
      const onDiscoveryUpdate = vi.fn()
      const onDeviceState = vi.fn()
      const onReconnecting = vi.fn()

      const disconnect = client.connectTelemetry({
        onTelemetry,
        onActionEvent,
        onDiscoveryUpdate,
        onDeviceState,
        onReconnecting,
      })

      await Promise.resolve()
      expect(createdSockets).toHaveLength(1)

      const ws0 = createdSockets[0]
      ws0.onmessage?.({
        data: JSON.stringify({
          type: 'telemetry',
          seq: 1,
          timestamp: '2026-12-03T05:01:00Z',
          payload: {
            mode: 'live',
            host: {
              hostname: 'StudioMac',
              cpu_percent: 38.2,
              ram_percent: 54.0,
              ram_used_gb: 34.5,
              ram_total_gb: 64,
              gpu_available: false,
              gpu_percent: null,
              thermal_available: true,
              thermal_c: 49.5,
            },
            ram_budget: { available: 10, available_int: 10, max: 12, recharge_per_sec: 1.0, updated_at: '2026-12-03T05:01:00Z' },
            devices: [],
          },
        }),
      } as MessageEvent)
      expect(onTelemetry).toHaveBeenCalledTimes(1)
      expect(onTelemetry.mock.calls[0][0].host.gpu_percent).toBeNull()
      expect(onTelemetry.mock.calls[0][0].host.thermal_c).toBe(49.5)

      ws0.onmessage?.({
        data: JSON.stringify({
          type: 'discovery_update',
          timestamp: '2026-12-03T05:01:02Z',
          payload: {
            scan_id: 'scan-2',
            devices: [{ id: 'tv-living', name: 'LG OLED', kind: 'tv', protocol: 'webos', onboarding_status: 'PAIRING_REQUIRED' }],
          },
        }),
      } as MessageEvent)
      expect(onDiscoveryUpdate).toHaveBeenCalledTimes(1)
      expect(onDiscoveryUpdate.mock.calls[0][0].devices[0].id).toBe('tv-living')

      ws0.onmessage?.({
        data: JSON.stringify({
          type: 'device_state',
          timestamp: '2026-12-03T05:01:03Z',
          payload: { device_id: 'tv-living', status: 'configured', onboarding_status: 'CONFIGURED' },
        }),
      } as MessageEvent)
      expect(onDeviceState).toHaveBeenCalledTimes(1)
      expect(onDeviceState.mock.calls[0][0].onboarding_status).toBe('CONFIGURED')

      ws0.onmessage?.({
        data: JSON.stringify({
          type: 'action_event',
          timestamp: '2026-12-03T05:01:04Z',
          payload: {
            execution_id: 'ex-1',
            device_id: 'tv-living',
            device_name: 'LG OLED',
            action_id: 'mute',
            label: 'Mute',
            tier: 2,
            ram_cost: 4,
            ok: true,
            output: 'Muted',
            timestamp: '2026-12-03T05:01:04Z',
          },
        }),
      } as MessageEvent)
      expect(onActionEvent).toHaveBeenCalledTimes(1)

      // Verify exponential backoff sequence 1000 -> 2000 -> 4000 -> 8000 -> 15000
      expect(RECONNECT_BACKOFF_MS).toEqual([1000, 2000, 4000, 8000, 15000])
      for (let i = 0; i < RECONNECT_BACKOFF_MS.length; i++) {
        const current = createdSockets[createdSockets.length - 1]
        current.simulateServerClose(1006, 'lost')
        expect(onReconnecting).toHaveBeenLastCalledWith(i + 1, RECONNECT_BACKOFF_MS[i])
        vi.advanceTimersByTime(RECONNECT_BACKOFF_MS[i])
        expect(createdSockets).toHaveLength(i + 2)
      }

      disconnect()
    } finally {
      vi.useRealTimers()
    }
  })
})
