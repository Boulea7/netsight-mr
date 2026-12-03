package dev.netsight.mr.ui

import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import dev.netsight.mr.audio.TacticalSfxEngine
import dev.netsight.mr.core.GazeFsmConfig
import dev.netsight.mr.core.GazeOpticsFsm
import dev.netsight.mr.core.OpticsFsmSnapshot
import dev.netsight.mr.core.RamBudgetEngine
import dev.netsight.mr.model.ActionEvent
import dev.netsight.mr.model.AppLanguage
import dev.netsight.mr.model.BridgeLinkState
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.DiscoveredBridge
import dev.netsight.mr.model.HOLD_TO_BREACH_MS
import dev.netsight.mr.model.HostTelemetry
import dev.netsight.mr.model.InputRaySource
import dev.netsight.mr.model.NavSection
import dev.netsight.mr.model.NetSightThemeMode
import dev.netsight.mr.model.OnboardingStage
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.model.OpticsSfxCue
import dev.netsight.mr.model.OpticsState
import dev.netsight.mr.model.PendingConfirmation
import dev.netsight.mr.model.ProtocolHubKind
import dev.netsight.mr.model.ProtocolHubSummary
import dev.netsight.mr.model.RamBudget
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.model.SpatialDeviceAnchor
import dev.netsight.mr.model.TelemetrySnapshot
import dev.netsight.mr.network.BridgeWsEvent
import dev.netsight.mr.network.LanRadarDiscovery
import dev.netsight.mr.network.LanRadarEvent
import dev.netsight.mr.network.NetDeckBridgeClient
import dev.netsight.mr.network.SecureBridgeTokenStore
import dev.netsight.mr.network.StoredBridgeSession
import dev.netsight.mr.plugin.NetDeckBridgeSignalAdapter
import dev.netsight.mr.plugin.SignalAdapterRegistry
import dev.netsight.mr.spatial.DeviceAnchorRepository
import dev.netsight.mr.spatial.HoldToBreachTracker
import dev.netsight.mr.spatial.RayPose
import dev.netsight.mr.spatial.SpatialRayMath
import dev.netsight.mr.spatial.SpatialTrackingController
import dev.netsight.mr.spatial.SpatialTrackingTelemetry
import dev.netsight.mr.ui.i18n.NetSightI18n
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

enum class SpatialHapticPulseKind {
    LOCK_COMMIT,
    BREACH_COMPLETE,
    ANCHOR_PINNED,
}

data class SpatialHapticEvent(
    val seq: Long = 0L,
    val kind: SpatialHapticPulseKind = SpatialHapticPulseKind.LOCK_COMMIT,
)

data class NetSightUiState(
    val language: AppLanguage = NetSightI18n.defaultLanguage(),
    val themeMode: NetSightThemeMode = NetSightThemeMode.CYBER_OPTICS,
    val navSection: NavSection = NavSection.WIZARD,
    val onboardingStage: OnboardingStage = OnboardingStage.STAGE_0_RADAR,
    val linkState: BridgeLinkState = BridgeLinkState.RADAR_STANDBY,
    val muted: Boolean = false,
    val authenticLongGazeDwell: Boolean = false,
    val optics: OpticsFsmSnapshot = OpticsFsmSnapshot(),
    val lanDevices: List<DeviceNode> = emptyList(),
    val bridgeDevices: List<DeviceNode> = emptyList(),
    val anchors: List<SpatialDeviceAnchor> = emptyList(),
    val host: HostTelemetry = HostTelemetry(),
    val ramBudget: RamBudget = RamBudget(),
    val recentEvents: List<ActionEvent> = emptyList(),
    val liveFeedFrame: ImageBitmap? = null,
    val liveFeedDeviceId: String? = null,
    val pendingConfirmation: PendingConfirmation? = null,
    val statusBanner: String = "",
    val bridgeUrlInput: String = NetDeckBridgeClient.DEFAULT_LOOPBACK_URL,
    val pairCodeInput: String = "",
    val bridgeAutoPairAvailable: Boolean = false,
    val bridgeConnected: Boolean = false,
    val bridgeHasStoredToken: Boolean = false,
    val bridgeStatusDetail: String = "",
    val wsReconnectAttempt: Int = 0,
    val lanScanning: Boolean = true,
    val discoveredBridges: List<DiscoveredBridge> = emptyList(),
    val protocolHubs: ProtocolHubSummary = ProtocolHubSummary(),
    val hubSubmissionBusy: Boolean = false,
    val hubFeedbackMessage: String = "",
    val tracking: SpatialTrackingTelemetry = SpatialTrackingTelemetry(),
    val videoWindowOpen: Boolean = false,
    val fullSpaceStageOpen: Boolean = false,
    val lastHapticEvent: SpatialHapticEvent = SpatialHapticEvent(),
    val closeVideoWindowRequestSeq: Long = 0L,
) {
    /**
     * Unified real device roster: bridge-verified devices take precedence; direct on-device NsdManager
     * discoveries fill in any LAN peers not yet indexed by the bridge (deduped by host+port / id).
     */
    val devices: List<DeviceNode>
        get() {
            if (bridgeDevices.isEmpty()) return lanDevices
            val bridgeKeys = bridgeDevices.flatMap { d ->
                buildList {
                    add(d.id)
                    if (d.effectiveHost.isNotBlank()) add("${d.effectiveHost}:${d.port}")
                    if (d.effectiveHost.isNotBlank() && d.protocol.isNotBlank()) {
                        add("${d.protocol}:${d.effectiveHost}")
                    }
                }
            }.toSet()
            val extras = lanDevices.filterNot { lan ->
                lan.id in bridgeKeys ||
                    (lan.effectiveHost.isNotBlank() && "${lan.effectiveHost}:${lan.port}" in bridgeKeys) ||
                    (lan.effectiveHost.isNotBlank() && "${lan.protocol}:${lan.effectiveHost}" in bridgeKeys)
            }
            return bridgeDevices + extras
        }

    val liveReadyCount: Int
        get() = devices.count { it.onboardingStatus == OnboardingStatus.LIVE_READY }

    val pairingRequiredCount: Int
        get() = devices.count { it.onboardingStatus == OnboardingStatus.PAIRING_REQUIRED }

    val configuredCount: Int
        get() = devices.count { it.onboardingStatus == OnboardingStatus.CONFIGURED }

    val focusedDeviceId: String?
        get() = optics.lockedDeviceId ?: optics.candidateDeviceId

    val lockedDevice: DeviceNode?
        get() = devices.firstOrNull { it.id == optics.lockedDeviceId }

    val focusedDevice: DeviceNode?
        get() = devices.firstOrNull { it.id == focusedDeviceId }
}

/**
 * Shared state controller across all NetSight MR spatial containers:
 * - DefaultWindowContainer (`NetSightOpticsDeck`): Kiroshi Optics HUD + 4-Stage Guided Onboarding Wizard
 * - Detached WindowContainer (`NetSightVideoStream`): Qualcomm hardware Media3 RTSP/HLS + MJPEG live CCTV/Display window
 * - Full Space Stage (`NetSightMRStage`): WorldTrackingManager Pin-to-Reality + Eye/Hand/HMD/Controller tracking
 */
class NetSightController(
    private val appContext: Context? = null,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val ramEngine = RamBudgetEngine(maxRam = 12, rechargePerSec = 1.0f)
    private val bridgeClient = NetDeckBridgeClient()
    private val lanRadar = LanRadarDiscovery()
    private val tokenStore = SecureBridgeTokenStore(appContext)
    private val sfxEngine = TacticalSfxEngine()
    private val anchorRepo = DeviceAnchorRepository(appContext, emptyList())
    private val trackingController = SpatialTrackingController()
    private val adapterRegistry = SignalAdapterRegistry()
    private val holdToBreachTracker = HoldToBreachTracker(HOLD_TO_BREACH_MS)

    private var fsm = GazeOpticsFsm(GazeFsmConfig(acquireDwellMs = FAST_DWELL_MS))
    private var hoveredDeviceId: String? = null
    private var sessionToken: String? = null
    private var uiHoldPressed: Boolean = false
    private var hapticSeqCounter: Long = 0L
    private var closeVideoSeqCounter: Long = 0L

    private var clockJob: Job? = null
    private var wsJob: Job? = null
    private var mjpegJob: Job? = null
    private var lanRadarJob: Job? = null
    private var trackingRelayJob: Job? = null

    private val _state = MutableStateFlow(buildInitialState())
    val state: StateFlow<NetSightUiState> = _state.asStateFlow()

    val currentSessionToken: String?
        get() = sessionToken

    init {
        adapterRegistry.register(
            NetDeckBridgeSignalAdapter(
                client = bridgeClient,
                baseUrlProvider = {
                    if (_state.value.bridgeConnected) _state.value.bridgeUrlInput else ""
                },
                tokenProvider = { sessionToken },
            ),
        )
        startClockLoop()
        observeAnchors()
        appContext?.let { startLanRadar(it) }
        bootstrapSavedSessionAndLoopbackProbe()
    }

    private fun buildInitialState(): NetSightUiState {
        val lang = NetSightI18n.defaultLanguage()
        val copy = NetSightI18n.copyFor(lang)
        val stored = tokenStore.load()
        sessionToken = stored?.token
        return NetSightUiState(
            language = lang,
            navSection = if (stored != null) NavSection.OPTICS else NavSection.WIZARD,
            onboardingStage = if (stored != null) OnboardingStage.STAGE_1_BRIDGE else OnboardingStage.STAGE_0_RADAR,
            anchors = anchorRepo.anchors.value,
            bridgeUrlInput = stored?.baseUrl ?: NetDeckBridgeClient.DEFAULT_LOOPBACK_URL,
            bridgeHasStoredToken = stored != null,
            statusBanner = copy.radarBannerScanning,
        )
    }

    private fun emitHaptic(kind: SpatialHapticPulseKind) {
        hapticSeqCounter += 1L
        _state.update {
            it.copy(lastHapticEvent = SpatialHapticEvent(seq = hapticSeqCounter, kind = kind))
        }
    }

    /**
     * Prevents raw English OkHttp/Java exception text from leaking into Simplified Chinese UI.
     */
    private fun localizedErrorMessage(
        err: Throwable?,
        zhFallback: String,
        enFallback: String,
        lang: AppLanguage,
    ): String {
        val raw = err?.message?.trim().orEmpty()
        if (lang == AppLanguage.ZH_CN) {
            val httpMatch = Regex("""\b(4\d\d|5\d\d)\b""").find(raw)?.value
            return if (httpMatch != null) "$zhFallback（HTTP $httpMatch）" else zhFallback
        }
        return raw.ifBlank { enFallback }
    }

    private fun observeAnchors() {
        scope.launch {
            anchorRepo.anchors.collect { anchors ->
                _state.update { it.copy(anchors = anchors) }
            }
        }
    }

    /**
     * Stage 0 (0-3s) instant bootstrap:
     * 1. If a persisted encrypted session exists, validate & auto-resume WebSocket immediately.
     * 2. Always probe loopback `127.0.0.1:9477` so Mac Companion Bridge (via adb reverse / ssh -R)
     *    lights up in < 1s ready for 1-tap auto-pair.
     */
    private fun bootstrapSavedSessionAndLoopbackProbe() {
        scope.launch {
            val stored = tokenStore.load()
            if (stored != null) {
                sessionToken = stored.token
                _state.update {
                    it.copy(
                        linkState = BridgeLinkState.CONNECTING,
                        bridgeUrlInput = stored.baseUrl,
                        bridgeHasStoredToken = true,
                    )
                }
                val devRes = bridgeClient.fetchDevices(stored.baseUrl, stored.token)
                if (devRes.isSuccess) {
                    applyBridgeSnapshot(devRes.getOrThrow())
                    val health = bridgeClient.fetchHealth(stored.baseUrl).getOrNull()
                    markBridgeConnected(
                        baseUrl = stored.baseUrl,
                        wsPath = health?.wsPath ?: "/ws/telemetry",
                        autoPairAvailable = health?.autoPairAvailable ?: false,
                        hostName = health?.hostName.orEmpty(),
                    )
                    refreshProtocolHubs()
                    syncRemoteAnchors()
                    return@launch
                }
            }
            probeLoopbackBridge()
        }
    }

    fun probeLoopbackBridge() {
        scope.launch {
            val url = NetDeckBridgeClient.DEFAULT_LOOPBACK_URL
            val res = bridgeClient.fetchHealth(url)
            res.onSuccess { health ->
                val discovered = DiscoveredBridge(
                    serviceName = health.hostName.ifBlank { "Mac Companion Bridge (Loopback)" },
                    host = "127.0.0.1",
                    port = 9477,
                    isLoopback = true,
                    autoPairAvailable = health.autoPairAvailable,
                    version = health.version,
                    devicesCount = health.devicesCount,
                )
                _state.update { current ->
                    val others = current.discoveredBridges.filterNot { it.host == "127.0.0.1" && it.port == 9477 }
                    current.copy(
                        discoveredBridges = listOf(discovered) + others,
                        bridgeUrlInput = if (current.bridgeConnected) current.bridgeUrlInput else url,
                        bridgeAutoPairAvailable = health.autoPairAvailable,
                        linkState = if (current.bridgeConnected) current.linkState else BridgeLinkState.PAIRING_REQUIRED,
                        bridgeStatusDetail = if (current.language == AppLanguage.ZH_CN) {
                            "${health.service} v${health.version}（已发现 ${health.devicesCount} 台局域网设备）"
                        } else {
                            "${health.service} v${health.version} (${health.devicesCount} LAN nodes)"
                        },
                    )
                }
            }
        }
    }

    private fun startLanRadar(context: Context) {
        lanRadarJob?.cancel()
        _state.update { it.copy(lanScanning = true) }
        lanRadarJob = scope.launch {
            lanRadar.scanLan(context).collect { evt ->
                when (evt) {
                    is LanRadarEvent.BridgeFound -> {
                        _state.update { current ->
                            val existing = current.discoveredBridges.filterNot {
                                it.host == evt.bridge.host && it.port == evt.bridge.port
                            }
                            current.copy(discoveredBridges = (listOf(evt.bridge) + existing).take(8))
                        }
                        if (!evt.bridge.isLoopback) {
                            scope.launch {
                                bridgeClient.fetchHealth(evt.bridge.baseUrl).onSuccess { health ->
                                    _state.update { current ->
                                        val updated = current.discoveredBridges.map { b ->
                                            if (b.host == evt.bridge.host && b.port == evt.bridge.port) {
                                                b.copy(
                                                    autoPairAvailable = health.autoPairAvailable,
                                                    version = health.version,
                                                    devicesCount = health.devicesCount,
                                                )
                                            } else {
                                                b
                                            }
                                        }
                                        current.copy(discoveredBridges = updated)
                                    }
                                }
                            }
                        }
                    }

                    is LanRadarEvent.DeviceFound -> {
                        _state.update { current ->
                            val others = current.lanDevices.filterNot { it.id == evt.device.id }
                            current.copy(lanDevices = (listOf(evt.device) + others).take(32))
                        }
                    }

                    is LanRadarEvent.DeviceLost -> {
                        _state.update { current ->
                            current.copy(lanDevices = current.lanDevices.filterNot { it.id == evt.deviceId })
                        }
                    }
                }
            }
        }
    }

    fun triggerLanRescan() {
        probeLoopbackBridge()
        appContext?.let { startLanRadar(it) }
        if (_state.value.bridgeConnected) {
            scope.launch {
                _state.update { it.copy(lanScanning = true) }
                val res = bridgeClient.triggerDiscoveryScan(
                    baseUrl = _state.value.bridgeUrlInput,
                    token = sessionToken,
                )
                res.onSuccess { scan ->
                    _state.update { current ->
                        current.copy(
                            bridgeDevices = if (scan.devices.isNotEmpty()) scan.devices else current.bridgeDevices,
                            lanScanning = false,
                            statusBanner = if (current.language == AppLanguage.ZH_CN) {
                                "局域网扫描完成：发现 ${scan.devices.size} 台真实设备（${scan.liveReadyCount} 台就绪 / ${scan.pairingRequiredCount} 台待配对）"
                            } else {
                                "LAN scan complete: ${scan.devices.size} real devices (${scan.liveReadyCount} live / ${scan.pairingRequiredCount} need pairing)"
                            },
                        )
                    }
                }.onFailure { err ->
                    _state.update { current ->
                        current.copy(
                            lanScanning = false,
                            statusBanner = localizedErrorMessage(
                                err = err,
                                zhFallback = "局域网扫描失败，请检查伴侣桥连接",
                                enFallback = "LAN scan failed",
                                lang = current.language,
                            ),
                        )
                    }
                }
            }
        }
    }

    private fun startClockLoop() {
        clockJob?.cancel()
        clockJob = scope.launch {
            val tickMs = 50L
            while (isActive) {
                delay(tickMs)
                val step = fsm.onGazeTick(hoveredDeviceId, tickMs)
                if (step.sfxCue != null) {
                    sfxEngine.play(step.sfxCue)
                    if (step.sfxCue == OpticsSfxCue.LOCK_COMMIT) {
                        emitHaptic(SpatialHapticPulseKind.LOCK_COMMIT)
                    }
                }
                val ramSnap = ramEngine.tick(tickMs, System.currentTimeMillis())

                // Advance Hold-to-Breach (1.5s) from physical PICO pinch/trigger OR UI hold button.
                val pending = _state.value.pendingConfirmation
                var updatedPending = pending
                var shouldExecutePending = false
                if (pending != null) {
                    val track = _state.value.tracking
                    val heldNow = uiHoldPressed || track.isPhysicalHoldEngaged
                    val holdStep = holdToBreachTracker.tick(heldNow, tickMs)
                    val zh = _state.value.language == AppLanguage.ZH_CN
                    val src = when {
                        track.pinchCommitted -> if (zh) "捏合" else "PINCH"
                        track.controllerTriggerPressed -> if (zh) "扳机" else "TRIGGER"
                        uiHoldPressed -> if (zh) "长按" else "HOLD"
                        else -> ""
                    }
                    updatedPending = pending.copy(
                        holdProgress = holdStep.progress,
                        holdActive = holdStep.isHolding,
                        holdSource = src,
                    )
                    if (holdStep.completedThisTick) {
                        shouldExecutePending = true
                    }
                } else {
                    holdToBreachTracker.reset()
                    uiHoldPressed = false
                }

                _state.update { current ->
                    current.copy(
                        optics = step.snapshot,
                        ramBudget = ramSnap,
                        pendingConfirmation = if (shouldExecutePending) null else updatedPending,
                    )
                }

                if (shouldExecutePending && pending != null) {
                    uiHoldPressed = false
                    holdToBreachTracker.reset()
                    emitHaptic(SpatialHapticPulseKind.BREACH_COMPLETE)
                    val targetDevice = _state.value.devices.firstOrNull { it.id == pending.deviceId }
                    if (targetDevice != null) {
                        executeConfirmedAction(targetDevice, pending.action, pending.confirmToken)
                    }
                }
            }
        }
    }

    fun startFullSpaceTracking() {
        _state.update { it.copy(fullSpaceStageOpen = true) }
        trackingController.start(scope) { commitRay ->
            // Do not accidentally steal target focus while a Hold-to-Breach confirmation is armed.
            if (_state.value.pendingConfirmation != null) return@start
            val hitId = commitRay?.let {
                SpatialRayMath.findRayHitDeviceId(it, effectiveAnchorsForCurrentDevices())
            } ?: hoveredDeviceId
            if (hitId != null) {
                selectDevice(hitId)
            }
        }
        trackingRelayJob?.cancel()
        trackingRelayJob = scope.launch {
            trackingController.telemetry.collect { track ->
                val rayHit = track.activeRay?.let {
                    SpatialRayMath.findRayHitDeviceId(it, effectiveAnchorsForCurrentDevices())
                }
                if (track.activeSource != InputRaySource.POINTER) {
                    hoveredDeviceId = rayHit
                }
                _state.update { it.copy(tracking = track) }
            }
        }
    }

    fun stopFullSpaceTracking() {
        trackingRelayJob?.cancel()
        trackingRelayJob = null
        trackingController.stop()
        _state.update { it.copy(fullSpaceStageOpen = false) }
    }

    fun setVideoWindowOpen(open: Boolean) {
        _state.update { it.copy(videoWindowOpen = open) }
    }

    fun setNavSection(section: NavSection) {
        _state.update { it.copy(navSection = section) }
    }

    fun setOnboardingStage(stage: OnboardingStage) {
        _state.update { it.copy(onboardingStage = stage, navSection = NavSection.WIZARD) }
        if (stage == OnboardingStage.STAGE_2_PROTOCOLS && _state.value.bridgeConnected) {
            refreshProtocolHubs()
        }
    }

    fun toggleLanguage() {
        _state.update { current ->
            val next = if (current.language == AppLanguage.ZH_CN) AppLanguage.EN_US else AppLanguage.ZH_CN
            val copy = NetSightI18n.copyFor(next)
            current.copy(
                language = next,
                statusBanner = if (current.bridgeConnected) copy.radarBannerPaired else copy.radarBannerScanning,
            )
        }
    }

    fun toggleTheme() {
        _state.update { current ->
            val next = if (current.themeMode == NetSightThemeMode.CYBER_OPTICS) {
                NetSightThemeMode.CTOS_MINIMAL
            } else {
                NetSightThemeMode.CYBER_OPTICS
            }
            current.copy(themeMode = next)
        }
    }

    fun toggleMute() {
        val next = !_state.value.muted
        sfxEngine.isMuted = next
        _state.update { it.copy(muted = next) }
    }

    fun toggleGazeDwellPreset() {
        val nextLong = !_state.value.authenticLongGazeDwell
        val dwell = if (nextLong) GEEKERWAN_DWELL_MS else FAST_DWELL_MS
        val prevLocked = _state.value.optics.lockedDeviceId
        fsm = GazeOpticsFsm(GazeFsmConfig(acquireDwellMs = dwell))
        if (prevLocked != null) {
            fsm.onDeliberateSelect(prevLocked)
        }
        _state.update { current ->
            current.copy(
                authenticLongGazeDwell = nextLong,
                statusBanner = if (current.language == AppLanguage.ZH_CN) {
                    if (nextLong) "凝视锁定已切换为 2.0 秒真实蓄能环" else "凝视锁定已切换为 0.42 秒防误触迟滞"
                } else {
                    if (nextLong) "Gaze dwell set to 2.0s authentic lock ring" else "Gaze dwell set to 0.42s crisp hysteresis"
                },
            )
        }
    }

    /**
     * Controller Y/B Back handler wired to Android OnBackInvokedCallback.
     * Returns true when an overlay/panel was dismissed so the app stays alive in MR.
     */
    fun handleBackPress(): Boolean {
        val current = _state.value
        if (current.pendingConfirmation != null) {
            cancelPendingConfirmation()
            return true
        }
        if (current.videoWindowOpen) {
            closeVideoSeqCounter += 1L
            _state.update {
                it.copy(
                    videoWindowOpen = false,
                    closeVideoWindowRequestSeq = closeVideoSeqCounter,
                )
            }
            return true
        }
        if (current.optics.state == OpticsState.DECK_OPEN || current.optics.lockedDeviceId != null) {
            dismissDeck()
            return true
        }
        if (current.navSection != NavSection.OPTICS) {
            setNavSection(NavSection.OPTICS)
            return true
        }
        return false
    }

    /**
     * Casual hover / gaze targeting. Strictly emits ZERO audio or haptic cues (anti-Midas-touch).
     */
    fun onPointerHover(deviceId: String?) {
        hoveredDeviceId = deviceId
    }

    fun selectDevice(deviceId: String) {
        hoveredDeviceId = deviceId
        val step = fsm.onDeliberateSelect(deviceId)
        sfxEngine.play(step.sfxCue)
        emitHaptic(SpatialHapticPulseKind.LOCK_COMMIT)
        val device = _state.value.devices.firstOrNull { it.id == deviceId }
        holdToBreachTracker.reset()
        uiHoldPressed = false
        _state.update { current ->
            current.copy(
                optics = step.snapshot,
                pendingConfirmation = null,
                statusBanner = if (device != null) {
                    if (current.language == AppLanguage.ZH_CN) {
                        "已锁定 ${device.name} · 岐路司数据链已就绪"
                    } else {
                        "Locked ${device.name} · Kiroshi telemetry tethered"
                    }
                } else {
                    current.statusBanner
                },
            )
        }
        if (_state.value.bridgeConnected && device != null && device.streamUrl.isNotBlank() && device.rtspUrl.isNullOrBlank()) {
            startMjpegFeed(device)
        } else {
            stopMjpegFeed()
        }
    }

    fun dismissDeck() {
        hoveredDeviceId = null
        val step = fsm.dismissDeck()
        stopMjpegFeed()
        holdToBreachTracker.reset()
        uiHoldPressed = false
        _state.update { current ->
            val copy = NetSightI18n.copyFor(current.language)
            current.copy(
                optics = step.snapshot,
                pendingConfirmation = null,
                statusBanner = if (current.bridgeConnected) copy.radarBannerPaired else copy.radarBannerScanning,
            )
        }
    }

    fun triggerSignalAction(device: DeviceNode, action: SignalActionSpec) {
        if (!_state.value.bridgeConnected) {
            sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
            _state.update { current ->
                current.copy(
                    statusBanner = if (current.language == AppLanguage.ZH_CN) {
                        "请先在「联机引导 -> 阶段 1」完成伴侣桥配对后再执行控制指令"
                    } else {
                        "Pair Mac Companion Bridge in Setup Stage 1 before dispatching actions"
                    },
                )
            }
            return
        }
        if (action.isDestructive) {
            armDestructiveConfirmation(device, action)
            return
        }
        executeConfirmedAction(device, action, confirmToken = null)
    }

    fun setHoldToBreachPressed(pressed: Boolean) {
        uiHoldPressed = pressed
        if (!pressed) {
            holdToBreachTracker.reset()
        }
    }

    private fun armDestructiveConfirmation(device: DeviceNode, action: SignalActionSpec) {
        sfxEngine.play(OpticsSfxCue.CONFIRM_ARMED)
        scope.launch {
            val res = bridgeClient.requestActionConfirm(
                baseUrl = _state.value.bridgeUrlInput,
                token = sessionToken,
                deviceId = device.id,
                actionId = action.id,
            )
            val body = res.getOrNull()
            if (body == null || body.confirmToken.isBlank()) {
                sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                _state.update { current ->
                    current.copy(
                        statusBanner = localizedErrorMessage(
                            err = res.exceptionOrNull(),
                            zhFallback = "无法从伴侣桥获取高危操作确认令牌",
                            enFallback = "Could not arm confirm token from bridge",
                            lang = current.language,
                        ),
                    )
                }
                return@launch
            }
            val holdMs = body.holdMs.coerceAtLeast(HOLD_TO_BREACH_MS)
            holdToBreachTracker.configure(holdMs)
            uiHoldPressed = false
            _state.update { current ->
                current.copy(
                    pendingConfirmation = PendingConfirmation(
                        deviceId = device.id,
                        deviceName = device.name,
                        action = action,
                        confirmToken = body.confirmToken,
                        holdMs = holdMs,
                    ),
                    statusBanner = if (current.language == AppLanguage.ZH_CN) {
                        "安全锁已武装：长按捏合 1.5 秒执行「${action.label}」"
                    } else {
                        "Safety gate armed: hold 1.5s to breach ${action.label}"
                    },
                )
            }
        }
    }

    fun cancelPendingConfirmation() {
        uiHoldPressed = false
        holdToBreachTracker.reset()
        _state.update { current ->
            current.copy(
                pendingConfirmation = null,
                statusBanner = if (current.language == AppLanguage.ZH_CN) {
                    "已安全中止高危破译操作"
                } else {
                    "Confirm-tier breach cancelled safely"
                },
            )
        }
    }

    private fun executeConfirmedAction(
        device: DeviceNode,
        action: SignalActionSpec,
        confirmToken: String?,
    ) {
        val adapter = adapterRegistry.resolve(device, action) ?: return
        val execStep = fsm.beginExecution(action.id, cooldownMs = 700L)
        sfxEngine.play(execStep.sfxCue)
        _state.update { it.copy(optics = execStep.snapshot) }

        scope.launch {
            val result = adapter.execute(device, action, confirmToken)
            if (result.ok) {
                val coolStep = fsm.finishExecutionToCooldown(cooldownMs = 750L)
                result.ramBudget?.let { remoteRam ->
                    ramEngine.syncFromRemote(remoteRam, emptyMap(), System.currentTimeMillis())
                }
                _state.update { current ->
                    val updatedList = result.updatedDevice?.let { upd ->
                        current.bridgeDevices.map { if (it.id == upd.id) upd else it }
                    } ?: current.bridgeDevices
                    current.copy(
                        optics = coolStep.snapshot,
                        bridgeDevices = updatedList,
                        ramBudget = result.ramBudget ?: current.ramBudget,
                        statusBanner = "${action.label}: ${result.output}",
                    )
                }
            } else if (result.statusCode == 428 && !result.confirmToken.isNullOrBlank()) {
                sfxEngine.play(OpticsSfxCue.CONFIRM_ARMED)
                val holdMs = result.holdMs.coerceAtLeast(HOLD_TO_BREACH_MS)
                holdToBreachTracker.configure(holdMs)
                _state.update { current ->
                    current.copy(
                        pendingConfirmation = PendingConfirmation(
                            deviceId = device.id,
                            deviceName = device.name,
                            action = action,
                            confirmToken = result.confirmToken,
                            holdMs = holdMs,
                        ),
                        statusBanner = if (current.language == AppLanguage.ZH_CN) {
                            "安全锁已武装：请持续长按捏合 1.5 秒完成破译"
                        } else {
                            result.output.ifBlank { "Hold 1.5s to breach" }
                        },
                    )
                }
            } else {
                sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                val coolStep = fsm.finishExecutionToCooldown(cooldownMs = 350L)
                _state.update { current ->
                    val zh = current.language == AppLanguage.ZH_CN
                    val banner = when (result.errorCode) {
                        "bridge_unpaired" -> if (zh) {
                            "请先在「联机引导 -> 阶段 1」完成伴侣桥配对后再执行控制指令"
                        } else {
                            "Pair Mac Companion Bridge in Setup Stage 1 to execute live actions."
                        }

                        "bridge_unreachable" -> if (zh) {
                            "伴侣桥通信中断，无法下发指令"
                        } else {
                            result.output.ifBlank { "Bridge transport error" }
                        }

                        else -> if (zh) {
                            "指令被拒绝（${result.errorCode ?: result.statusCode}）"
                        } else {
                            result.output.ifBlank { "Signal rejected (${result.errorCode ?: result.statusCode})" }
                        }
                    }
                    current.copy(
                        optics = coolStep.snapshot,
                        statusBanner = banner,
                    )
                }
            }
        }
    }

    /**
     * Stage 3 "Pin to Reality": binds a persistent WorldTrackingManager 3D anchor to the physical device
     * and syncs it to `POST /api/v1/anchors` when the bridge is paired.
     */
    fun pinWorldAnchorForDevice(device: DeviceNode, rayOverride: RayPose? = null) {
        scope.launch {
            val existing = _state.value.anchors.firstOrNull { it.deviceId == device.id }
            val ray = rayOverride ?: _state.value.tracking.activeRay
            val (wx, wy, wz) = if (ray != null) {
                SpatialRayMath.projectAnchorPoint(ray, distanceMeters = 1.65f)
            } else {
                Triple(existing?.worldX ?: 0f, existing?.worldY ?: 1.25f, existing?.worldZ ?: -1.65f)
            }
            val uuid = trackingController.createWorldAnchor(
                name = "netsight:${device.id}",
                x = wx,
                y = wy,
                z = wz,
            )
            val fallbackSlot = defaultViewportSlotForIndex(
                index = _state.value.devices.indexOfFirst { it.id == device.id }.coerceAtLeast(0),
                total = _state.value.devices.size.coerceAtLeast(1),
            )
            val updated = SpatialDeviceAnchor(
                deviceId = device.id,
                kind = device.deviceKind,
                label = device.name,
                viewportX = existing?.viewportX ?: fallbackSlot.first,
                viewportY = existing?.viewportY ?: fallbackSlot.second,
                worldX = wx,
                worldY = wy,
                worldZ = wz,
                worldAnchorUuid = uuid,
                pinnedByUser = true,
            )
            anchorRepo.bindAnchor(updated)
            if (_state.value.bridgeConnected) {
                bridgeClient.upsertAnchor(_state.value.bridgeUrlInput, sessionToken, updated)
            }
            sfxEngine.play(OpticsSfxCue.LOCK_COMMIT)
            emitHaptic(SpatialHapticPulseKind.ANCHOR_PINNED)
            _state.update { current ->
                current.copy(
                    statusBanner = if (current.language == AppLanguage.ZH_CN) {
                        "已将 3D 空间锚点钉入现实：${device.name} (${uuid.take(10)})"
                    } else {
                        "Pinned 3D WorldAnchor to ${device.name} (${uuid.take(10)})"
                    },
                )
            }
        }
    }

    fun unbindWorldAnchor(deviceId: String) {
        scope.launch {
            val removed = anchorRepo.unbindAnchor(deviceId)
            trackingController.removeWorldAnchor(removed?.worldAnchorUuid)
            if (_state.value.bridgeConnected) {
                bridgeClient.deleteAnchor(_state.value.bridgeUrlInput, sessionToken, deviceId)
            }
            _state.update { current ->
                current.copy(
                    statusBanner = if (current.language == AppLanguage.ZH_CN) {
                        "已解除 $deviceId 的现实空间锚点"
                    } else {
                        "Unbound spatial WorldAnchor for $deviceId"
                    },
                )
            }
        }
    }

    fun handOffToGazeDrop(context: Context, device: DeviceNode) {
        val deepLink = device.buildGazeDropDeepLink()
        val intent = Intent(Intent.ACTION_VIEW, Uri.parse(deepLink)).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        }
        val launched = runCatching {
            context.startActivity(intent)
        }.isSuccess

        if (launched) {
            sfxEngine.play(OpticsSfxCue.DECK_OPEN)
            emitHaptic(SpatialHapticPulseKind.LOCK_COMMIT)
            _state.update { current ->
                current.copy(
                    statusBanner = if (current.language == AppLanguage.ZH_CN) {
                        "已通过 GazeDrop XR 移交目标：${device.name}"
                    } else {
                        "Handed off ${device.name} to GazeDrop XR"
                    },
                )
            }
        } else {
            sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
            _state.update { current ->
                current.copy(
                    statusBanner = if (current.language == AppLanguage.ZH_CN) {
                        "未检测到 GazeDrop XR 客户端（深链 $deepLink）"
                    } else {
                        "GazeDrop XR not installed yet ($deepLink)"
                    },
                )
            }
        }
    }

    fun updateBridgeUrl(url: String) {
        _state.update { it.copy(bridgeUrlInput = url) }
    }

    fun updatePairCode(code: String) {
        val digits = code.filter { it.isDigit() }.take(6)
        _state.update { it.copy(pairCodeInput = digits) }
    }

    fun selectDiscoveredBridge(bridge: DiscoveredBridge) {
        _state.update {
            it.copy(
                bridgeUrlInput = bridge.baseUrl,
                bridgeAutoPairAvailable = bridge.autoPairAvailable,
            )
        }
        probeBridgeHealth()
    }

    fun probeBridgeHealth() {
        val url = _state.value.bridgeUrlInput
        scope.launch {
            _state.update {
                it.copy(
                    linkState = BridgeLinkState.PROBING,
                    bridgeStatusDetail = if (it.language == AppLanguage.ZH_CN) "正在探测 $url..." else "Probing $url...",
                )
            }
            val result = bridgeClient.fetchHealth(url)
            result.onSuccess { health ->
                _state.update { current ->
                    current.copy(
                        linkState = if (current.bridgeConnected) BridgeLinkState.LIVE_CONNECTED else BridgeLinkState.PAIRING_REQUIRED,
                        bridgeAutoPairAvailable = health.autoPairAvailable,
                        bridgeStatusDetail = if (current.language == AppLanguage.ZH_CN) {
                            "${health.service} v${health.version} · 已发现 ${health.devicesCount} 台设备（${health.liveReadyCount} 台就绪）"
                        } else {
                            "${health.service} v${health.version} · ${health.devicesCount} devices (${health.liveReadyCount} live)"
                        },
                        statusBanner = if (health.autoPairAvailable) {
                            if (current.language == AppLanguage.ZH_CN) {
                                "探测成功：本机伴侣桥已就绪，点击「一键自动配对」即可连接"
                            } else {
                                "Local Companion Bridge ready · tap 1-Tap Auto-Pair"
                            }
                        } else {
                            if (current.language == AppLanguage.ZH_CN) {
                                "伴侣桥在线 · 请输入终端显示的 6 位配对码"
                            } else {
                                "Bridge reachable · enter 6-digit pairing code"
                            }
                        },
                    )
                }
            }.onFailure { err ->
                _state.update {
                    it.copy(
                        bridgeConnected = false,
                        linkState = BridgeLinkState.UNREACHABLE,
                        bridgeAutoPairAvailable = false,
                        bridgeStatusDetail = localizedErrorMessage(
                            err = err,
                            zhFallback = "无法连接到伴侣桥",
                            enFallback = "Unreachable",
                            lang = it.language,
                        ),
                        statusBanner = if (it.language == AppLanguage.ZH_CN) {
                            "伴侣桥不可达，正在使用设备端局域网直扫雷达"
                        } else {
                            "Bridge unreachable · on-device LAN radar remains active"
                        },
                    )
                }
            }
        }
    }

    fun autoPairLocalBridge() {
        val url = _state.value.bridgeUrlInput.ifBlank { NetDeckBridgeClient.DEFAULT_LOOPBACK_URL }
        scope.launch {
            _state.update {
                it.copy(
                    linkState = BridgeLinkState.CONNECTING,
                    bridgeStatusDetail = if (it.language == AppLanguage.ZH_CN) "正在通过回环通道一键配对..." else "Auto-pairing via loopback...",
                )
            }
            val health = bridgeClient.fetchHealth(url).getOrElse { err ->
                _state.update {
                    it.copy(
                        linkState = BridgeLinkState.UNREACHABLE,
                        bridgeStatusDetail = localizedErrorMessage(
                            err = err,
                            zhFallback = "伴侣桥不可达",
                            enFallback = "Bridge unreachable",
                            lang = it.language,
                        ),
                    )
                }
                return@launch
            }
            val pairRes = bridgeClient.claimAutoPair(url).getOrElse { err ->
                sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                _state.update {
                    it.copy(
                        linkState = BridgeLinkState.PAIRING_REQUIRED,
                        bridgeStatusDetail = localizedErrorMessage(
                            err = err,
                            zhFallback = "自动配对被拒绝，请改用 6 位局域网配对码",
                            enFallback = "Auto-pair rejected (use 6-digit LAN code)",
                            lang = it.language,
                        ),
                    )
                }
                return@launch
            }
            finishPairingAndConnect(url, health.wsPath, health.autoPairAvailable, health.hostName, pairRes)
        }
    }

    fun connectWithPairCode() {
        val url = _state.value.bridgeUrlInput
        val code = _state.value.pairCodeInput.trim()
        scope.launch {
            _state.update { it.copy(linkState = BridgeLinkState.CONNECTING) }
            val health = bridgeClient.fetchHealth(url).getOrElse { err ->
                _state.update {
                    it.copy(
                        linkState = BridgeLinkState.UNREACHABLE,
                        bridgeStatusDetail = localizedErrorMessage(
                            err = err,
                            zhFallback = "伴侣桥不可达",
                            enFallback = "Bridge unreachable",
                            lang = it.language,
                        ),
                    )
                }
                return@launch
            }
            if (code.length != 6) {
                if (health.autoPairAvailable) {
                    autoPairLocalBridge()
                    return@launch
                }
                _state.update {
                    it.copy(
                        linkState = BridgeLinkState.PAIRING_REQUIRED,
                        bridgeStatusDetail = if (it.language == AppLanguage.ZH_CN) {
                            "请输入 6 位数字配对码"
                        } else {
                            "Enter 6-digit pairing code"
                        },
                    )
                }
                return@launch
            }
            val pairRes = bridgeClient.claimPairCode(url, code).getOrElse { err ->
                sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                _state.update {
                    it.copy(
                        linkState = BridgeLinkState.PAIRING_REQUIRED,
                        bridgeStatusDetail = localizedErrorMessage(
                            err = err,
                            zhFallback = "配对码无效或已过期",
                            enFallback = "Invalid pairing code",
                            lang = it.language,
                        ),
                    )
                }
                return@launch
            }
            finishPairingAndConnect(url, health.wsPath, health.autoPairAvailable, health.hostName, pairRes)
        }
    }

    private suspend fun finishPairingAndConnect(
        baseUrl: String,
        wsPath: String,
        autoPairAvailable: Boolean,
        hostName: String,
        pairRes: dev.netsight.mr.model.PairClaimResponse,
    ) {
        sessionToken = pairRes.token
        tokenStore.save(
            StoredBridgeSession(
                baseUrl = baseUrl,
                token = pairRes.token,
                sessionId = pairRes.sessionId,
                expiresAt = pairRes.expiresAt,
            ),
        )
        bridgeClient.fetchDevices(baseUrl, sessionToken).onSuccess { snap ->
            applyBridgeSnapshot(snap)
        }
        sfxEngine.play(OpticsSfxCue.LOCK_COMMIT)
        emitHaptic(SpatialHapticPulseKind.LOCK_COMMIT)
        markBridgeConnected(baseUrl, wsPath, autoPairAvailable, hostName)
        refreshProtocolHubs()
        syncRemoteAnchors()
    }

    private fun markBridgeConnected(
        baseUrl: String,
        wsPath: String,
        autoPairAvailable: Boolean,
        hostName: String,
    ) {
        _state.update { current ->
            val copy = NetSightI18n.copyFor(current.language)
            current.copy(
                bridgeUrlInput = baseUrl,
                bridgeConnected = true,
                bridgeHasStoredToken = true,
                bridgeAutoPairAvailable = autoPairAvailable,
                linkState = BridgeLinkState.LIVE_CONNECTED,
                wsReconnectAttempt = 0,
                bridgeStatusDetail = if (current.language == AppLanguage.ZH_CN) {
                    if (hostName.isNotBlank()) "$hostName · WS 实时在线" else "WS 实时在线"
                } else {
                    if (hostName.isNotBlank()) "$hostName · WS Live" else "WS Live"
                },
                statusBanner = copy.radarBannerPaired,
            )
        }
        startBridgeWebSocketWithReconnect(baseUrl, wsPath)
    }

    fun disconnectAndClearToken() {
        wsJob?.cancel()
        wsJob = null
        stopMjpegFeed()
        sessionToken = null
        tokenStore.clear()
        _state.update { current ->
            val copy = NetSightI18n.copyFor(current.language)
            current.copy(
                bridgeConnected = false,
                bridgeHasStoredToken = false,
                bridgeDevices = emptyList(),
                host = HostTelemetry(),
                linkState = BridgeLinkState.RADAR_STANDBY,
                wsReconnectAttempt = 0,
                bridgeStatusDetail = "",
                statusBanner = copy.radarBannerScanning,
            )
        }
    }

    private fun startBridgeWebSocketWithReconnect(baseUrl: String, wsPath: String) {
        wsJob?.cancel()
        wsJob = scope.launch {
            bridgeClient.observeTelemetryWithReconnect(
                baseUrl = baseUrl,
                tokenProvider = { sessionToken },
                wsPath = wsPath,
            ).collect { event ->
                when (event) {
                    is BridgeWsEvent.Connected -> {
                        _state.update {
                            it.copy(
                                bridgeConnected = true,
                                linkState = BridgeLinkState.LIVE_CONNECTED,
                                wsReconnectAttempt = 0,
                            )
                        }
                    }

                    is BridgeWsEvent.Frame -> {
                        applyBridgeSnapshot(event.snapshot)
                    }

                    is BridgeWsEvent.Reconnecting -> {
                        _state.update {
                            val sec = (event.nextDelayMs / 1000).coerceAtLeast(1)
                            it.copy(
                                bridgeConnected = false,
                                linkState = BridgeLinkState.RECONNECTING,
                                wsReconnectAttempt = event.attempt,
                                bridgeStatusDetail = if (it.language == AppLanguage.ZH_CN) {
                                    "第 ${event.attempt} 次断线重连中，${sec} 秒后重试"
                                } else {
                                    "Retry #${event.attempt} in ${sec}s (${event.reason})"
                                },
                            )
                        }
                    }

                    is BridgeWsEvent.Unauthorized -> {
                        sessionToken = null
                        tokenStore.clear()
                        _state.update {
                            it.copy(
                                bridgeConnected = false,
                                bridgeHasStoredToken = false,
                                linkState = BridgeLinkState.PAIRING_REQUIRED,
                                bridgeStatusDetail = if (it.language == AppLanguage.ZH_CN) {
                                    "伴侣桥会话令牌已失效，请重新配对"
                                } else {
                                    event.reason
                                },
                            )
                        }
                    }
                }
            }
        }
    }

    fun refreshProtocolHubs() {
        if (!_state.value.bridgeConnected) return
        scope.launch {
            bridgeClient.fetchHubs(_state.value.bridgeUrlInput, sessionToken).onSuccess { summary ->
                _state.update { it.copy(protocolHubs = summary) }
            }
        }
    }

    fun submitProtocolHubConfig(kind: ProtocolHubKind, fields: Map<String, String>) {
        if (!_state.value.bridgeConnected) {
            _state.update {
                it.copy(hubFeedbackMessage = NetSightI18n.copyFor(it.language).hubPairRequiredBridgeNote)
            }
            return
        }
        scope.launch {
            _state.update { it.copy(hubSubmissionBusy = true, hubFeedbackMessage = "") }
            val res = bridgeClient.configureProtocolHub(
                baseUrl = _state.value.bridgeUrlInput,
                token = sessionToken,
                kind = kind,
                fields = fields,
            )
            res.onSuccess { cfg ->
                if (cfg.ok) {
                    sfxEngine.play(OpticsSfxCue.LOCK_COMMIT)
                    emitHaptic(SpatialHapticPulseKind.LOCK_COMMIT)
                    refreshProtocolHubs()
                    bridgeClient.fetchDevices(_state.value.bridgeUrlInput, sessionToken).onSuccess { snap ->
                        applyBridgeSnapshot(snap)
                    }
                } else {
                    sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                }
                _state.update {
                    val feedback = if (it.language == AppLanguage.ZH_CN) {
                        if (cfg.ok) {
                            "${NetSightI18n.copyFor(it.language).hubTitle(kind)} 已配置并同步"
                        } else {
                            "协议中枢配置被拒绝，请检查参数与凭据"
                        }
                    } else {
                        cfg.message
                    }
                    it.copy(
                        hubSubmissionBusy = false,
                        hubFeedbackMessage = feedback,
                        statusBanner = feedback,
                    )
                }
            }.onFailure { err ->
                sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                _state.update {
                    it.copy(
                        hubSubmissionBusy = false,
                        hubFeedbackMessage = localizedErrorMessage(
                            err = err,
                            zhFallback = "协议中枢配置失败，请检查网络与地址",
                            enFallback = "Hub configuration failed",
                            lang = it.language,
                        ),
                    )
                }
            }
        }
    }

    private fun syncRemoteAnchors() {
        scope.launch {
            bridgeClient.fetchAnchors(_state.value.bridgeUrlInput, sessionToken).onSuccess { remote ->
                anchorRepo.mergeRemoteAnchors(remote)
            }
        }
    }

    private fun applyBridgeSnapshot(snap: TelemetrySnapshot) {
        val cooldowns = buildMap<String, Long> {
            snap.devices.forEach { d ->
                d.actions.forEach { a ->
                    if (a.cooldownRemainingMs > 0L) {
                        put(RamBudgetEngine.cooldownKey(d.id, a.id), a.cooldownRemainingMs)
                    }
                }
            }
        }
        ramEngine.syncFromRemote(snap.ramBudget, cooldowns, System.currentTimeMillis())

        val embeddedAnchors = snap.devices.mapNotNull { d ->
            val a = d.anchor ?: return@mapNotNull null
            SpatialDeviceAnchor(
                deviceId = d.id,
                kind = d.deviceKind,
                label = a.label.ifBlank { d.name },
                viewportX = a.viewportX.coerceIn(0.08f, 0.92f),
                viewportY = a.viewportY.coerceIn(0.14f, 0.86f),
                worldX = a.worldX,
                worldY = a.worldY,
                worldZ = a.worldZ,
                worldAnchorUuid = a.worldAnchorUuid.takeIf { it.isNotBlank() },
                pinnedByUser = true,
            )
        }
        if (embeddedAnchors.isNotEmpty()) {
            anchorRepo.mergeRemoteAnchors(embeddedAnchors)
        }

        _state.update { current ->
            val mergedEvents = when {
                snap.actionEvent != null -> (listOf(snap.actionEvent) + current.recentEvents).take(20)
                snap.recentEvents.isNotEmpty() -> snap.recentEvents
                else -> current.recentEvents
            }
            val mergedDevices = when {
                snap.devices.isNotEmpty() -> snap.devices
                snap.updatedDevice != null -> {
                    val exists = current.bridgeDevices.any { it.id == snap.updatedDevice.id }
                    if (exists) {
                        current.bridgeDevices.map { if (it.id == snap.updatedDevice.id) snap.updatedDevice else it }
                    } else {
                        current.bridgeDevices + snap.updatedDevice
                    }
                }
                else -> current.bridgeDevices
            }
            current.copy(
                bridgeDevices = mergedDevices,
                host = if (snap.host.hasLiveTelemetry) snap.host else current.host,
                ramBudget = snap.ramBudget,
                recentEvents = mergedEvents,
            )
        }
    }

    fun requestMjpegFallback(device: DeviceNode) {
        if (!_state.value.bridgeConnected || device.streamUrl.isBlank()) return
        if (_state.value.liveFeedDeviceId == device.id && mjpegJob?.isActive == true) return
        startMjpegFeed(device)
    }

    private fun startMjpegFeed(device: DeviceNode) {
        stopMjpegFeed()
        val baseUrl = _state.value.bridgeUrlInput
        mjpegJob = scope.launch {
            runCatching {
                bridgeClient.streamMjpegFrames(
                    baseUrl = baseUrl,
                    streamPath = device.streamUrl,
                    token = sessionToken,
                    fps = 15,
                ) { bitmap ->
                    _state.update {
                        it.copy(
                            liveFeedFrame = bitmap.asImageBitmap(),
                            liveFeedDeviceId = device.id,
                        )
                    }
                }
            }
        }
    }

    private fun stopMjpegFeed() {
        mjpegJob?.cancel()
        mjpegJob = null
        _state.update { it.copy(liveFeedFrame = null, liveFeedDeviceId = null) }
    }

    /**
     * Resolves deterministic Kiroshi radar viewport + world coordinates for every real discovered device,
     * preferring user-pinned WorldAnchors and distributing unpinned devices cleanly around the optics arc.
     */
    fun effectiveAnchorsForCurrentDevices(): List<SpatialDeviceAnchor> {
        val current = _state.value
        val byId = current.anchors.associateBy { it.deviceId }
        val list = current.devices
        return list.mapIndexed { idx, dev ->
            byId[dev.id] ?: run {
                val (vx, vy) = defaultViewportSlotForIndex(idx, list.size)
                val angleRad = ((vx - 0.5f) * 1.3f).toDouble()
                SpatialDeviceAnchor(
                    deviceId = dev.id,
                    kind = dev.deviceKind,
                    label = dev.name,
                    viewportX = vx,
                    viewportY = vy,
                    worldX = (sin(angleRad) * 1.65).toFloat(),
                    worldY = 1.45f - (vy - 0.5f) * 0.7f,
                    worldZ = (-cos(angleRad) * 1.65).toFloat(),
                    pinnedByUser = false,
                )
            }
        }
    }

    companion object {
        const val FAST_DWELL_MS = 420L
        const val GEEKERWAN_DWELL_MS = 2000L

        fun defaultViewportSlotForIndex(index: Int, total: Int): Pair<Float, Float> {
            if (total <= 1) return 0.50f to 0.48f
            val clamped = total.coerceAtMost(8)
            val angle = -PI * 0.75 + (2.0 * PI * (index % clamped) / clamped)
            val x = (0.50 + 0.30 * cos(angle)).toFloat().coerceIn(0.16f, 0.84f)
            val y = (0.52 + 0.26 * sin(angle)).toFloat().coerceIn(0.22f, 0.82f)
            return x to y
        }

        @Volatile
        private var sharedInstance: NetSightController? = null

        fun getInstance(context: Context? = null): NetSightController =
            sharedInstance ?: synchronized(this) {
                sharedInstance ?: NetSightController(context?.applicationContext).also {
                    sharedInstance = it
                }
            }
    }
}
