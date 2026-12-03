import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from 'react'
import type {
  ActionEvent,
  AestheticTheme,
  BridgeLinkState,
  DeviceNode,
  DiscoveryScanResponse,
  HealthResponse,
  HostTelemetry,
  HubsStatusResponse,
  OnboardingStage,
  RailView,
  RamBudget,
  SignalAction,
  SpatialAnchor,
} from './protocol/types'
import {
  acquisitionReducer,
  createInitialAcquisitionState,
  DEFAULT_DWELL_LOCK_MS,
} from './engine/fsm'
import { computeRechargedRam, createInitialRamBudget } from './engine/ram'
import { mergeActionEvents } from './engine/events'
import {
  applyAnchorToDevice,
  BridgeRequestError,
  clearStoredBridgeSession,
  DEFAULT_BRIDGE_URL,
  loadStoredBridgeSession,
  NetdeckBridgeClient,
  saveStoredBridgeSession,
} from './bridge/client'
import {
  detectDefaultLocale,
  formatLocalizedError,
  I18nContext,
  saveLocale,
  translate,
  type Locale,
  type TranslationKey,
} from './i18n'
import { tacticalSfx } from './audio/sfx'
import { SpatialRail } from './components/SpatialRail'
import { SpatialStage } from './components/SpatialStage'
import { BottomStatusPill } from './components/BottomStatusPill'
import { SignalLogView } from './components/SignalLogView'
import { BridgeConnectView, type HubMutations } from './components/BridgeConnectView'

export interface NetSightAppProps {
  initialTheme?: AestheticTheme
  initialLocale?: Locale
  initialLockedDeviceId?: string | null
  bridgeClient?: NetdeckBridgeClient
  /** Set false in isolated unit tests that do not want mount-time auto-probe */
  autoProbeOnMount?: boolean
}

function mergeAnchorsIntoDevices(devices: DeviceNode[], anchors: SpatialAnchor[]): DeviceNode[] {
  if (anchors.length === 0) return devices
  const byId = new Map<string, SpatialAnchor>()
  for (const a of anchors) {
    byId.set(a.device_id, a)
  }
  return devices.map((dev) => {
    const found = byId.get(dev.id)
    return found ? applyAnchorToDevice(dev, found) : dev
  })
}

export function App({
  initialTheme = 'cyber-optics',
  initialLocale,
  initialLockedDeviceId = null,
  bridgeClient: injectedBridgeClient,
  autoProbeOnMount = true,
}: NetSightAppProps = {}) {
  const storedSession = useMemo(
    () => (injectedBridgeClient ? null : loadStoredBridgeSession()),
    [injectedBridgeClient],
  )

  const bridgeClientRef = useRef<NetdeckBridgeClient>(
    injectedBridgeClient ??
      new NetdeckBridgeClient({
        baseUrl: storedSession?.baseUrl ?? DEFAULT_BRIDGE_URL,
        token: storedSession?.token ?? '',
      }),
  )
  const disconnectWsRef = useRef<(() => void) | null>(null)

  const [locale, setLocaleState] = useState<Locale>(() => initialLocale ?? detectDefaultLocale())
  const [theme, setTheme] = useState<AestheticTheme>(initialTheme)
  const [activeView, setActiveView] = useState<RailView>('stage')
  const [wizardStage, setWizardStage] = useState<OnboardingStage>(0)
  const [prefillDevice, setPrefillDevice] = useState<DeviceNode | null>(null)
  const [sfxEnabled, setSfxEnabled] = useState(false)

  const [linkState, setLinkState] = useState<BridgeLinkState>(
    autoProbeOnMount ? 'probing' : 'unpaired',
  )
  const [bridgeUrl, setBridgeUrl] = useState(
    injectedBridgeClient?.getBaseUrl() ?? storedSession?.baseUrl ?? DEFAULT_BRIDGE_URL,
  )
  const [bridgeHealth, setBridgeHealth] = useState<HealthResponse | null>(null)
  const [bridgeStatusText, setBridgeStatusText] = useState(() =>
    translate(initialLocale ?? detectDefaultLocale(), 'stage1StatusIdle'),
  )
  const [bridgeError, setBridgeError] = useState<string | null>(null)
  const [wsRttMs, setWsRttMs] = useState<number | null>(null)
  const [reconnectInfo, setReconnectInfo] = useState<{ attempt: number; delayMs: number } | null>(null)

  const [devices, setDevices] = useState<DeviceNode[]>([])
  const devicesRef = useRef<DeviceNode[]>([])
  devicesRef.current = devices

  const [discoveryResult, setDiscoveryResult] = useState<DiscoveryScanResponse | null>(null)
  const [scanningLan, setScanningLan] = useState(false)
  const [hubs, setHubs] = useState<HubsStatusResponse | null>(null)
  const [anchors, setAnchors] = useState<SpatialAnchor[]>([])
  const anchorsRef = useRef<SpatialAnchor[]>([])
  anchorsRef.current = anchors

  const [ram, setRam] = useState<RamBudget>(() => createInitialRamBudget())
  const [host, setHost] = useState<HostTelemetry | null>(null)
  const [events, setEvents] = useState<ActionEvent[]>([])
  const [errorBanner, setErrorBanner] = useState<string | null>(null)
  const [busyActionId, setBusyActionId] = useState<string | null>(null)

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

  const t = useCallback(
    (key: TranslationKey, params?: Record<string, string | number>) =>
      translate(locale, key, params),
    [locale],
  )

  const setLocale = useCallback((next: Locale) => {
    setLocaleState(next)
    saveLocale(next)
  }, [])

  const toggleLocale = useCallback(() => {
    setLocaleState((prev) => {
      const next: Locale = prev === 'zh-CN' ? 'en-US' : 'zh-CN'
      saveLocale(next)
      return next
    })
  }, [])

  const i18nValue = useMemo(
    () => ({ locale, setLocale, toggleLocale, t }),
    [locale, setLocale, toggleLocale, t],
  )

  // Sync theme and lang attributes on <html>
  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme)
  }, [theme])

  useEffect(() => {
    document.documentElement.lang = locale
  }, [locale])

  // Play subtle opt-in SFX strictly on lock/deck transitions (never on hover/acquiring)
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

  // Smooth local RAM/cooldown interpolation in live mode between WS telemetry frames
  useEffect(() => {
    if (linkState !== 'connected' && linkState !== 'reconnecting') return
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
  }, [linkState])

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

  // Keyboard ergonomics (Escape to close deck or disengage target)
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return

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

  const openTelemetrySocket = useCallback(() => {
    const client = bridgeClientRef.current
    disconnectWsRef.current?.()
    disconnectWsRef.current = client.connectTelemetry({
      autoReconnect: true,
      onOpen: () => {
        setLinkState('connected')
        setReconnectInfo(null)
        setBridgeError(null)
        setBridgeStatusText(translate(locale, 'stage1StatusLinked'))
      },
      onTelemetry: (payload) => {
        if (payload.host) {
          setHost(payload.host)
        }
        setRam(payload.ram_budget)
        if (payload.devices.length > 0) {
          const merged = mergeAnchorsIntoDevices(payload.devices, anchorsRef.current)
          devicesRef.current = merged
          setDevices(merged)
        }
        if (payload.recent_events && payload.recent_events.length > 0) {
          setEvents((prev) => mergeActionEvents(prev, payload.recent_events!, devicesRef.current))
        }
      },
      onActionEvent: (evt) => {
        setEvents((prev) => mergeActionEvents(prev, [evt], devicesRef.current))
      },
      onDiscoveryUpdate: (scan) => {
        setDiscoveryResult(scan)
        if (scan.devices.length > 0) {
          const merged = mergeAnchorsIntoDevices(scan.devices, anchorsRef.current)
          devicesRef.current = merged
          setDevices(merged)
        }
      },
      onDeviceState: (update) => {
        setDevices((prev) =>
          prev.map((d) => {
            if (d.id !== update.device_id) return d
            if (update.device) {
              return applyAnchorToDevice(update.device, d.anchor)
            }
            return {
              ...d,
              status: update.status ?? d.status,
              onboarding_status: update.onboarding_status ?? d.onboarding_status,
              state: update.state ? { ...d.state, ...update.state } : d.state,
              metrics: update.metrics ? { ...d.metrics, ...update.metrics } : d.metrics,
            }
          }),
        )
      },
      onPong: (rtt) => setWsRttMs(rtt),
      onReconnecting: (attempt, delayMs) => {
        setLinkState('reconnecting')
        setReconnectInfo({ attempt, delayMs })
        setBridgeStatusText(
          translate(locale, 'stage1StatusReconnecting', {
            attempt,
            sec: Math.round(delayMs / 1000),
          }),
        )
      },
      onClose: (code) => {
        setWsRttMs(null)
        if (code === 4401 || code === 4403) {
          clearStoredBridgeSession()
          bridgeClientRef.current.setToken('')
          setLinkState('unpaired')
          setBridgeStatusText(translate(locale, 'stage1StatusSessionExpired'))
        }
      },
      onError: (msg) => {
        setBridgeError(msg)
      },
    })
  }, [locale])

  const hydratePairedBridge = useCallback(async () => {
    const client = bridgeClientRef.current
    setLinkState('connecting')
    const [devicesRes, hubsRes, anchorsRes] = await Promise.all([
      client.fetchDevices(),
      client.fetchHubs().catch(() => null),
      client.fetchAnchors().catch(() => null),
    ])

    const loadedAnchors = anchorsRes?.anchors ?? []
    anchorsRef.current = loadedAnchors
    setAnchors(loadedAnchors)
    if (hubsRes) {
      setHubs(hubsRes)
    }

    const hydratedDevices = mergeAnchorsIntoDevices(devicesRes.devices, loadedAnchors)
    devicesRef.current = hydratedDevices
    setDevices(hydratedDevices)
    setRam(devicesRes.ram_budget)
    setBridgeError(null)
    openTelemetrySocket()
  }, [openTelemetrySocket])

  // Auto-probe http://127.0.0.1:9477/api/v1/health on launch & restore persisted session if present
  useEffect(() => {
    if (!autoProbeOnMount) return
    let cancelled = false
    const client = bridgeClientRef.current

    void (async () => {
      setLinkState('probing')
      try {
        const health = await client.checkHealth()
        if (cancelled) return
        setBridgeHealth(health)
        setBridgeError(null)

        if (client.hasToken()) {
          try {
            await hydratePairedBridge()
            return
          } catch (err) {
            if (cancelled) return
            if (err instanceof BridgeRequestError && (err.detail.status === 401 || err.detail.status === 403)) {
              clearStoredBridgeSession()
              client.setToken('')
              setLinkState('unpaired')
              setBridgeStatusText(translate(locale, 'stage1StatusSessionExpired'))
              return
            }
          }
        }

        setLinkState('unpaired')
        setBridgeStatusText(
          health.auto_pair_available
            ? translate(locale, 'stage1StatusProbedAuto', {
                service: health.service,
                version: health.version,
              })
            : translate(locale, 'stage1StatusProbedLan', {
                service: health.service,
                version: health.version,
              }),
        )
      } catch (err) {
        if (cancelled) return
        setBridgeHealth(null)
        setLinkState('unpaired')
        setBridgeError(formatLocalizedError(locale, err, 'errBridgeUnreachable'))
      }
    })()

    return () => {
      cancelled = true
    }
    // Run once on mount
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [autoProbeOnMount])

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
        const client = bridgeClientRef.current
        let confirmToken: string | undefined
        if ((action.requires_confirm || action.tier === 3) && confirmed) {
          const conf = await client.requestConfirmToken(deviceId, action.id)
          confirmToken = conf.confirm_token
        }
        const execRes = await client.executeAction(deviceId, action.id, confirmToken)
        setRam(execRes.ram_budget)
        if (execRes.device_state) {
          setDevices((prev) =>
            prev.map((d) =>
              d.id === deviceId ? { ...d, state: { ...d.state, ...execRes.device_state } } : d,
            ),
          )
        }
        const deviceName = devicesRef.current.find((d) => d.id === deviceId)?.name ?? deviceId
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
        setEvents((prev) => mergeActionEvents(prev, [newEvent], devicesRef.current))
        triggerActionPulse(action.id)
        tacticalSfx.play(action.tier === 3 ? 'confirm_complete' : 'execute')
      } catch (err) {
        if (err instanceof BridgeRequestError) {
          setErrorBanner(
            formatLocalizedError(locale, new Error(err.detail.message), 'errActionFailed'),
          )
          if (err.detail.ram_budget) {
            setRam(err.detail.ram_budget)
          }
        } else {
          setErrorBanner(formatLocalizedError(locale, err, 'errActionFailed'))
        }
        tacticalSfx.play('error')
      } finally {
        setBusyActionId(null)
      }
    },
    [locale, triggerActionPulse],
  )

  const handleProbeBridge = useCallback(
    async (url: string) => {
      setBridgeError(null)
      setBridgeUrl(url)
      const client = bridgeClientRef.current
      client.setBaseUrl(url)
      try {
        const health = await client.checkHealth()
        setBridgeHealth(health)
        setBridgeStatusText(
          health.auto_pair_available
            ? t('stage1StatusProbedAuto', { service: health.service, version: health.version })
            : t('stage1StatusProbedLan', { service: health.service, version: health.version }),
        )
      } catch (err) {
        setBridgeHealth(null)
        setBridgeError(formatLocalizedError(locale, err, 'errBridgeUnreachable'))
      }
    },
    [locale, t],
  )

  const handleAutoPair = useCallback(
    async (url: string) => {
      setBridgeError(null)
      setBridgeUrl(url)
      const client = bridgeClientRef.current
      client.setBaseUrl(url)
      try {
        const pairRes = await client.autoPair('NetSight WebSpatial')
        saveStoredBridgeSession(url, pairRes.token)
        await hydratePairedBridge()
        setActiveView('stage')
      } catch (err) {
        setLinkState('unpaired')
        setBridgeError(formatLocalizedError(locale, err, 'errAutoPairFailed'))
      }
    },
    [hydratePairedBridge, locale],
  )

  const handleClaimAndConnect = useCallback(
    async (url: string, code: string) => {
      setBridgeError(null)
      setBridgeUrl(url)
      const client = bridgeClientRef.current
      client.setBaseUrl(url)
      try {
        const pairRes = await client.claimPairing(code, 'NetSight WebSpatial')
        saveStoredBridgeSession(url, pairRes.token)
        await hydratePairedBridge()
        setActiveView('stage')
      } catch (err) {
        setLinkState('unpaired')
        setBridgeError(formatLocalizedError(locale, err, 'errPairFailed'))
      }
    },
    [hydratePairedBridge, locale],
  )

  const handleDisconnect = useCallback(() => {
    disconnectWsRef.current?.()
    disconnectWsRef.current = null
    clearStoredBridgeSession()
    bridgeClientRef.current.setToken('')
    setLinkState('unpaired')
    setWsRttMs(null)
    setReconnectInfo(null)
    setDevices([])
    setDiscoveryResult(null)
    setHubs(null)
    setAnchors([])
    setHost(null)
    setEvents([])
    dispatch({ type: 'DISENGAGE', nowMs: Date.now() })
    setBridgeStatusText(t('stage1StatusDisconnected'))
  }, [t])

  const handleScanDiscovery = useCallback(async () => {
    const client = bridgeClientRef.current
    if (!client.hasToken()) return
    setScanningLan(true)
    setBridgeError(null)
    try {
      const scan = await client.scanDiscovery({ method: 'POST', timeout_ms: 3500, probe_ports: true })
      setDiscoveryResult(scan)
      const merged = mergeAnchorsIntoDevices(scan.devices, anchorsRef.current)
      devicesRef.current = merged
      setDevices(merged)
    } catch (err) {
      setBridgeError(formatLocalizedError(locale, err, 'errScanFailed'))
    } finally {
      setScanningLan(false)
    }
  }, [locale])

  const refreshHubsAndDevices = useCallback(async () => {
    const client = bridgeClientRef.current
    const [hubsRes, devRes] = await Promise.all([
      client.fetchHubs(),
      client.fetchDevices().catch(() => null),
    ])
    setHubs(hubsRes)
    if (devRes) {
      const merged = mergeAnchorsIntoDevices(devRes.devices, anchorsRef.current)
      devicesRef.current = merged
      setDevices(merged)
      setRam(devRes.ram_budget)
    }
  }, [])

  const hubMutations = useMemo<HubMutations>(
    () => ({
      onRefreshHubs: refreshHubsAndDevices,
      onSaveHomeAssistant: async (input) => {
        await bridgeClientRef.current.saveHomeAssistant(input)
        await refreshHubsAndDevices()
      },
      onDeleteHomeAssistant: async () => {
        await bridgeClientRef.current.deleteHomeAssistant()
        await refreshHubsAndDevices()
      },
      onSaveMatter: async (input) => {
        await bridgeClientRef.current.saveMatter(input)
        await refreshHubsAndDevices()
      },
      onDeleteMatter: async () => {
        await bridgeClientRef.current.deleteMatter()
        await refreshHubsAndDevices()
      },
      onSaveMiIO: async (input) => {
        await bridgeClientRef.current.saveMiIO(input)
        await refreshHubsAndDevices()
      },
      onDeleteMiIO: async (id) => {
        await bridgeClientRef.current.deleteMiIO(id)
        await refreshHubsAndDevices()
      },
      onSaveONVIF: async (input) => {
        await bridgeClientRef.current.saveONVIF(input)
        await refreshHubsAndDevices()
      },
      onDeleteONVIF: async (id) => {
        await bridgeClientRef.current.deleteONVIF(id)
        await refreshHubsAndDevices()
      },
      onSaveSmartTV: async (input) => {
        await bridgeClientRef.current.saveSmartTV(input)
        await refreshHubsAndDevices()
      },
      onDeleteSmartTV: async (id) => {
        await bridgeClientRef.current.deleteSmartTV(id)
        await refreshHubsAndDevices()
      },
      onSaveComputeHost: async (input) => {
        await bridgeClientRef.current.saveComputeHost(input)
        await refreshHubsAndDevices()
      },
      onDeleteComputeHost: async (id) => {
        await bridgeClientRef.current.deleteComputeHost(id)
        await refreshHubsAndDevices()
      },
    }),
    [refreshHubsAndDevices],
  )

  const handleUpsertAnchor = useCallback(async (anchor: Omit<SpatialAnchor, 'updated_at'>) => {
    const res = await bridgeClientRef.current.upsertAnchor(anchor)
    setAnchors((prev) => {
      const next = [...prev.filter((a) => a.device_id !== res.anchor.device_id), res.anchor]
      anchorsRef.current = next
      return next
    })
    setDevices((prev) =>
      prev.map((d) => (d.id === res.anchor.device_id ? applyAnchorToDevice(d, res.anchor) : d)),
    )
  }, [])

  const handleDeleteAnchor = useCallback(async (deviceId: string) => {
    await bridgeClientRef.current.deleteAnchor(deviceId)
    setAnchors((prev) => {
      const next = prev.filter((a) => a.device_id !== deviceId)
      anchorsRef.current = next
      return next
    })
    setDevices((prev) => prev.map((d) => (d.id === deviceId ? applyAnchorToDevice(d, null) : d)))
  }, [])

  const handleOpenWizardStage = useCallback((stage: OnboardingStage, device?: DeviceNode) => {
    setWizardStage(stage)
    if (device) {
      setPrefillDevice(device)
    }
    setActiveView('bridge')
  }, [])

  const getStreamUrl = useCallback(
    (device: DeviceNode) =>
      linkState === 'connected' || linkState === 'reconnecting'
        ? bridgeClientRef.current.getStreamUrl(device)
        : undefined,
    [linkState],
  )

  const getHlsUrl = useCallback(
    (device: DeviceNode) =>
      linkState === 'connected' || linkState === 'reconnecting'
        ? bridgeClientRef.current.getHlsUrl(device)
        : undefined,
    [linkState],
  )

  const handleNegotiateWhep = useCallback((deviceId: string, sdpOffer: string) => {
    return bridgeClientRef.current.negotiateWhep(deviceId, sdpOffer)
  }, [])

  const lockedDevice = devices.find((d) => d.id === acquisition.lockedDeviceId) ?? null
  const latestEvent = events[0] ?? null

  return (
    <I18nContext.Provider value={i18nValue}>
      <div
        className="netsight-shell"
        data-testid="netsight-shell"
        data-theme={theme}
        data-locale={locale}
      >
        <SpatialRail
          activeView={activeView}
          theme={theme}
          sfxEnabled={sfxEnabled}
          linkState={linkState}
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
              acquisition={acquisition}
              linkState={linkState}
              bridgeUrl={bridgeUrl}
              bridgeHealth={bridgeHealth}
              bridgeError={bridgeError}
              scanningLan={scanningLan}
              theme={theme}
              latestEvent={latestEvent}
              errorBanner={errorBanner}
              busyActionId={busyActionId}
              getStreamUrl={getStreamUrl}
              getHlsUrl={getHlsUrl}
              onNegotiateWhep={handleNegotiateWhep}
              onGazeEnter={handleGazeEnter}
              onGazeLeave={handleGazeLeave}
              onSelectDevice={handleSelectDevice}
              onOpenDeck={handleOpenDeck}
              onCloseDeck={handleCloseDeck}
              onExecuteAction={(deviceId, action, confirmed) => {
                void handleExecuteAction(deviceId, action, confirmed)
              }}
              onQuickAutoPair={() => handleAutoPair(bridgeUrl)}
              onRetryProbe={() => handleProbeBridge(bridgeUrl)}
              onScanDiscovery={handleScanDiscovery}
              onOpenWizardStage={handleOpenWizardStage}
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
              activeStage={wizardStage}
              onSelectStage={setWizardStage}
              linkState={linkState}
              bridgeUrl={bridgeUrl}
              bridgeHealth={bridgeHealth}
              bridgeStatusText={bridgeStatusText}
              bridgeError={bridgeError}
              wsRttMs={wsRttMs}
              reconnectInfo={reconnectInfo}
              devices={devices}
              discoveryResult={discoveryResult}
              scanningLan={scanningLan}
              hubs={hubs}
              anchors={anchors}
              prefillDevice={prefillDevice}
              onProbeBridge={handleProbeBridge}
              onAutoPair={handleAutoPair}
              onClaimAndConnect={handleClaimAndConnect}
              onDisconnect={handleDisconnect}
              onScanDiscovery={handleScanDiscovery}
              hubMutations={hubMutations}
              onUpsertAnchor={handleUpsertAnchor}
              onDeleteAnchor={handleDeleteAnchor}
              onLockOnStage={(deviceId) => {
                setActiveView('stage')
                handleSelectDevice(deviceId)
              }}
              onReturnToStage={() => setActiveView('stage')}
            />
          )}
        </main>

        <BottomStatusPill
          linkState={linkState}
          reconnectInfo={reconnectInfo}
          phase={acquisition.phase}
          lockedDeviceName={lockedDevice?.name ?? null}
          host={host}
          ram={ram}
          theme={theme}
          wsRttMs={wsRttMs}
          onDisengage={handleDisengage}
        />
      </div>
    </I18nContext.Provider>
  )
}
