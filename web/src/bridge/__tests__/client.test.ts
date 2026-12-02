import { describe, expect, it, vi } from 'vitest'
import {
  BridgeRequestError,
  buildAuthedMediaUrl,
  buildWsUrl,
  NetdeckBridgeClient,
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

  close() {
    this.readyState = 3
  }
}

describe('NetdeckBridgeClient (#14 contract)', () => {
  it('builds authenticated WebSocket and MJPEG URLs with query token', () => {
    expect(buildWsUrl('http://127.0.0.1:9477/', '/ws/telemetry', 'tok_abc')).toBe(
      'ws://127.0.0.1:9477/ws/telemetry?token=tok_abc',
    )
    expect(buildAuthedMediaUrl('http://127.0.0.1:9477', '/stream/workstation-mac.mjpeg', 'tok_abc')).toBe(
      'http://127.0.0.1:9477/stream/workstation-mac.mjpeg?token=tok_abc',
    )
  })

  it('probes health, claims pairing token, fetches devices, and executes actions', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input)
      if (url.endsWith('/api/v1/health')) {
        return new Response(
          JSON.stringify({
            status: 'ok',
            service: 'netdeck-bridge',
            version: '0.1.0',
            mode: 'demo',
            pair_required: true,
            demo_pair_code: '654321',
            ws_path: '/ws/telemetry',
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/pair/claim')) {
        return new Response(
          JSON.stringify({
            token: 'sess_tok_99',
            expires_at: '2026-12-03T12:00:00Z',
            scopes: ['telemetry:read', 'stream:read', 'actions:execute'],
            session_id: 's1',
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/devices')) {
        const headers = new Headers(init?.headers)
        expect(headers.get('Authorization')).toBe('Bearer sess_tok_99')
        return new Response(
          JSON.stringify({
            mode: 'demo',
            timestamp: '2026-12-03T04:00:00Z',
            ram_budget: { available: 12, available_int: 12, max: 12, recharge_per_sec: 1.0, updated_at: '2026-12-03T04:00:00Z' },
            devices: [
              {
                id: 'workstation-mac',
                name: 'Workstation Mac',
                kind: 'workstation',
                status: 'online',
                signal_strength: -39,
                latency_ms: 4.1,
                stream_url: '/stream/workstation-mac.mjpeg',
                snapshot_url: '/api/v1/devices/workstation-mac/snapshot.jpg',
                actions: [
                  { id: 'snapshot', label: 'Snapshot', tier: 1, ram_cost: 2, cooldown_sec: 4, cooldown_remaining_ms: 0, requires_confirm: false },
                ],
              },
            ],
          }),
          { status: 200 },
        )
      }
      if (url.endsWith('/api/v1/actions/execute')) {
        return new Response(
          JSON.stringify({
            code: 'confirmation_required',
            message: 'Confirm Tier-3 action',
            confirm_token: 'ctok_live_1',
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
    expect(health.demo_pair_code).toBe('654321')

    const claimed = await client.claimPairing('654321')
    expect(claimed.token).toBe('sess_tok_99')
    expect(client.getToken()).toBe('sess_tok_99')

    const devicesRes = await client.fetchDevices()
    expect(devicesRes.devices).toHaveLength(1)
    expect(devicesRes.devices[0].spatial.zone).toBe('DESK-CORE')

    await expect(client.executeAction('workstation-mac', 'isolate-node')).rejects.toMatchObject({
      name: 'BridgeRequestError',
      detail: {
        status: 428,
        code: 'confirmation_required',
        message: 'Confirm Tier-3 action',
        confirm_token: 'ctok_live_1',
      },
    } satisfies Partial<BridgeRequestError>)
  })

  it('streams and normalizes WebSocket telemetry envelopes', async () => {
    let createdWs: FakeWebSocket | null = null
    class TrackingWS extends FakeWebSocket {
      constructor(url: string) {
        super(url)
        createdWs = this
      }
    }

    const client = new NetdeckBridgeClient({
      baseUrl: 'http://127.0.0.1:9477',
      token: 'tok_ws',
      wsImpl: TrackingWS as unknown as typeof WebSocket,
    })

    const onTelemetry = vi.fn()
    const onOpen = vi.fn()
    const disconnect = client.connectTelemetry({ onOpen, onTelemetry })

    await Promise.resolve()
    expect(onOpen).toHaveBeenCalledTimes(1)
    expect(createdWs).not.toBeNull()
    expect(createdWs!.url).toContain('token=tok_ws')

    createdWs!.onmessage?.({
      data: JSON.stringify({
        type: 'telemetry',
        seq: 1,
        timestamp: '2026-12-03T04:01:00Z',
        payload: {
          mode: 'demo',
          host: { cpu_percent: 44.5, ram_percent: 62.0, thermal_c: 53.0 },
          ram_budget: { available: 10, available_int: 10, max: 12, recharge_per_sec: 1.0, updated_at: '2026-12-03T04:01:00Z' },
          devices: [{ id: 'room-lighting', name: 'Room Lighting Node', kind: 'smart_node', status: 'dimmed', actions: [] }],
        },
      }),
    } as MessageEvent)

    expect(onTelemetry).toHaveBeenCalledTimes(1)
    const payload = onTelemetry.mock.calls[0][0]
    expect(payload.host.cpu_percent).toBe(44.5)
    expect(payload.ram_budget.available_int).toBe(10)
    expect(payload.devices[0].id).toBe('room-lighting')

    disconnect()
  })
})
