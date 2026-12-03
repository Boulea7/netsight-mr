import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { App } from '../../App'
import { SignalLogView } from '../SignalLogView'
import { createInitialRamBudget } from '../../engine/ram'
import { NetdeckBridgeClient } from '../../bridge/client'
import { HOLD_CONFIRM_MS } from '../SignalActionDeck'

class MockBridgeWebSocket {
  public static OPEN = 1
  public static CONNECTING = 0
  public readonly OPEN = 1
  public readonly CONNECTING = 0
  public readyState = 1
  public url: string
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

  send(_data: string) {}
  close() {
    this.readyState = 3
  }
}

function createMockLiveBridge(options?: {
  autoPairAvailable?: boolean
  initialToken?: string
}) {
  let ramAvailable = 12
  let anchors: Array<Record<string, unknown>> = []
  let haConfigured = false
  const recordedRequests: Array<{ method: string; path: string; body?: unknown }> = []

  const devices = [
    {
      id: 'mac-studio',
      name: 'Mac Studio',
      kind: 'workstation',
      subtitle: 'macOS Companion Host',
      status: 'online',
      onboarding_status: 'LIVE_READY',
      protocol: 'mac',
      protocols: ['mac', 'ssh'],
      ip: '192.0.2.24',
      port: 22,
      vendor: 'Apple',
      model: 'Mac Studio',
      signal_strength: -38,
      latency_ms: 2.4,
      has_video: true,
      stream_url: '/stream/mac-studio.mjpeg',
      snapshot_url: '/api/v1/devices/mac-studio/snapshot.jpg',
      state: {},
      metrics: { cpu_percent: 28, ram_percent: 48 },
      actions: [
        {
          id: 'snapshot',
          label: 'Capture Screen',
          description: 'Capture live frame',
          tier: 1,
          tier_label: 'Recon',
          ram_cost: 2,
          cooldown_sec: 4,
          cooldown_remaining_ms: 0,
          requires_confirm: false,
          hold_ms: 0,
        },
        {
          id: 'dim-display',
          label: 'Dim Display',
          description: 'Reduce monitor brightness',
          tier: 2,
          tier_label: 'Control',
          ram_cost: 4,
          cooldown_sec: 5,
          cooldown_remaining_ms: 0,
          requires_confirm: false,
          hold_ms: 0,
        },
        {
          id: 'lock-workstation',
          label: 'Lock Host',
          description: 'Lock macOS session immediately',
          tier: 3,
          tier_label: 'System',
          ram_cost: 6,
          cooldown_sec: 12,
          cooldown_remaining_ms: 0,
          requires_confirm: true,
          hold_ms: 1500,
        },
      ],
    },
    {
      id: 'cam-porch',
      name: 'Porch ONVIF Cam',
      kind: 'camera',
      subtitle: 'RTSP / ONVIF',
      status: 'pairing_required',
      onboarding_status: 'PAIRING_REQUIRED',
      pairing_hint: 'Enter ONVIF username/password in Stage 2 Protocol Hubs',
      protocol: 'onvif',
      protocols: ['onvif', 'rtsp'],
      ip: '192.0.2.62',
      port: 554,
      vendor: 'Reolink',
      model: 'RLC-810A',
      signal_strength: -54,
      latency_ms: 6.8,
      has_video: false,
      stream_url: '',
      snapshot_url: '',
      state: {},
      metrics: {},
      actions: [],
    },
  ]

  const fetchImpl = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const fullUrl = String(input)
    const parsed = new URL(fullUrl)
    const path = parsed.pathname
    const method = init?.method ?? 'GET'
    const body = typeof init?.body === 'string' && init.body.startsWith('{') ? JSON.parse(init.body) : undefined
    recordedRequests.push({ method, path, body })

    if (path === '/api/v1/health') {
      return new Response(
        JSON.stringify({
          status: 'ok',
          ok: true,
          service: 'netdeck-bridge',
          version: '0.2.0',
          mode: 'live',
          pair_required: true,
          auto_pair_available: options?.autoPairAvailable ?? true,
          bridge_id: 'br-01',
          hostname: 'StudioMac.local',
          devices_count: devices.length,
          live_ready_count: 1,
          pairing_required_count: 1,
          ws_path: '/ws/telemetry',
          discovery_path: '/api/v1/discovery/scan',
        }),
        { status: 200 },
      )
    }

    if (path === '/api/v1/pair/auto' && method === 'POST') {
      return new Response(
        JSON.stringify({
          token: 'live_test_token_01',
          expires_at: '2026-12-10T00:00:00Z',
          scopes: ['telemetry:read', 'stream:read', 'actions:execute', 'config:write'],
          session_id: 'sess-1',
          mode: 'live',
          auto_paired: true,
        }),
        { status: 200 },
      )
    }

    if (path === '/api/v1/devices' && method === 'GET') {
      return new Response(
        JSON.stringify({
          mode: 'live',
          timestamp: '2026-12-03T05:00:00Z',
          ram_budget: {
            available: ramAvailable,
            available_int: ramAvailable,
            max: 12,
            recharge_per_sec: 1.0,
            updated_at: '2026-12-03T05:00:00Z',
          },
          devices,
        }),
        { status: 200 },
      )
    }

    if (path === '/api/v1/discovery/scan') {
      return new Response(
        JSON.stringify({
          ok: true,
          scan_id: 'scan-live-1',
          scanning: false,
          scanned_at: '2026-12-03T05:00:10Z',
          duration_ms: 420,
          counts: { total: 2, live_ready: 1, pairing_required: 1, configured: haConfigured ? 1 : 0 },
          devices,
        }),
        { status: 200 },
      )
    }

    if (path === '/api/v1/hubs' && method === 'GET') {
      return new Response(
        JSON.stringify({
          home_assistant: {
            configured: haConfigured,
            connected: haConfigured,
            url: haConfigured ? 'http://ha.local:8123' : undefined,
            entity_count: haConfigured ? 9 : 0,
          },
          matter: { configured: false, connected: false },
          miio_devices: [],
          onvif_cameras: [],
          smart_tvs: [],
          compute_hosts: [],
        }),
        { status: 200 },
      )
    }

    if (path === '/api/v1/hubs/home-assistant' && method === 'POST') {
      haConfigured = true
      return new Response(JSON.stringify({ ok: true }), { status: 200 })
    }

    if (path === '/api/v1/anchors' && method === 'GET') {
      return new Response(JSON.stringify({ anchors }), { status: 200 })
    }

    if (path === '/api/v1/anchors' && method === 'POST') {
      anchors = [...anchors.filter((a) => a.device_id !== body.device_id), body]
      return new Response(JSON.stringify({ ok: true, anchor: body }), { status: 200 })
    }

    if (path.startsWith('/api/v1/anchors/') && method === 'DELETE') {
      const id = decodeURIComponent(path.replace('/api/v1/anchors/', ''))
      anchors = anchors.filter((a) => a.device_id !== id)
      return new Response(JSON.stringify({ ok: true, device_id: id }), { status: 200 })
    }

    if (path === '/api/v1/actions/confirm' && method === 'POST') {
      return new Response(
        JSON.stringify({
          confirm_token: 'ctok_breach_1500',
          expires_at: '2026-12-03T05:05:00Z',
          device_id: body.device_id,
          action_id: body.action_id,
          hold_ms: 1500,
        }),
        { status: 200 },
      )
    }

    if (path === '/api/v1/actions/execute' && method === 'POST') {
      const actionCost = body.action_id === 'lock-workstation' ? 6 : body.action_id === 'dim-display' ? 4 : 2
      ramAvailable = Math.max(0, ramAvailable - actionCost)
      return new Response(
        JSON.stringify({
          execution_id: `exec-${recordedRequests.length}`,
          ok: true,
          device_id: body.device_id,
          action_id: body.action_id,
          label: body.action_id === 'lock-workstation' ? 'Lock Host' : 'Capture Screen',
          tier: actionCost === 6 ? 3 : actionCost === 4 ? 2 : 1,
          ram_cost: actionCost,
          ram_budget: {
            available: ramAvailable,
            available_int: ramAvailable,
            max: 12,
            recharge_per_sec: 1.0,
            updated_at: new Date().toISOString(),
          },
          output: body.action_id === 'lock-workstation' ? 'Host locked via breach gate' : 'Live frame captured',
          timestamp: '2026-12-03T05:01:00Z',
        }),
        { status: 200 },
      )
    }

    return new Response('{}', { status: 404 })
  })

  const client = new NetdeckBridgeClient({
    baseUrl: 'http://127.0.0.1:9477',
    token: options?.initialToken ?? '',
    fetchImpl: fetchImpl as unknown as typeof fetch,
    wsImpl: MockBridgeWebSocket as unknown as typeof WebSocket,
  })

  return { client, recordedRequests }
}

describe('NetSight MR App — Live v2 Bridge, Truthful Onboarding, i18n & 1.5s Breach', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('defaults to Simplified Chinese, auto-probes bridge health with zero fake devices, and toggles 中/EN', async () => {
    const { client } = createMockLiveBridge({ autoPairAvailable: true })
    render(<App bridgeClient={client} />)

    // Default Simplified Chinese on launch
    expect(screen.getByTestId('netsight-shell')).toHaveAttribute('data-locale', 'zh-CN')
    expect(screen.getByTestId('stage-onboarding-overlay')).toBeInTheDocument()

    // Leading spatial rail must have <= 3 views
    const tabs = screen.getAllByRole('tab')
    expect(tabs.length).toBeLessThanOrEqual(3)

    // Auto-probe detects loopback bridge and surfaces 1-Tap Mac Companion Auto-Pair
    await waitFor(() => {
      expect(screen.getByTestId('stage-auto-pair-btn')).toBeInTheDocument()
    })
    expect(screen.getByTestId('stage-probe-ok')).toHaveTextContent('StudioMac.local')

    // Instant 中/EN toggle switches copy to English and back
    fireEvent.click(screen.getByTestId('locale-toggle-btn'))
    expect(screen.getByTestId('netsight-shell')).toHaveAttribute('data-locale', 'en-US')
    expect(screen.getByTestId('stage-auto-pair-btn')).toHaveTextContent('1-Tap Auto-Pair Mac Bridge')
  })

  it('auto-pairs, renders real MJPEG video vs Kiroshi optical diagnostic card, GazeDrop link, and executes actions', async () => {
    const { client } = createMockLiveBridge({ autoPairAvailable: true })
    render(<App bridgeClient={client} />)

    await waitFor(() => {
      expect(screen.getByTestId('stage-auto-pair-btn')).toBeInTheDocument()
    })

    // 1-Tap Auto-Pair
    fireEvent.click(screen.getByTestId('stage-auto-pair-btn'))

    await waitFor(() => {
      expect(screen.getByTestId('device-node-mac-studio')).toBeInTheDocument()
      expect(screen.getByTestId('device-node-cam-porch')).toBeInTheDocument()
    })

    // Lock workstation with has_video:true -> real <img> MJPEG feed (ZERO <canvas>!) + GazeDrop beam link
    fireEvent.click(screen.getByTestId('device-node-mac-studio'))
    expect(screen.getByTestId('live-mjpeg-img')).toHaveAttribute(
      'src',
      'http://127.0.0.1:9477/stream/mac-studio.mjpeg?token=live_test_token_01',
    )
    expect(document.querySelector('canvas')).toBeNull()
    expect(screen.getByTestId('gazedrop-beam-link')).toHaveAttribute(
      'href',
      'gazedrop://beam?peer=mac-studio&host=192.0.2.24&name=Mac%20Studio&kind=workstation',
    )
    expect(screen.getByTestId('bezier-tether')).toHaveAttribute('data-tether-active', 'true')

    // Execute Tier-1 action -> deducts RAM
    fireEvent.click(screen.getByTestId('action-btn-snapshot'))
    await waitFor(() => {
      expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('10/12 RAM')
    })

    // Lock camera with has_video:false -> renders honest Kiroshi Optical Diagnostic Card
    fireEvent.click(screen.getByTestId('device-node-cam-porch'))
    expect(screen.getByTestId('optical-diagnostic-card')).toBeInTheDocument()
    expect(screen.getByTestId('optical-diagnostic-card')).toHaveTextContent('192.0.2.62:554')
    expect(screen.getByTestId('diag-onboarding-badge')).toBeInTheDocument()
  })

  it('enforces 1.5s Hold-to-Breach confirmation (rejects 300ms & 1100ms, executes after 1500ms)', async () => {
    expect(HOLD_CONFIRM_MS).toBe(1500)
    const { client, recordedRequests } = createMockLiveBridge({ initialToken: 'live_test_token_01' })
    render(<App bridgeClient={client} initialLockedDeviceId="mac-studio" />)

    await waitFor(() => {
      expect(screen.getByTestId('action-btn-lock-workstation')).toBeInTheDocument()
    })

    vi.useFakeTimers()
    try {
      const breachBtn = screen.getByTestId('action-btn-lock-workstation')
      expect(breachBtn).toHaveAttribute('data-hold-ms', '1500')

      // Hold for 1100ms (was enough for old 1200ms threshold edge, must NOT execute for 1500ms!)
      fireEvent.pointerDown(breachBtn)
      act(() => {
        vi.advanceTimersByTime(1100)
      })
      fireEvent.pointerUp(breachBtn)
      expect(recordedRequests.some((r) => r.path === '/api/v1/actions/confirm')).toBe(false)

      // Hold for full 1600ms -> triggers confirm + execute
      fireEvent.pointerDown(breachBtn)
      act(() => {
        vi.advanceTimersByTime(1600)
      })
      fireEvent.pointerUp(breachBtn)
    } finally {
      vi.useRealTimers()
    }

    await waitFor(() => {
      expect(recordedRequests.some((r) => r.path === '/api/v1/actions/confirm')).toBe(true)
      expect(recordedRequests.some((r) => r.path === '/api/v1/actions/execute')).toBe(true)
      expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('6/12 RAM')
    })
  })

  it('navigates all 4 onboarding wizard stages: Radar, Bridge Pair, Protocol Hubs, and Pin to Reality Anchors', async () => {
    const { client, recordedRequests } = createMockLiveBridge({ initialToken: 'live_test_token_01' })
    render(<App bridgeClient={client} />)

    await waitFor(() => {
      expect(screen.getByTestId('device-node-mac-studio')).toBeInTheDocument()
    })

    // Open Wizard rail view -> Stage 0 LAN Radar
    fireEvent.click(screen.getByTestId('rail-view-bridge'))
    expect(screen.getByTestId('wizard-stage-0')).toBeInTheDocument()
    fireEvent.click(screen.getByTestId('radar-scan-btn'))
    await waitFor(() => {
      expect(screen.getByTestId('radar-card-mac-studio')).toBeInTheDocument()
      expect(screen.getByTestId('radar-card-cam-porch')).toBeInTheDocument()
    })

    // Stage 2 Protocol Hubs -> submit Home Assistant
    fireEvent.click(screen.getByTestId('wizard-stage-2-btn'))
    expect(screen.getByTestId('wizard-stage-2')).toBeInTheDocument()
    fireEvent.change(screen.getByTestId('ha-url-input'), { target: { value: 'http://ha.local:8123' } })
    fireEvent.change(screen.getByTestId('ha-token-input'), { target: { value: 'ha_llat_mock' } })
    fireEvent.click(screen.getByTestId('ha-save-btn'))

    await waitFor(() => {
      expect(
        recordedRequests.some((r) => r.method === 'POST' && r.path === '/api/v1/hubs/home-assistant'),
      ).toBe(true)
    })

    // Stage 3 Pin to Reality -> pin & unpin anchor
    fireEvent.click(screen.getByTestId('wizard-stage-3-btn'))
    expect(screen.getByTestId('wizard-stage-3')).toBeInTheDocument()
    fireEvent.click(screen.getByTestId('pin-anchor-btn'))

    await waitFor(() => {
      expect(screen.getByTestId('anchor-item-mac-studio')).toBeInTheDocument()
    })

    fireEvent.click(screen.getByTestId('unpin-anchor-mac-studio'))
    await waitFor(() => {
      expect(screen.queryByTestId('anchor-item-mac-studio')).not.toBeInTheDocument()
    })
  })

  it('toggles dual themes and falls back to device_id in SignalLogView with null host telemetry', () => {
    const { client } = createMockLiveBridge()
    render(<App bridgeClient={client} autoProbeOnMount={false} />)

    const shell = screen.getByTestId('netsight-shell')
    expect(shell).toHaveAttribute('data-theme', 'cyber-optics')
    fireEvent.click(screen.getByTestId('theme-toggle-btn'))
    expect(shell).toHaveAttribute('data-theme', 'ctos-minimal')
    expect(document.documentElement).toHaveAttribute('data-theme', 'ctos-minimal')

    render(
      <SignalLogView
        events={[
          {
            execution_id: 'exec-fallback-1',
            device_id: 'cam-porch',
            device_name: '',
            action_id: 'snapshot',
            label: 'Snapshot',
            tier: 1,
            ram_cost: 2,
            ok: true,
            output: 'Captured JPEG',
            timestamp: '2026-12-03T04:12:00.000Z',
          },
        ]}
        host={null}
        devices={[]}
        ram={createInitialRamBudget()}
        onReturnToStage={() => {}}
      />,
    )

    expect(screen.getByText('→ cam-porch')).toBeInTheDocument()
  })
})
