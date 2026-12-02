package dev.netsight.mr.ui

import android.content.Context
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import dev.netsight.mr.audio.TacticalSfxEngine
import dev.netsight.mr.core.GazeFsmConfig
import dev.netsight.mr.core.GazeOpticsFsm
import dev.netsight.mr.core.OpticsFsmSnapshot
import dev.netsight.mr.core.RamBudgetEngine
import dev.netsight.mr.core.SimGridEngine
import dev.netsight.mr.model.ActionEvent
import dev.netsight.mr.model.ConnectionMode
import dev.netsight.mr.model.DeviceKind
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.DiscoveredBridge
import dev.netsight.mr.model.HostTelemetry
import dev.netsight.mr.model.InputRaySource
import dev.netsight.mr.model.NavSection
import dev.netsight.mr.model.NetSightThemeMode
import dev.netsight.mr.model.OpticsSfxCue
import dev.netsight.mr.model.PendingConfirmation
import dev.netsight.mr.model.RamBudget
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.model.SpatialDeviceAnchor
import dev.netsight.mr.network.NetDeckBridgeClient
import dev.netsight.mr.plugin.NetDeckBridgeSignalAdapter
import dev.netsight.mr.plugin.SignalAdapterRegistry
import dev.netsight.mr.plugin.SimGridSignalAdapter
import dev.netsight.mr.spatial.DeviceAnchorRepository
import dev.netsight.mr.spatial.RayPose
import dev.netsight.mr.spatial.SpatialRayMath
import dev.netsight.mr.spatial.SpatialTrackingController
import dev.netsight.mr.spatial.SpatialTrackingTelemetry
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

data class NetSightUiState(
    val themeMode: NetSightThemeMode = NetSightThemeMode.CYBER_OPTICS,
    val navSection: NavSection = NavSection.OPTICS,
    val connectionMode: ConnectionMode = ConnectionMode.SIM_GRID,
    val muted: Boolean = false,
    val authenticLongGazeDwell: Boolean = false,
    val optics: OpticsFsmSnapshot = OpticsFsmSnapshot(),
    val devices: List<DeviceNode> = emptyList(),
    val anchors: List<SpatialDeviceAnchor> = emptyList(),
    val host: HostTelemetry = HostTelemetry(),
    val ramBudget: RamBudget = RamBudget(),
    val recentEvents: List<ActionEvent> = emptyList(),
    val terminalLines: List<String> = emptyList(),
    val audioSpectrum: List<Float> = List(16) { 0.25f },
    val roomPowerHistory: List<Float> = List(20) { 0.5f },
    val cameraAlertLevel: Float = 0.35f,
    val liveFeedFrame: ImageBitmap? = null,
    val liveFeedDeviceId: String? = null,
    val pendingConfirmation: PendingConfirmation? = null,
    val statusBanner: String = "SimGrid MR Active · Gaze or tap any target to lock",
    val bridgeUrlInput: String = "http://localhost:9477",
    val pairCodeInput: String = "",
    val bridgeDemoHintCode: String? = null,
    val bridgeConnected: Boolean = false,
    val bridgeStatusLabel: String = "Standby (SimGrid Demo)",
    val discoveredBridges: List<DiscoveredBridge> = emptyList(),
    val tracking: SpatialTrackingTelemetry = SpatialTrackingTelemetry(),
    val videoWindowOpen: Boolean = false,
    val fullSpaceStageOpen: Boolean = false,
) {
    val focusedDeviceId: String?
        get() = optics.lockedDeviceId ?: optics.candidateDeviceId

    val lockedDevice: DeviceNode?
        get() = devices.firstOrNull { it.id == optics.lockedDeviceId }

    val focusedDevice: DeviceNode?
        get() = devices.firstOrNull { it.id == focusedDeviceId }
}

/**
 * Shared state controller across all NetSight MR spatial containers:
 * - DefaultWindowContainer (Planar Tactical Optics HUD)
 * - Detached VideoStreamWindow (Multi-Window live feed)
 * - Full Space Stage (Mixed Reality WorldAnchor & 6DoF/Eye/Hand tracking)
 */
class NetSightController(
    private val appContext: Context? = null,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val ramEngine = RamBudgetEngine(maxRam = 12, rechargePerSec = 1.0f)
    private val simGrid = SimGridEngine(ramEngine)
    private val bridgeClient = NetDeckBridgeClient()
    private val sfxEngine = TacticalSfxEngine()
    private val anchorRepo = DeviceAnchorRepository(appContext, simGrid.defaultAnchors())
    private val trackingController = SpatialTrackingController()
    private val adapterRegistry = SignalAdapterRegistry()

    private var fsm = GazeOpticsFsm(GazeFsmConfig(acquireDwellMs = FAST_DWELL_MS))
    private var hoveredDeviceId: String? = null
    private var sessionToken: String? = null

    private var clockJob: Job? = null
    private var wsJob: Job? = null
    private var mjpegJob: Job? = null
    private var mdnsJob: Job? = null
    private var trackingRelayJob: Job? = null

    private val _state = MutableStateFlow(buildInitialState())
    val state: StateFlow<NetSightUiState> = _state.asStateFlow()

    init {
        adapterRegistry.register(SimGridSignalAdapter(simGrid))
        adapterRegistry.register(
            NetDeckBridgeSignalAdapter(
                client = bridgeClient,
                baseUrlProvider = {
                    if (_state.value.connectionMode == ConnectionMode.LIVE_BRIDGE && _state.value.bridgeConnected) {
                        _state.value.bridgeUrlInput
                    } else {
                        ""
                    }
                },
                tokenProvider = { sessionToken },
            ),
        )
        startClockLoop()
        observeAnchors()
        appContext?.let { startMdnsDiscovery(it) }
    }

    private fun buildInitialState(): NetSightUiState {
        val snap = simGrid.snapshot()
        return NetSightUiState(
            devices = snap.devices,
            anchors = anchorRepo.anchors.value,
            host = snap.host,
            ramBudget = snap.ramBudget,
            recentEvents = snap.recentEvents,
            terminalLines = snap.terminalLines,
            audioSpectrum = snap.audioSpectrum,
            roomPowerHistory = snap.roomPowerHistory,
            cameraAlertLevel = snap.cameraAlertLevel,
        )
    }

    private fun observeAnchors() {
        scope.launch {
            anchorRepo.anchors.collect { anchors ->
                _state.update { it.copy(anchors = anchors) }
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
                sfxEngine.play(step.sfxCue)

                if (_state.value.connectionMode == ConnectionMode.SIM_GRID) {
                    val simSnap = simGrid.tick(tickMs)
                    _state.update { current ->
                        current.copy(
                            optics = step.snapshot,
                            devices = simSnap.devices,
                            host = simSnap.host,
                            ramBudget = simSnap.ramBudget,
                            recentEvents = simSnap.recentEvents,
                            terminalLines = simSnap.terminalLines,
                            audioSpectrum = simSnap.audioSpectrum,
                            roomPowerHistory = simSnap.roomPowerHistory,
                            cameraAlertLevel = simSnap.cameraAlertLevel,
                        )
                    }
                } else {
                    val ramSnap = ramEngine.tick(tickMs, System.currentTimeMillis())
                    _state.update { current ->
                        current.copy(
                            optics = step.snapshot,
                            ramBudget = ramSnap,
                        )
                    }
                }
            }
        }
    }

    private fun startMdnsDiscovery(context: Context) {
        mdnsJob?.cancel()
        mdnsJob = scope.launch {
            bridgeClient.discoverBridges(context).collect { found ->
                _state.update { current ->
                    val existing = current.discoveredBridges.filterNot {
                        it.host == found.host && it.port == found.port
                    }
                    current.copy(discoveredBridges = (listOf(found) + existing).take(6))
                }
            }
        }
    }

    fun startFullSpaceTracking() {
        _state.update { it.copy(fullSpaceStageOpen = true) }
        trackingController.start(scope) { commitRay ->
            val hitId = commitRay?.let {
                SpatialRayMath.findRayHitDeviceId(it, _state.value.anchors)
            } ?: hoveredDeviceId
            if (hitId != null) {
                selectDevice(hitId)
            }
        }
        trackingRelayJob?.cancel()
        trackingRelayJob = scope.launch {
            trackingController.telemetry.collect { track ->
                val rayHit = track.activeRay?.let {
                    SpatialRayMath.findRayHitDeviceId(it, _state.value.anchors)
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
        _state.update {
            it.copy(
                authenticLongGazeDwell = nextLong,
                statusBanner = if (nextLong) {
                    "Gaze Dwell set to 2.0s Authentic Lock Ring"
                } else {
                    "Gaze Dwell set to 0.42s Crisp Hysteresis"
                },
            )
        }
    }

    /**
     * Casual hover / gaze targeting. Strictly emits ZERO audio cues (anti-Midas-touch).
     */
    fun onPointerHover(deviceId: String?) {
        hoveredDeviceId = deviceId
    }

    /**
     * Deliberate commit (pinch, Space Controller trigger, or direct click/tap).
     * Locks immediately, opens the Signal Deck, plays intentional lock cue, and starts live MJPEG if bridged.
     */
    fun selectDevice(deviceId: String) {
        hoveredDeviceId = deviceId
        val step = fsm.onDeliberateSelect(deviceId)
        sfxEngine.play(step.sfxCue)
        val device = _state.value.devices.firstOrNull { it.id == deviceId }
        _state.update {
            it.copy(
                optics = step.snapshot,
                pendingConfirmation = null,
                statusBanner = device?.let { d -> "Locked ${d.name} · Signal Deck armed" }
                    ?: "Target locked",
            )
        }
        if (_state.value.connectionMode == ConnectionMode.LIVE_BRIDGE && _state.value.bridgeConnected && device != null) {
            startMjpegFeed(device)
        }
    }

    fun dismissDeck() {
        hoveredDeviceId = null
        val step = fsm.dismissDeck()
        stopMjpegFeed()
        _state.update {
            it.copy(
                optics = step.snapshot,
                pendingConfirmation = null,
                statusBanner = "Scanning room optics · Gaze or tap a target",
            )
        }
    }

    fun triggerSignalAction(device: DeviceNode, action: SignalActionSpec) {
        if (action.requiresConfirm) {
            armDestructiveConfirmation(device, action)
            return
        }
        executeConfirmedAction(device, action, confirmToken = null)
    }

    private fun armDestructiveConfirmation(device: DeviceNode, action: SignalActionSpec) {
        sfxEngine.play(OpticsSfxCue.CONFIRM_ARMED)
        scope.launch {
            val token: String
            val holdMs: Long
            if (_state.value.connectionMode == ConnectionMode.LIVE_BRIDGE && _state.value.bridgeConnected) {
                val res = bridgeClient.requestActionConfirm(
                    baseUrl = _state.value.bridgeUrlInput,
                    token = sessionToken,
                    deviceId = device.id,
                    actionId = action.id,
                )
                val body = res.getOrNull()
                token = body?.confirmToken.orEmpty().ifBlank { "confirm-${device.id}-${action.id}" }
                holdMs = body?.holdMs ?: 1200L
            } else {
                token = simGrid.requestConfirmToken(device.id, action.id)
                holdMs = 1200L
            }
            _state.update {
                it.copy(
                    pendingConfirmation = PendingConfirmation(
                        deviceId = device.id,
                        deviceName = device.name,
                        action = action,
                        confirmToken = token,
                        holdMs = holdMs,
                    ),
                    statusBanner = "Confirm Tier-3 action: ${action.label} on ${device.name}",
                )
            }
        }
    }

    fun cancelPendingConfirmation() {
        _state.update {
            it.copy(
                pendingConfirmation = null,
                statusBanner = "Tier-3 signal action cancelled safely",
            )
        }
    }

    fun confirmPendingAction() {
        val pending = _state.value.pendingConfirmation ?: return
        val device = _state.value.devices.firstOrNull { it.id == pending.deviceId } ?: return
        _state.update { it.copy(pendingConfirmation = null) }
        executeConfirmedAction(device, pending.action, pending.confirmToken)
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
                    if (_state.value.connectionMode == ConnectionMode.LIVE_BRIDGE) {
                        ramEngine.syncFromRemote(remoteRam, emptyMap(), System.currentTimeMillis())
                    }
                }
                _state.update { current ->
                    val updatedList = result.updatedDevice?.let { upd ->
                        current.devices.map { if (it.id == upd.id) upd else it }
                    } ?: current.devices
                    current.copy(
                        optics = coolStep.snapshot,
                        devices = updatedList,
                        ramBudget = result.ramBudget ?: current.ramBudget,
                        statusBanner = "${action.label}: ${result.output}",
                    )
                }
            } else if (result.statusCode == 428 && !result.confirmToken.isNullOrBlank()) {
                sfxEngine.play(OpticsSfxCue.CONFIRM_ARMED)
                _state.update {
                    it.copy(
                        pendingConfirmation = PendingConfirmation(
                            deviceId = device.id,
                            deviceName = device.name,
                            action = action,
                            confirmToken = result.confirmToken,
                        ),
                        statusBanner = result.output.ifBlank { "Confirmation required" },
                    )
                }
            } else {
                sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                val coolStep = fsm.finishExecutionToCooldown(cooldownMs = 350L)
                _state.update {
                    it.copy(
                        optics = coolStep.snapshot,
                        statusBanner = result.output.ifBlank { "Signal rejected (${result.errorCode ?: result.statusCode})" },
                    )
                }
            }
        }
    }

    /**
     * 1-pinch / 1-tap WorldAnchor tagging for a physical device in the room.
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
            val updated = SpatialDeviceAnchor(
                deviceId = device.id,
                kind = device.deviceKind,
                label = device.name,
                viewportX = existing?.viewportX ?: 0.5f,
                viewportY = existing?.viewportY ?: 0.5f,
                worldX = wx,
                worldY = wy,
                worldZ = wz,
                worldAnchorUuid = uuid,
                pinnedByUser = true,
            )
            anchorRepo.bindAnchor(updated)
            sfxEngine.play(OpticsSfxCue.LOCK_COMMIT)
            _state.update {
                it.copy(statusBanner = "WorldAnchor bound to ${device.name} (${uuid.take(12)})")
            }
        }
    }

    fun unbindWorldAnchor(deviceId: String) {
        scope.launch {
            val removed = anchorRepo.unbindAnchor(deviceId)
            trackingController.removeWorldAnchor(removed?.worldAnchorUuid)
            _state.update {
                it.copy(statusBanner = "Unbound spatial WorldAnchor for $deviceId")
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
                statusBanner = "Selected mDNS bridge ${bridge.serviceName} (${bridge.baseUrl})",
            )
        }
        probeBridgeHealth()
    }

    fun switchToSimGridMode() {
        wsJob?.cancel()
        wsJob = null
        stopMjpegFeed()
        val snap = simGrid.snapshot()
        _state.update {
            it.copy(
                connectionMode = ConnectionMode.SIM_GRID,
                bridgeConnected = false,
                bridgeStatusLabel = "Standby (SimGrid Demo)",
                devices = snap.devices,
                host = snap.host,
                ramBudget = snap.ramBudget,
                recentEvents = snap.recentEvents,
                statusBanner = "Switched to Zero-Backend SimGrid MR Demo Mode",
            )
        }
    }

    fun probeBridgeHealth() {
        val url = _state.value.bridgeUrlInput
        scope.launch {
            _state.update { it.copy(bridgeStatusLabel = "Probing $url...") }
            val result = bridgeClient.fetchHealth(url)
            result.onSuccess { health ->
                _state.update { current ->
                    current.copy(
                        bridgeDemoHintCode = health.demoPairCode,
                        pairCodeInput = if (current.pairCodeInput.isBlank() && !health.demoPairCode.isNullOrBlank()) {
                            health.demoPairCode
                        } else {
                            current.pairCodeInput
                        },
                        bridgeStatusLabel = "Reachable · ${health.service} v${health.version} (${health.mode})",
                        statusBanner = if (!health.demoPairCode.isNullOrBlank()) {
                            "Bridge reachable (demo pair code auto-filled)"
                        } else {
                            "Bridge reachable · enter 6-digit pairing code"
                        },
                    )
                }
            }.onFailure { err ->
                _state.update {
                    it.copy(
                        bridgeConnected = false,
                        bridgeStatusLabel = "Unreachable · ${err.message ?: "check LAN URL"}",
                        statusBanner = "Bridge unreachable · staying responsive in SimGrid",
                    )
                }
            }
        }
    }

    fun connectLiveBridge() {
        val url = _state.value.bridgeUrlInput
        val code = _state.value.pairCodeInput
        scope.launch {
            _state.update { it.copy(bridgeStatusLabel = "Pairing with netdeck-bridge...") }
            val health = bridgeClient.fetchHealth(url).getOrElse { err ->
                _state.update {
                    it.copy(
                        bridgeStatusLabel = "Connection failed: ${err.message}",
                        statusBanner = "Could not reach bridge at $url",
                    )
                }
                return@launch
            }
            val effectiveCode = code.ifBlank { health.demoPairCode.orEmpty() }
            if (health.pairRequired) {
                if (effectiveCode.length != 6) {
                    _state.update {
                        it.copy(
                            bridgeStatusLabel = "Enter 6-digit pairing code",
                            statusBanner = "Bridge requires a 6-digit pairing token",
                        )
                    }
                    return@launch
                }
                val pairRes = bridgeClient.claimPairCode(url, effectiveCode).getOrElse { err ->
                    sfxEngine.play(OpticsSfxCue.ACTION_REJECTED)
                    _state.update {
                        it.copy(
                            bridgeStatusLabel = "Pairing rejected: ${err.message}",
                            statusBanner = "Invalid or expired 6-digit pairing code",
                        )
                    }
                    return@launch
                }
                sessionToken = pairRes.token
            }

            val devRes = bridgeClient.fetchDevices(url, sessionToken).getOrNull()
            if (devRes != null) {
                applyBridgeSnapshot(devRes)
            }
            sfxEngine.play(OpticsSfxCue.LOCK_COMMIT)
            _state.update {
                it.copy(
                    connectionMode = ConnectionMode.LIVE_BRIDGE,
                    bridgeConnected = true,
                    bridgeStatusLabel = "Connected (${health.mode}) · WS Live",
                    statusBanner = "Paired with netdeck-bridge · Live telemetry active",
                )
            }
            startBridgeWebSocket(url, health.wsPath)
            _state.value.lockedDevice?.let { startMjpegFeed(it) }
        }
    }

    private fun startBridgeWebSocket(baseUrl: String, wsPath: String) {
        wsJob?.cancel()
        wsJob = scope.launch {
            bridgeClient.observeTelemetry(baseUrl, sessionToken, wsPath).collect { res ->
                res.onSuccess { snap ->
                    applyBridgeSnapshot(snap)
                }.onFailure { err ->
                    _state.update {
                        it.copy(
                            bridgeConnected = false,
                            bridgeStatusLabel = "WS Disconnected (${err.message ?: "closed"})",
                        )
                    }
                }
            }
        }
    }

    private fun applyBridgeSnapshot(snap: dev.netsight.mr.model.TelemetrySnapshot) {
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
        _state.update { current ->
            val mergedEvents = when {
                snap.actionEvent != null -> (listOf(snap.actionEvent) + current.recentEvents).take(16)
                snap.recentEvents.isNotEmpty() -> snap.recentEvents
                else -> current.recentEvents
            }
            val mergedDevices = if (snap.devices.isNotEmpty()) snap.devices else current.devices
            current.copy(
                devices = mergedDevices,
                host = snap.host,
                ramBudget = snap.ramBudget,
                recentEvents = mergedEvents,
            )
        }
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
                    fps = 10,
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

    companion object {
        const val FAST_DWELL_MS = 420L
        const val GEEKERWAN_DWELL_MS = 2000L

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
