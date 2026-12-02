import { useCallback, useEffect, useReducer, useRef, useState } from 'react'
import type {
  ActionEvent,
  AestheticTheme,
  ConnectionMode,
  DeviceNode,
  HealthResponse,
  HostTelemetry,
  RamBudget,
  RailView,
  SignalAction,
} from './protocol/types'
import {
  acquisitionReducer,
  createInitialAcquisitionState,
  DEFAULT_DWELL_LOCK_MS,
} from './engine/fsm'
import { computeRechargedRam } from './engine/ram'
import { mergeActionEvents } from './engine/events'
import { SimGridEngine } from './engine/simgrid'
import {
  BridgeRequestError,
  DEFAULT_BRIDGE_URL,
  NetdeckBridgeClient,
} from './bridge/client'
import { tacticalSfx } from './audio/sfx'
import { SpatialRail } from './components/SpatialRail'
import { SpatialStage } from './components/SpatialStage'
import { BottomStatusPill } from './components/BottomStatusPill'
import { SignalLogView } from './components/SignalLogView'
import { BridgeConnectView } from './components/BridgeConnectView'

export interface NetSightAppProps {
  initialTheme?: AestheticTheme
  initialLockedDeviceId?: string | null
  bridgeClient?: NetdeckBridgeClient
}

export function App({
  initialTheme = 'cyber-optics',
  initialLockedDeviceId = null,
  bridgeClient: injectedBridgeClient,
}: NetSightAppProps = {}) {
  const simRef = useRef<SimGridEngine | null>(null)
  if (!simRef.current) {
    simRef.current = new SimGridEngine(Date.now())
  }
  const initialSnap = simRef.current.getSnapshot(Date.now())

  const bridgeClientRef = useRef<NetdeckBridgeClient>(
    injectedBridgeClient ?? new NetdeckBridgeClient({ baseUrl: DEFAULT_BRIDGE_URL }),
  )
  const disconnectWsRef = useRef<(() => void) | null>(null)

  const [theme, setTheme] = useState<AestheticTheme>(initialTheme)
  const [activeView, setActiveView] = useState<RailView>('stage')
  const [mode, setMode] = useState<ConnectionMode>('simgrid')
  const [sfxEnabled, setSfxEnabled] = useState(false)

  const [devices, setDevices] = useState<DeviceNode[]>(initialSnap.devices)
  const devicesRef = useRef<DeviceNode[]>(initialSnap.devices)
  devicesRef.current = devices
  const [ram, setRam] = useState<RamBudget>(initialSnap.ram)
  const [host, setHost] = useState<HostTelemetry>(initialSnap.host)
  const [events, setEvents] = useState<ActionEvent[]>(initialSnap.events)
  const [errorBanner, setErrorBanner] = useState<string | null>(null)
  const [busyActionId, setBusyActionId] = useState<string | null>(null)

  const [bridgeUrl, setBridgeUrl] = useState(DEFAULT_BRIDGE_URL)
  const [bridgeConnected, setBridgeConnected] = useState(false)
  const [bridgeHealth, setBridgeHealth] = useState<HealthResponse | null>(null)
  const [bridgeStatusText, setBridgeStatusText] = useState(
    'Probe a running netdeck-bridge daemon or stay in SimGrid zero-backend mode.',
  )
  const [bridgeError, setBridgeError] = useState<string | null>(null)
  const [wsRttMs, setWsRttMs] = useState<number | null>(null)

  const [acquisition, dispatch] = useReducer(
    acquisitionReducer,
    initialLockedDeviceId,
    (lockedId) => {
      const base = createInitialAcquisitionState(Date.now())
      if (!lockedId) return base
      return acquisitionReducer(base, {
        type: 'LOCK_IMMEDIATE',
        deviceId: lockedId,
        openDeck: true,
        nowMs: Date.now(),
      })
    },
  )

  const prevPhaseRef = useRef(acquisition.phase)

  // Sync theme attribute on <html> for Cloud Crystal tokens
  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme)
  }, [theme])

  // Play subtle opt-in SFX strictly on lock/deck transitions (NEVER on hover/acquiring!)
  useEffect(() => {
    const prev = prevPhaseRef.current
    if (prev !== acquisition.phase) {
      if (acquisition.phase === 'LOCKED' && prev === 'ACQUIRING') {
        tacticalSfx.play('lock')
      } else if (acquisition.phase === 'DECK_OPEN' && prev !== 'DECK_OPEN') {
        tacticalSfx.play('deck_open')
      }
      prevPhaseRef.current = acquisition.phase
    }
  }, [acquisition.phase])

  // Clean up WebSocket on unmount
  useEffect(() => {
    return () => {
      disconnectWsRef.current?.()
      disconnectWsRef.current = null
    }
  }, [])

  // SimGrid 100ms smooth RAM recharge + cooldown update + 1s telemetry tick
  useEffect(() => {
    if (mode !== 'simgrid') return
    let tickCount = 0
    const timer = setInterval(() => {
      const now = Date.now()
      tickCount += 1
      const snap =
        tickCount % 8 === 0
          ? simRef.current!.tick(now)
          : simRef.current!.getSnapshot(now)
      setDevices(snap.devices)
      setRam(snap.ram)
      setHost(snap.host)
    }, 125)
    return () => clearInterval(timer)
  }, [mode])

  // Smooth local RAM/cooldown interpolation in live bridge mode between WS frames
  useEffect(() => {
    if (mode !== 'bridge') return
    const timer = setInterval(() => {
      const now = Date.now()
      setRam((prev) => computeRechargedRam(prev, now))
      setDevices((prev) =>
        prev.map((d) => ({
          ...d,
          actions: d.actions.map((a) => ({
            ...a,
            cooldown_remaining_ms: Math.max(0, a.cooldown_remaining_ms - 150),
          })),
        })),
      )
    }, 150)
    return () => clearInterval(timer)
  }, [mode])

  // Gaze dwell progress animation loop while ACQUIRING
  useEffect(() => {
    if (acquisition.phase !== 'ACQUIRING') return
    let rafId = 0
    const step = () => {
      dispatch({ type: 'GAZE_TICK', nowMs: Date.now(), dwellMs: DEFAULT_DWELL_LOCK_MS })
      rafId = requestAnimationFrame(step)
    }
    rafId = requestAnimationFrame(step)
    return () => cancelAnimationFrame(rafId)
  }, [acquisition.phase])

  // Keyboard ergonomics fallback (Escape to close/unlock, T to switch theme)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA') return

      if (e.key === 'Escape') {
        if (acquisition.phase === 'DECK_OPEN') {
          dispatch({ type: 'CLOSE_DECK', nowMs: Date.now() })
        } else if (acquisition.phase === 'LOCKED') {
          dispatch({ type: 'DISENGAGE', nowMs: Date.now() })
        }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [acquisition.phase])

  const handleToggleTheme = useCallback(() => {
    setTheme((prev) => (prev === 'cyber-optics' ? 'ctos-minimal' : 'cyber-optics'))
  }, [])

  const handleToggleSfx = useCallback(() => {
    setSfxEnabled((prev) => {
      const next = !prev
      tacticalSfx.setEnabled(next)
      if (next) tacticalSfx.play('lock')
      return next
    })
  }, [])

  const handleGazeEnter = useCallback((deviceId: string) => {
    dispatch({ type: 'GAZE_ENTER', deviceId, nowMs: Date.now() })
  }, [])

  const handleGazeLeave = useCallback((deviceId: string) => {
    dispatch({ type: 'GAZE_LEAVE', deviceId, nowMs: Date.now() })
  }, [])

  const handleSelectDevice = useCallback((deviceId: string) => {
    setErrorBanner(null)
    dispatch({ type: 'LOCK_IMMEDIATE', deviceId, openDeck: true, nowMs: Date.now() })
  }, [])

  const handleOpenDeck = useCallback(() => {
    setErrorBanner(null)
    dispatch({ type: 'OPEN_DECK', nowMs: Date.now() })
  }, [])

  const handleCloseDeck = useCallback(() => {
    setErrorBanner(null)
    dispatch({ type: 'CLOSE_DECK', nowMs: Date.now() })
  }, [])

  const handleDisengage = useCallback(() => {
    setErrorBanner(null)
    dispatch({ type: 'DISENGAGE', nowMs: Date.now() })
  }, [])

  const triggerActionPulse = useCallback((actionId: string) => {
    dispatch({ type: 'ACTION_PULSE', actionId, nowMs: Date.now() })
    setTimeout(() => {
      dispatch({ type: 'ACTION_PULSE', actionId: null, nowMs: Date.now() })
    }, 950)
  }, [])

  const handleExecuteAction = useCallback(
    async (deviceId: string, action: SignalAction, confirmed: boolean) => {
      setErrorBanner(null)
      setBusyActionId(action.id)
      try {
        if (mode === 'simgrid') {
          const now = Date.now()
          let confirmToken: string | undefined
          if (action.requires_confirm && confirmed) {
            const conf = simRef.current!.requestConfirm(deviceId, action.id, now)
            confirmToken = conf.confirm_token
          }
          const res = simRef.current!.executeAction(deviceId, action.id, confirmToken, now)
          const snap = simRef.current!.getSnapshot(now)
          setDevices(snap.devices)
          setRam(snap.ram)
          setHost(snap.host)
          setEvents(snap.events)

          if (!res.ok) {
            setErrorBanner(res.message)
            tacticalSfx.play('error')
          } else {
            triggerActionPulse(action.id)
            tacticalSfx.play(action.tier === 3 ? 'confirm_complete' : 'execute')
          }
          return
        }

        // Live netdeck-bridge execution
        const client = bridgeClientRef.current
        let confirmToken: string | undefined
        if (action.requires_confirm && confirmed) {
          const conf = await client.requestConfirmToken(deviceId, action.id)
          confirmToken = conf.confirm_token
        }
        const execRes = await client.executeAction(deviceId, action.id, confirmToken)
        setRam(execRes.ram_budget)
        const deviceName = devices.find((d) => d.id === deviceId)?.name ?? deviceId
        const newEvent: ActionEvent = {
          execution_id: execRes.execution_id,
          device_id: execRes.device_id,
          device_name: deviceName,
          action_id: execRes.action_id,
          label: execRes.label,
          tier: execRes.tier,
          ram_cost: execRes.ram_cost,
          ok: execRes.ok,
          output: execRes.output,
          timestamp: execRes.timestamp,
        }
        setEvents((prev) => mergeActionEvents(prev, [newEvent], devices))
        triggerActionPulse(action.id)
        tacticalSfx.play(action.tier === 3 ? 'confirm_complete' : 'execute')
      } catch (err) {
        if (err instanceof BridgeRequestError) {
          setErrorBanner(err.detail.message)
          if (err.detail.ram_budget) {
            setRam(err.detail.ram_budget)
          }
        } else {
          setErrorBanner(err instanceof Error ? err.message : 'Action execution failed')
        }
        tacticalSfx.play('error')
      } finally {
        setBusyActionId(null)
      }
    },
    [mode, devices, triggerActionPulse],
  )

  const handleSwitchToSimGrid = useCallback(() => {
    disconnectWsRef.current?.()
    disconnectWsRef.current = null
    setBridgeConnected(false)
    setWsRttMs(null)
    setBridgeError(null)
    setMode('simgrid')
    const snap = simRef.current!.getSnapshot(Date.now())
    setDevices(snap.devices)
    setRam(snap.ram)
    setHost(snap.host)
    setEvents(snap.events)
    setBridgeStatusText('Switched to SimGrid zero-backend spatial mode.')
  }, [])

  const handleProbeBridge = useCallback(async (url: string) => {
    setBridgeError(null)
    setBridgeUrl(url)
    const client = bridgeClientRef.current
    client.setBaseUrl(url)
    try {
      const health = await client.checkHealth()
      setBridgeHealth(health)
      setBridgeStatusText(
        `Bridge reachable (${health.mode} mode · v${health.version}). ${
          health.demo_pair_code ? 'Demo pairing code available.' : 'Enter 6-digit pairing code.'
        }`,
      )
    } catch (err) {
      setBridgeHealth(null)
      setBridgeError(
        err instanceof Error
          ? `Could not reach netdeck-bridge at ${url}: ${err.message}`
          : 'Could not reach bridge endpoint',
      )
    }
  }, [])

  const handleClaimAndConnect = useCallback(async (url: string, code: string) => {
    setBridgeError(null)
    setBridgeUrl(url)
    const client = bridgeClientRef.current
    client.setBaseUrl(url)

    try {
      await client.claimPairing(code, 'NetSight WebSpatial')
      const initialDevices = await client.fetchDevices()
      devicesRef.current = initialDevices.devices
      setDevices(initialDevices.devices)
      setRam(initialDevices.ram_budget)
      setEvents([])
      setMode('bridge')

      disconnectWsRef.current?.()
      disconnectWsRef.current = client.connectTelemetry({
        onOpen: () => {
          setBridgeConnected(true)
          setBridgeStatusText(`Connected to netdeck-bridge WebSocket (${initialDevices.mode} mode).`)
        },
        onTelemetry: (payload) => {
          setHost(payload.host)
          setRam(payload.ram_budget)
          const activeDevices = payload.devices.length > 0 ? payload.devices : devicesRef.current
          if (payload.devices.length > 0) {
            devicesRef.current = payload.devices
            setDevices(payload.devices)
          }
          if (payload.recent_events && payload.recent_events.length > 0) {
            setEvents((prev) => mergeActionEvents(prev, payload.recent_events!, activeDevices))
          }
        },
        onActionEvent: (evt) => {
          setEvents((prev) => mergeActionEvents(prev, [evt], devicesRef.current))
        },
        onPong: (rtt) => setWsRttMs(rtt),
        onClose: () => {
          setBridgeConnected(false)
          setBridgeStatusText('Bridge WebSocket closed — switch back to SimGrid or re-pair.')
        },
        onError: (msg) => {
          setBridgeError(msg)
        },
      })
      setActiveView('stage')
    } catch (err) {
      setBridgeError(
        err instanceof Error ? err.message : 'Pairing failed — verify 6-digit bridge code.',
      )
    }
  }, [])

  const getStreamUrl = useCallback(
    (device: DeviceNode) =>
      mode === 'bridge' ? bridgeClientRef.current.getStreamUrl(device) : undefined,
    [mode],
  )

  const getSnapshotUrl = useCallback(
    (device: DeviceNode) =>
      mode === 'bridge' ? bridgeClientRef.current.getSnapshotUrl(device) : undefined,
    [mode],
  )

  const lockedDevice = devices.find((d) => d.id === acquisition.lockedDeviceId) ?? null
  const latestEvent = events[0] ?? null

  return (
    <div className="netsight-shell" data-testid="netsight-shell" data-theme={theme}>
      <SpatialRail
        activeView={activeView}
        theme={theme}
        sfxEnabled={sfxEnabled}
        mode={mode}
        bridgeConnected={bridgeConnected}
        eventCount={events.length}
        onSelectView={setActiveView}
        onToggleTheme={handleToggleTheme}
        onToggleSfx={handleToggleSfx}
      />

      <main className="spatial-main-canvas">
        {activeView === 'stage' && (
          <SpatialStage
            devices={devices}
            ram={ram}
            host={host}
            acquisition={acquisition}
            mode={mode}
            theme={theme}
            latestEvent={latestEvent}
            errorBanner={errorBanner}
            busyActionId={busyActionId}
            getStreamUrl={getStreamUrl}
            getSnapshotUrl={getSnapshotUrl}
            onGazeEnter={handleGazeEnter}
            onGazeLeave={handleGazeLeave}
            onSelectDevice={handleSelectDevice}
            onOpenDeck={handleOpenDeck}
            onCloseDeck={handleCloseDeck}
            onExecuteAction={(deviceId, action, confirmed) => {
              void handleExecuteAction(deviceId, action, confirmed)
            }}
          />
        )}

        {activeView === 'signals' && (
          <SignalLogView
            events={events}
            host={host}
            devices={devices}
            ram={ram}
            onReturnToStage={(deviceId) => {
              setActiveView('stage')
              if (deviceId) {
                handleSelectDevice(deviceId)
              }
            }}
          />
        )}

        {activeView === 'bridge' && (
          <BridgeConnectView
            mode={mode}
            bridgeUrl={bridgeUrl}
            bridgeConnected={bridgeConnected}
            bridgeHealth={bridgeHealth}
            bridgeStatusText={bridgeStatusText}
            bridgeError={bridgeError}
            wsRttMs={wsRttMs}
            onSwitchToSimGrid={handleSwitchToSimGrid}
            onProbeBridge={handleProbeBridge}
            onClaimAndConnect={handleClaimAndConnect}
            onReturnToStage={() => setActiveView('stage')}
          />
        )}
      </main>

      <BottomStatusPill
        mode={mode}
        bridgeConnected={bridgeConnected}
        phase={acquisition.phase}
        lockedDeviceName={lockedDevice?.name ?? null}
        host={host}
        ram={ram}
        theme={theme}
        wsRttMs={wsRttMs}
        onDisengage={handleDisengage}
      />
    </div>
  )
}
