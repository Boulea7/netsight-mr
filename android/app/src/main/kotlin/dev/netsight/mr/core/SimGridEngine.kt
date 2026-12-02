package dev.netsight.mr.core

import dev.netsight.mr.model.ActionEvent
import dev.netsight.mr.model.ActionExecuteResult
import dev.netsight.mr.model.DeviceKind
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.HostTelemetry
import dev.netsight.mr.model.RamBudget
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.model.SpatialDeviceAnchor
import kotlin.math.abs
import kotlin.math.sin

data class SimGridSnapshot(
    val devices: List<DeviceNode>,
    val host: HostTelemetry,
    val ramBudget: RamBudget,
    val recentEvents: List<ActionEvent>,
    val terminalLines: List<String>,
    val audioSpectrum: List<Float>,
    val roomPowerHistory: List<Float>,
    val cameraAlertLevel: Float,
)

/**
 * Zero-Backend "SimGrid" MR Demo Engine:
 * Runs 100% locally with 4 canonical interactive physical targets matching the netdeck-bridge contract
 * (`workstation-mac`, `console-deck`, `room-lighting`, `camera-uplink`), procedural animated telemetry,
 * RAM deduction/recharge, cooldowns, and Tier-3 confirmation token verification.
 */
class SimGridEngine(
    private val ramEngine: RamBudgetEngine = RamBudgetEngine(maxRam = 12, rechargePerSec = 1.0f),
) {
    private var simClockMs: Long = 0L
    private var executionCounter: Int = 1

    // Mutable simulated physical device states
    private var workstationDimmed = false
    private var workstationLocked = false
    private var workstationBrightness = 82
    private var mediaPlaying = true
    private var mediaAudioRoute = "Spatial Speakers"
    private var mediaTrackIndex = 0
    private var roomLightsDimmed = false
    private var roomScene = "Studio Focus"
    private var roomAwake = true
    private var cameraPrivacyShutter = false
    private var cameraIsolated = false

    private val trackPlaylist = listOf(
        "Neon Horizon // 118 BPM",
        "Glass Lattice // Synthwave",
        "Optical Signal // Ambient",
        "Vector Drift // Lo-Fi",
    )

    private val terminalFeed = ArrayDeque<String>(
        listOf(
            "[00:01] gradle :app:compileDebugKotlin --parallel",
            "[00:02] agsl.shader.compile(reticle_optics.agsl) OK",
            "[00:03] spatial.sense.worldAnchor.ready(max=1024)",
            "[00:04] netdeck.bridge.mdns(_netsight._tcp) STANDBY",
            "[00:05] telemetry.stream(60Hz) NOMINAL",
        ),
    )

    private val pendingConfirmTokens = mutableMapOf<String, String>()
    private val recentEvents = ArrayDeque<ActionEvent>()

    fun defaultAnchors(): List<SpatialDeviceAnchor> = listOf(
        SpatialDeviceAnchor(
            deviceId = WORKSTATION_ID,
            kind = DeviceKind.WORKSTATION,
            label = "Workstation",
            viewportX = 0.23f,
            viewportY = 0.34f,
            worldX = -0.68f,
            worldY = 1.26f,
            worldZ = -1.65f,
        ),
        SpatialDeviceAnchor(
            deviceId = CONSOLE_ID,
            kind = DeviceKind.MEDIA,
            label = "Media Console",
            viewportX = 0.72f,
            viewportY = 0.30f,
            worldX = 0.64f,
            worldY = 1.30f,
            worldZ = -1.72f,
        ),
        SpatialDeviceAnchor(
            deviceId = SMART_NODE_ID,
            kind = DeviceKind.SMART_NODE,
            label = "Smart Node",
            viewportX = 0.27f,
            viewportY = 0.72f,
            worldX = -0.58f,
            worldY = 0.96f,
            worldZ = -1.55f,
        ),
        SpatialDeviceAnchor(
            deviceId = CAMERA_ID,
            kind = DeviceKind.CAMERA,
            label = "Security Feed",
            viewportX = 0.75f,
            viewportY = 0.70f,
            worldX = 0.72f,
            worldY = 1.62f,
            worldZ = -2.05f,
        ),
    )

    fun tick(deltaMs: Long): SimGridSnapshot {
        val dt = deltaMs.coerceAtLeast(0L)
        simClockMs += dt
        ramEngine.tick(dt, simClockMs)
        if (dt > 0L && (simClockMs / 2400L) != ((simClockMs - dt) / 2400L)) {
            appendTerminalLine(
                if (workstationLocked) {
                    "[LOCK] terminal session shielded · awaiting unlock"
                } else {
                    "[LIVE] frame=${simClockMs / 16} cpu=${currentCpu().toInt()}% ram=${ramEngine.snapshot().availableInt}/12"
                },
            )
        }
        return snapshot()
    }

    fun requestConfirmToken(deviceId: String, actionId: String): String {
        val token = "sim-confirm-$deviceId-$actionId-${simClockMs / 1000L + executionCounter}"
        pendingConfirmTokens["$deviceId:$actionId"] = token
        return token
    }

    fun executeAction(
        deviceId: String,
        actionId: String,
        confirmToken: String? = null,
    ): ActionExecuteResult {
        val device = buildDevices().firstOrNull { it.id == deviceId }
            ?: return ActionExecuteResult(
                ok = false,
                statusCode = 404,
                deviceId = deviceId,
                actionId = actionId,
                errorCode = "device_not_found",
                output = "Target node '$deviceId' unavailable.",
                ramBudget = ramEngine.snapshot(),
            )
        val action = device.actions.firstOrNull { it.id == actionId }
            ?: return ActionExecuteResult(
                ok = false,
                statusCode = 403,
                deviceId = deviceId,
                actionId = actionId,
                errorCode = "action_not_allowlisted",
                output = "Action '$actionId' is not allowlisted on ${device.name}.",
                ramBudget = ramEngine.snapshot(),
            )

        if (action.requiresConfirm) {
            val key = "$deviceId:$actionId"
            val expected = pendingConfirmTokens[key]
            if (confirmToken.isNullOrBlank() || (expected != null && confirmToken != expected)) {
                val fresh = requestConfirmToken(deviceId, actionId)
                return ActionExecuteResult(
                    ok = false,
                    statusCode = 428,
                    deviceId = deviceId,
                    actionId = actionId,
                    label = action.label,
                    tier = action.tier,
                    ramCost = action.ramCost,
                    errorCode = "confirmation_required",
                    confirmToken = fresh,
                    output = "Tier-3 destructive action requires deliberate confirmation.",
                    ramBudget = ramEngine.snapshot(),
                )
            }
            pendingConfirmTokens.remove(key)
        }

        when (
            val spend = ramEngine.trySpend(
                deviceId = deviceId,
                actionId = actionId,
                ramCost = action.ramCost,
                cooldownMs = action.cooldownDurationMs,
                nowMs = simClockMs,
            )
        ) {
            is RamSpendResult.CooldownActive -> {
                return ActionExecuteResult(
                    ok = false,
                    statusCode = 429,
                    deviceId = deviceId,
                    actionId = actionId,
                    label = action.label,
                    tier = action.tier,
                    ramCost = action.ramCost,
                    retryAfterMs = spend.remainingMs,
                    errorCode = "cooldown_active",
                    output = "${action.label} cooling down (${(spend.remainingMs + 999L) / 1000L}s).",
                    ramBudget = ramEngine.snapshot(),
                )
            }

            is RamSpendResult.InsufficientRam -> {
                return ActionExecuteResult(
                    ok = false,
                    statusCode = 429,
                    deviceId = deviceId,
                    actionId = actionId,
                    label = action.label,
                    tier = action.tier,
                    ramCost = action.ramCost,
                    errorCode = "insufficient_ram",
                    output = "Need ${spend.required} RAM (${spend.available}/${ramEngine.maxRam} available).",
                    ramBudget = ramEngine.snapshot(),
                )
            }

            is RamSpendResult.Approved -> {
                val message = applyMutation(deviceId, actionId)
                val execId = "sim-exec-${executionCounter++}"
                val event = ActionEvent(
                    executionId = execId,
                    deviceId = deviceId,
                    actionId = actionId,
                    label = action.label,
                    ok = true,
                    output = message,
                    tier = action.tier,
                    ramCost = action.ramCost,
                    timestamp = "T+${simClockMs / 1000L}s",
                )
                recentEvents.addFirst(event)
                while (recentEvents.size > 16) {
                    recentEvents.removeLast()
                }
                val updated = buildDevices().first { it.id == deviceId }
                return ActionExecuteResult(
                    ok = true,
                    statusCode = 200,
                    executionId = execId,
                    deviceId = deviceId,
                    actionId = actionId,
                    label = action.label,
                    tier = action.tier,
                    ramCost = action.ramCost,
                    ramBudget = spend.budget,
                    output = message,
                    updatedDevice = updated,
                    timestamp = event.timestamp,
                )
            }
        }
    }

    fun snapshot(): SimGridSnapshot {
        val phase = simClockMs / 1000.0
        val spectrum = List(16) { idx ->
            if (!mediaPlaying) {
                0.08f
            } else {
                val wave = 0.5f + 0.45f * sin(phase * (3.1 + idx * 0.42) + idx * 0.7).toFloat()
                wave.coerceIn(0.12f, 0.98f)
            }
        }
        val powerCurve = List(20) { idx ->
            val base = if (!roomAwake) 0.12f else if (roomLightsDimmed) 0.34f else 0.72f
            (base + 0.08f * sin(phase * 1.4 + idx * 0.55).toFloat()).coerceIn(0.08f, 0.96f)
        }
        val host = HostTelemetry(
            cpuPercent = currentCpu(),
            ramPercent = 54f + 6f * sin(phase * 0.35).toFloat(),
            ramUsedGb = 17.4f,
            ramTotalGb = 32f,
            gpuPercent = if (workstationDimmed) 18f else 36f + 8f * abs(sin(phase * 0.8).toFloat()),
            thermalC = if (workstationDimmed) 46f else 53f + 2f * sin(phase * 0.25).toFloat(),
            thermalState = "nominal",
            activeApp = if (workstationLocked) "LockScreen" else "Spatial Studio",
            activeTrack = trackPlaylist[mediaTrackIndex],
            mediaPlaying = mediaPlaying,
            displayBrightness = workstationBrightness,
            uptimeSec = 3600L + simClockMs / 1000L,
        )
        return SimGridSnapshot(
            devices = buildDevices(),
            host = host,
            ramBudget = ramEngine.snapshot(),
            recentEvents = recentEvents.toList(),
            terminalLines = terminalFeed.toList(),
            audioSpectrum = spectrum,
            roomPowerHistory = powerCurve,
            cameraAlertLevel = if (cameraPrivacyShutter || cameraIsolated) 0f else (0.35f + 0.25f * abs(sin(phase * 1.1).toFloat())),
        )
    }

    private fun currentCpu(): Float {
        val phase = simClockMs / 1000.0
        val base = if (workstationLocked) 9f else 31f
        return (base + 11f * abs(sin(phase * 0.65).toFloat())).coerceIn(4f, 95f)
    }

    private fun applyMutation(deviceId: String, actionId: String): String {
        val msg = when (deviceId) {
            WORKSTATION_ID -> when (actionId) {
                "extract-telemetry" -> "Telemetry synced · CPU ${currentCpu().toInt()}%, thermal nominal."
                "snapshot" -> "Captured live display frame buffer (1920x1080)."
                "trigger-dim" -> {
                    workstationDimmed = !workstationDimmed
                    workstationBrightness = if (workstationDimmed) 28 else 82
                    if (workstationDimmed) "Display dimmed to 28% ambient profile." else "Display restored to 82%."
                }
                "lock-terminal" -> {
                    workstationLocked = !workstationLocked
                    if (workstationLocked) "Workstation terminal locked & shielded." else "Workstation terminal resumed."
                }
                else -> "Signal dispatched to Workstation."
            }

            CONSOLE_ID -> when (actionId) {
                "extract-telemetry" -> "Audio bus: 48kHz / 24-bit · ${trackPlaylist[mediaTrackIndex]}."
                "media-toggle" -> {
                    mediaPlaying = !mediaPlaying
                    if (mediaPlaying) "Media playback resumed." else "Media playback paused."
                }
                "route-audio" -> {
                    mediaAudioRoute = if (mediaAudioRoute == "Spatial Speakers") "Headset Direct" else "Spatial Speakers"
                    "Audio output routed to $mediaAudioRoute."
                }
                "next-track" -> {
                    mediaTrackIndex = (mediaTrackIndex + 1) % trackPlaylist.size
                    "Switched track -> ${trackPlaylist[mediaTrackIndex]}."
                }
                else -> "Signal dispatched to Media Console."
            }

            SMART_NODE_ID -> when (actionId) {
                "extract-telemetry" -> "Room node telemetry: 22.4C · 46% RH · Scene $roomScene."
                "trigger-dim" -> {
                    roomLightsDimmed = !roomLightsDimmed
                    roomScene = if (roomLightsDimmed) "Night Optics" else "Studio Focus"
                    if (roomLightsDimmed) "Room scene dimmed -> Night Optics (30%)." else "Room scene restored -> Studio Focus (85%)."
                }
                "wake-node" -> {
                    roomAwake = !roomAwake
                    if (roomAwake) "Smart Node awakened · mesh link active." else "Smart Node entered low-power sleep."
                }
                "isolate-node" -> {
                    roomAwake = false
                    roomLightsDimmed = true
                    roomScene = "Isolated"
                    "Smart Node isolated from automation bus."
                }
                else -> "Signal dispatched to Smart Node."
            }

            CAMERA_ID -> when (actionId) {
                "snapshot" -> "Encrypted optic still archived to local ring buffer."
                "extract-telemetry" -> "Uplink 1080p60 · 11ms latency · sector clear."
                "privacy-shutter" -> {
                    cameraPrivacyShutter = !cameraPrivacyShutter
                    if (cameraPrivacyShutter) "Optical privacy shutter engaged." else "Optical privacy shutter opened."
                }
                "isolate-node" -> {
                    cameraIsolated = !cameraIsolated
                    if (cameraIsolated) "Security Feed isolated from external uplink." else "Security Feed uplink restored."
                }
                else -> "Signal dispatched to Security Feed."
            }

            else -> "Signal dispatched."
        }
        appendTerminalLine("[EXEC] $deviceId/$actionId -> $msg")
        return msg
    }

    private fun appendTerminalLine(line: String) {
        terminalFeed.addLast(line)
        while (terminalFeed.size > 10) {
            terminalFeed.removeFirst()
        }
    }

    private fun actionWithCooldown(
        deviceId: String,
        id: String,
        label: String,
        description: String,
        tier: Int,
        cooldownSec: Float,
        requiresConfirm: Boolean = tier >= 3,
    ): SignalActionSpec = SignalActionSpec(
        id = id,
        label = label,
        description = description,
        tier = tier,
        tierLabel = SignalActionSpec.defaultTierLabel(tier),
        ramCost = SignalActionSpec.defaultRamCost(tier),
        cooldownSec = cooldownSec,
        cooldownRemainingMs = ramEngine.remainingCooldownMs(deviceId, id, simClockMs),
        requiresConfirm = requiresConfirm,
        handler = "simgrid",
    )

    private fun buildDevices(): List<DeviceNode> = listOf(
        DeviceNode(
            id = WORKSTATION_ID,
            name = "Workstation",
            kind = DeviceKind.WORKSTATION.wireKey,
            subtitle = if (workstationLocked) "Terminal Shielded" else "Spatial Studio · Live Build",
            status = when {
                workstationLocked -> "locked"
                workstationDimmed -> "dimmed"
                else -> "online"
            },
            signalStrength = 98,
            latencyMs = 9,
            state = mapOf(
                "brightness" to "$workstationBrightness%",
                "locked" to workstationLocked.toString(),
                "dimmed" to workstationDimmed.toString(),
            ),
            metrics = mapOf(
                "CPU" to "${currentCpu().toInt()}%",
                "BRIGHT" to "$workstationBrightness%",
                "TEMP" to if (workstationDimmed) "46°C" else "53°C",
            ),
            actions = listOf(
                actionWithCooldown(
                    WORKSTATION_ID,
                    "extract-telemetry",
                    "Extract Telemetry",
                    "Pull CPU, thermal, and active window metrics",
                    tier = 1,
                    cooldownSec = 3f,
                ),
                actionWithCooldown(
                    WORKSTATION_ID,
                    "snapshot",
                    "Frame Snapshot",
                    "Grab crisp keyframe from live display feed",
                    tier = 1,
                    cooldownSec = 3f,
                ),
                actionWithCooldown(
                    WORKSTATION_ID,
                    "trigger-dim",
                    if (workstationDimmed) "Restore Display" else "Screen Dim",
                    "Toggle display brightness for MR contrast",
                    tier = 2,
                    cooldownSec = 5f,
                ),
                actionWithCooldown(
                    WORKSTATION_ID,
                    "lock-terminal",
                    if (workstationLocked) "Resume Terminal" else "Lock Terminal",
                    "Shield workstation session (Tier-3 confirm)",
                    tier = 3,
                    cooldownSec = 8f,
                    requiresConfirm = true,
                ),
            ),
        ),
        DeviceNode(
            id = CONSOLE_ID,
            name = "Media Console",
            kind = DeviceKind.MEDIA.wireKey,
            subtitle = trackPlaylist[mediaTrackIndex],
            status = if (mediaPlaying) "online" else "paused",
            signalStrength = 95,
            latencyMs = 12,
            state = mapOf(
                "playing" to mediaPlaying.toString(),
                "route" to mediaAudioRoute,
                "track" to trackPlaylist[mediaTrackIndex],
            ),
            metrics = mapOf(
                "STATE" to if (mediaPlaying) "PLAY" else "PAUSE",
                "BUS" to if (mediaAudioRoute == "Headset Direct") "HMD" else "SPK",
                "SYNC" to "48kHz",
            ),
            actions = listOf(
                actionWithCooldown(
                    CONSOLE_ID,
                    "extract-telemetry",
                    "Inspect Bus",
                    "Read sample rate and active audio path",
                    tier = 1,
                    cooldownSec = 3f,
                ),
                actionWithCooldown(
                    CONSOLE_ID,
                    "media-toggle",
                    if (mediaPlaying) "Pause Media" else "Play Media",
                    "Toggle transport playback on console",
                    tier = 2,
                    cooldownSec = 3f,
                ),
                actionWithCooldown(
                    CONSOLE_ID,
                    "route-audio",
                    "Route Audio",
                    "Switch output between Headset and Speakers",
                    tier = 2,
                    cooldownSec = 5f,
                ),
                actionWithCooldown(
                    CONSOLE_ID,
                    "next-track",
                    "Next Track",
                    "Advance cue on Media Console deck",
                    tier = 1,
                    cooldownSec = 2f,
                ),
            ),
        ),
        DeviceNode(
            id = SMART_NODE_ID,
            name = "Smart Node",
            kind = DeviceKind.SMART_NODE.wireKey,
            subtitle = "Ambient Hub · $roomScene",
            status = when {
                !roomAwake -> "standby"
                roomLightsDimmed -> "dimmed"
                else -> "online"
            },
            signalStrength = 92,
            latencyMs = 15,
            state = mapOf(
                "awake" to roomAwake.toString(),
                "scene" to roomScene,
                "dimmed" to roomLightsDimmed.toString(),
            ),
            metrics = mapOf(
                "SCENE" to roomScene.substringBefore(" "),
                "LOAD" to if (!roomAwake) "14W" else if (roomLightsDimmed) "42W" else "118W",
                "TEMP" to "22.4°C",
            ),
            actions = listOf(
                actionWithCooldown(
                    SMART_NODE_ID,
                    "extract-telemetry",
                    "Room Telemetry",
                    "Sample ambient temperature and power draw",
                    tier = 1,
                    cooldownSec = 3f,
                ),
                actionWithCooldown(
                    SMART_NODE_ID,
                    "trigger-dim",
                    if (roomLightsDimmed) "Studio Lights" else "Dim Room",
                    "Toggle ambient lighting level for passthrough",
                    tier = 2,
                    cooldownSec = 4f,
                ),
                actionWithCooldown(
                    SMART_NODE_ID,
                    "wake-node",
                    if (roomAwake) "Sleep Node" else "Wake Node",
                    "Wake or park the room automation controller",
                    tier = 2,
                    cooldownSec = 5f,
                ),
                actionWithCooldown(
                    SMART_NODE_ID,
                    "isolate-node",
                    "Isolate Node",
                    "Disconnect node from automation mesh (Tier-3)",
                    tier = 3,
                    cooldownSec = 9f,
                    requiresConfirm = true,
                ),
            ),
        ),
        DeviceNode(
            id = CAMERA_ID,
            name = "Security Feed",
            kind = DeviceKind.CAMERA.wireKey,
            subtitle = when {
                cameraIsolated -> "Uplink Isolated"
                cameraPrivacyShutter -> "Privacy Shutter Closed"
                else -> "1080p60 Optic Relay"
            },
            status = when {
                cameraIsolated -> "isolated"
                cameraPrivacyShutter -> "shielded"
                else -> "online"
            },
            signalStrength = 90,
            latencyMs = 11,
            state = mapOf(
                "shutter" to cameraPrivacyShutter.toString(),
                "isolated" to cameraIsolated.toString(),
            ),
            metrics = mapOf(
                "FEED" to if (cameraPrivacyShutter) "SHUT" else "60FPS",
                "LINK" to if (cameraIsolated) "OFF" else "ENC",
                "RTT" to "11ms",
            ),
            actions = listOf(
                actionWithCooldown(
                    CAMERA_ID,
                    "snapshot",
                    "Optic Snapshot",
                    "Store signed diagnostic frame",
                    tier = 1,
                    cooldownSec = 3f,
                ),
                actionWithCooldown(
                    CAMERA_ID,
                    "extract-telemetry",
                    "Uplink Status",
                    "Inspect bitrate, FPS, and shutter health",
                    tier = 1,
                    cooldownSec = 3f,
                ),
                actionWithCooldown(
                    CAMERA_ID,
                    "privacy-shutter",
                    if (cameraPrivacyShutter) "Open Shutter" else "Privacy Shutter",
                    "Toggle optical privacy blind",
                    tier = 2,
                    cooldownSec = 5f,
                ),
                actionWithCooldown(
                    CAMERA_ID,
                    "isolate-node",
                    if (cameraIsolated) "Restore Uplink" else "Isolate Feed",
                    "Cut external stream relay immediately (Tier-3)",
                    tier = 3,
                    cooldownSec = 9f,
                    requiresConfirm = true,
                ),
            ),
        ),
    )

    companion object {
        const val WORKSTATION_ID = "workstation-mac"
        const val CONSOLE_ID = "console-deck"
        const val SMART_NODE_ID = "room-lighting"
        const val CAMERA_ID = "camera-uplink"
    }
}
