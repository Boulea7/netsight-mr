package dev.netsight.mr.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * Dual aesthetic switcher:
 * - CYBER_OPTICS: Calm translucent obsidian Cloud Crystal + high-contrast amber/cyan tactical HUD.
 * - CTOS_MINIMAL: Crisp translucent white/frost Cloud Crystal + high-contrast signal blue HUD.
 */
enum class NetSightThemeMode {
    CYBER_OPTICS,
    CTOS_MINIMAL,
}

enum class ConnectionMode {
    SIM_GRID,
    LIVE_BRIDGE,
}

enum class NavSection {
    OPTICS,
    ANCHORS,
    BRIDGE,
}

enum class InputRaySource {
    SPACE_CONTROLLER,
    EYE_GAZE,
    HEAD_RAY,
    POINTER,
}

enum class DeviceKind(
    val wireKey: String,
    val displayLabel: String,
    val badgeCode: String,
) {
    WORKSTATION("workstation", "Workstation", "WS-01"),
    MEDIA("media", "Media Console", "MD-02"),
    SMART_NODE("smart_node", "Smart Node", "SN-03"),
    CAMERA("camera", "Security Feed", "CAM-04");

    companion object {
        fun fromWire(value: String?): DeviceKind = when (value?.lowercase()) {
            "workstation", "mac", "pc" -> WORKSTATION
            "media", "media_console", "console" -> MEDIA
            "smart_node", "lighting", "iot" -> SMART_NODE
            "camera", "security_feed", "security" -> CAMERA
            else -> SMART_NODE
        }
    }
}

enum class OpticsState {
    SCANNING,
    ACQUIRING,
    LOCKED,
    DECK_OPEN,
    EXECUTING,
    COOLDOWN,
}

enum class OpticsSfxCue {
    LOCK_COMMIT,
    DECK_OPEN,
    ACTION_EXECUTE,
    CONFIRM_ARMED,
    ACTION_REJECTED,
}

@Serializable
data class HealthResponse(
    val status: String = "ok",
    val ok: Boolean = true,
    val service: String = "netdeck-bridge",
    val version: String = "0.1.0",
    val mode: String = "demo",
    @SerialName("pair_required") val pairRequired: Boolean = true,
    @SerialName("demo_pair_code") val demoPairCode: String? = null,
    @SerialName("devices_count") val devicesCount: Int = 0,
    @SerialName("ws_path") val wsPath: String = "/ws/telemetry",
)

@Serializable
data class PairClaimRequest(
    val code: String,
    @SerialName("client_name") val clientName: String = "NetSight-MR-Android",
    val platform: String = "pico-os-6",
)

@Serializable
data class PairClaimResponse(
    val token: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    val scopes: List<String> = emptyList(),
    @SerialName("session_id") val sessionId: String = "",
)

@Serializable
data class RamBudget(
    val available: Float = 12f,
    @SerialName("available_int") val availableInt: Int = 12,
    val max: Int = 12,
    @SerialName("recharge_per_sec") val rechargePerSec: Float = 1.0f,
    @SerialName("updated_at") val updatedAt: String = "",
) {
    val fraction: Float
        get() = if (max <= 0) 0f else (available / max.toFloat()).coerceIn(0f, 1f)
}

@Serializable
data class HostTelemetry(
    @SerialName("cpu_percent") val cpuPercent: Float = 0f,
    @SerialName("ram_percent") val ramPercent: Float = 0f,
    @SerialName("ram_used_gb") val ramUsedGb: Float = 0f,
    @SerialName("ram_total_gb") val ramTotalGb: Float = 32f,
    @SerialName("gpu_percent") val gpuPercent: Float = 0f,
    @SerialName("thermal_c") val thermalC: Float = 42f,
    @SerialName("thermal_state") val thermalState: String = "nominal",
    @SerialName("active_app") val activeApp: String = "Terminal",
    @SerialName("active_track") val activeTrack: String = "Nocturne Telemetry",
    @SerialName("media_playing") val mediaPlaying: Boolean = true,
    @SerialName("display_brightness") val displayBrightness: Int = 78,
    @SerialName("uptime_sec") val uptimeSec: Long = 0L,
)

@Serializable
data class SignalActionSpec(
    val id: String,
    val label: String,
    val description: String = "",
    val tier: Int = 1,
    @SerialName("tier_label") val tierLabel: String = defaultTierLabel(tier),
    @SerialName("ram_cost") val ramCost: Int = defaultRamCost(tier),
    @SerialName("cooldown_sec") val cooldownSec: Float = 4f,
    @SerialName("cooldown_remaining_ms") val cooldownRemainingMs: Long = 0L,
    @SerialName("requires_confirm") val requiresConfirm: Boolean = tier >= 3,
    val handler: String = "sim",
) {
    val isDestructive: Boolean
        get() = requiresConfirm || tier >= 3

    val cooldownDurationMs: Long
        get() = (cooldownSec * 1000f).toLong().coerceAtLeast(500L)

    companion object {
        fun defaultTierLabel(tier: Int): String = when (tier) {
            1 -> "Tier-1 Recon"
            2 -> "Tier-2 Control"
            else -> "Tier-3 System"
        }

        fun defaultRamCost(tier: Int): Int = when (tier) {
            1 -> 2
            2 -> 4
            else -> 6
        }
    }
}

@Serializable
data class DeviceNode(
    val id: String,
    val name: String,
    val kind: String,
    val subtitle: String = "",
    val status: String = "online",
    @SerialName("signal_strength") val signalStrength: Int = 94,
    @SerialName("latency_ms") val latencyMs: Int = 12,
    @SerialName("stream_url") val streamUrl: String = "/stream/$id.mjpeg",
    @SerialName("snapshot_url") val snapshotUrl: String = "/api/v1/devices/$id/snapshot.jpg",
    val state: Map<String, String> = emptyMap(),
    val metrics: Map<String, String> = emptyMap(),
    val actions: List<SignalActionSpec> = emptyList(),
) {
    val deviceKind: DeviceKind
        get() = DeviceKind.fromWire(kind)
}

@Serializable
data class ActionEvent(
    @SerialName("execution_id") val executionId: String = "",
    @SerialName("device_id") val deviceId: String = "",
    @SerialName("action_id") val actionId: String = "",
    val label: String = "",
    val ok: Boolean = true,
    val output: String = "",
    val tier: Int = 1,
    @SerialName("ram_cost") val ramCost: Int = 0,
    val timestamp: String = "",
)

@Serializable
data class ActionConfirmRequest(
    @SerialName("device_id") val deviceId: String,
    @SerialName("action_id") val actionId: String,
)

@Serializable
data class ActionConfirmResponse(
    @SerialName("confirm_token") val confirmToken: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("device_id") val deviceId: String = "",
    @SerialName("action_id") val actionId: String = "",
    @SerialName("hold_ms") val holdMs: Long = 1200L,
)

@Serializable
data class ActionExecuteRequest(
    @SerialName("device_id") val deviceId: String,
    @SerialName("action_id") val actionId: String,
    @SerialName("confirm_token") val confirmToken: String? = null,
    val params: Map<String, String> = emptyMap(),
)

data class ActionExecuteResult(
    val ok: Boolean,
    val statusCode: Int = 200,
    val executionId: String = "",
    val deviceId: String = "",
    val actionId: String = "",
    val label: String = "",
    val tier: Int = 1,
    val ramCost: Int = 0,
    val ramBudget: RamBudget? = null,
    val cooldownUntil: String = "",
    val retryAfterMs: Long = 0L,
    val output: String = "",
    val errorCode: String? = null,
    val confirmToken: String? = null,
    val updatedDevice: DeviceNode? = null,
    val timestamp: String = "",
)

data class TelemetrySnapshot(
    val type: String = "telemetry",
    val seq: Long = 0L,
    val mode: String = "demo",
    val timestamp: String = "",
    val host: HostTelemetry = HostTelemetry(),
    val ramBudget: RamBudget = RamBudget(),
    val devices: List<DeviceNode> = emptyList(),
    val recentEvents: List<ActionEvent> = emptyList(),
    val actionEvent: ActionEvent? = null,
)

/**
 * Spatial placement of a physical device in both normalized MR viewport space (0..1)
 * and real-world 3D coordinates (meters, right-handed PICO OS 6 Stage coordinates).
 */
data class SpatialDeviceAnchor(
    val deviceId: String,
    val kind: DeviceKind,
    val label: String,
    val viewportX: Float,
    val viewportY: Float,
    val worldX: Float,
    val worldY: Float,
    val worldZ: Float,
    val worldAnchorUuid: String? = null,
    val pinnedByUser: Boolean = false,
)

data class PendingConfirmation(
    val deviceId: String,
    val deviceName: String,
    val action: SignalActionSpec,
    val confirmToken: String,
    val holdMs: Long = 1200L,
)

data class DiscoveredBridge(
    val serviceName: String,
    val host: String,
    val port: Int,
) {
    val baseUrl: String
        get() = "http://$host:$port"
}
