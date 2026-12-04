package dev.netsight.mr.model

import java.net.URLEncoder
import java.util.Locale
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * Theme identifier vocabulary for the NetSight visual language. The legacy HUD stack that
 * consumed this switcher was removed on the iterate branch (T07 route B); the read-only
 * ComputerPanel uses its own panel tokens in ui/PanelTokens.kt. The ids stay aligned with the
 * Web `AestheticTheme` union in web/src/protocol/types.ts:
 * - CYBER_OPTICS / 'cyber-optics': the original Cyber Optics (赛博光学) dark glass theme.
 * - METRO_FROST / 'metro-frost': the original Metro Frost (都市霜白) white/cyan theme,
 *   renamed from the former third-party-derived frost identifier under the T08 IP rename
 *   (candidate names are pending user confirmation; see the board repo IP_RENAME_MAP.md).
 */
enum class NetSightThemeMode {
    CYBER_OPTICS,
    METRO_FROST,
}

enum class AppLanguage {
    ZH_CN,
    EN_US,
}

enum class BridgeLinkState {
    RADAR_STANDBY,
    PROBING,
    PAIRING_REQUIRED,
    CONNECTING,
    LIVE_CONNECTED,
    RECONNECTING,
    UNREACHABLE,
}

enum class OnboardingStage(val index: Int) {
    STAGE_0_RADAR(0),
    STAGE_1_BRIDGE(1),
    STAGE_2_PROTOCOLS(2),
    STAGE_3_PIN_REALITY(3),
}

enum class OnboardingStatus {
    LIVE_READY,
    PAIRING_REQUIRED,
    CONFIGURED;

    companion object {
        fun fromWire(value: String?): OnboardingStatus = when (value?.uppercase()?.trim()) {
            "LIVE_READY", "READY", "ONLINE" -> LIVE_READY
            "CONFIGURED", "PAIRED" -> CONFIGURED
            "PAIRING_REQUIRED", "NEEDS_PAIRING", "AUTH_REQUIRED", "UNCONFIGURED" -> PAIRING_REQUIRED
            else -> PAIRING_REQUIRED
        }
    }
}

enum class NavSection {
    OPTICS,
    WIZARD,
    ANCHORS,
}

enum class InputRaySource {
    SPACE_CONTROLLER,
    EYE_GAZE,
    HEAD_RAY,
    POINTER,
}

enum class DeviceKind(
    val wireKey: String,
    val displayLabelEn: String,
    val displayLabelZh: String,
    val badgeCode: String,
) {
    WORKSTATION("workstation", "Workstation", "工作站", "WS"),
    TV_DISPLAY("tv", "Display / TV", "电视与屏幕", "TV"),
    MEDIA("media", "Media & Audio", "影音扬声器", "AUD"),
    SMART_NODE("smart_node", "Smart Home", "智能家居", "IOT"),
    CAMERA("camera", "CCTV / Camera", "监控摄像头", "CAM"),
    COMPUTE("compute", "Compute / SSH", "算力节点", "SSH"),
    GAZEDROP_PEER("gazedrop_peer", "GazeDrop Peer", "Agent 胶囊节点", "GZD");

    fun displayLabel(lang: AppLanguage): String =
        if (lang == AppLanguage.ZH_CN) displayLabelZh else displayLabelEn

    companion object {
        fun fromWire(value: String?): DeviceKind = when (value?.lowercase()?.trim()) {
            "workstation", "mac", "pc", "host", "desktop", "laptop" -> WORKSTATION
            "display", "tv", "smart_tv", "monitor", "webos", "tizen", "airplay_tv" -> TV_DISPLAY
            "media", "media_console", "console", "speaker", "soundbar", "chromecast", "airplay" -> MEDIA
            "smart_node", "lighting", "light", "iot", "switch", "climate", "lock", "matter", "miio", "homeassistant", "hub" -> SMART_NODE
            "camera", "security_feed", "security", "cctv", "onvif", "rtsp" -> CAMERA
            "compute", "ssh", "adb", "server", "docker", "wol" -> COMPUTE
            "gazedrop", "gazedrop_peer", "peer" -> GAZEDROP_PEER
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

enum class VideoPlaybackBackend {
    MEDIA3_RTSP,
    MEDIA3_HLS,
    MJPEG_FALLBACK,
    DIAGNOSTIC_IDLE,
}

enum class ProtocolHubKind(val wireId: String) {
    HOME_ASSISTANT("home-assistant"),
    MATTER("matter"),
    MI_HOME("miio"),
    ONVIF_CAMERA("onvif"),
    SMART_TV("tv"),
    COMPUTE("compute"),
}

@Serializable
data class HealthResponse(
    val status: String = "ok",
    val ok: Boolean = true,
    val service: String = "netdeck-bridge",
    val version: String = "0.2.0",
    val mode: String = "live",
    @SerialName("pair_required") val pairRequired: Boolean = true,
    @SerialName("auto_pair_available") val autoPairAvailable: Boolean = false,
    @SerialName("bridge_id") val bridgeId: String = "",
    @SerialName("hostname") val hostName: String = "",
    @SerialName("devices_count") val devicesCount: Int = 0,
    @SerialName("live_ready_count") val liveReadyCount: Int = 0,
    @SerialName("pairing_required_count") val pairingRequiredCount: Int = 0,
    @SerialName("ws_path") val wsPath: String = "/ws/telemetry",
    @SerialName("discovery_path") val discoveryPath: String = "/api/v1/discovery/scan",
)

@Serializable
data class PairClaimRequest(
    val code: String = "",
    @SerialName("client_name") val clientName: String = "NetSight-MR-Android",
    val platform: String = "pico-os-6",
    @SerialName("host_only") val hostOnly: Boolean = false,
)

@Serializable
data class PairAutoRequest(
    @SerialName("client_name") val clientName: String = "NetSight-MR-Android",
    val platform: String = "pico-os-6",
    @SerialName("host_only") val hostOnly: Boolean = false,
)

@Serializable
data class PairClaimResponse(
    val token: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    val scopes: List<String> = emptyList(),
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("auto_paired") val autoPaired: Boolean = false,
)

/**
 * Verdict for the scopes returned by a pairing claim.
 *
 * - [HostRead]: the companion explicitly grants the read-only `host:read` scope the panel needs.
 * - [LegacyWide]: the response carries no scopes (older companion); the session is accepted and
 *   recorded as a legacy wide grant instead of being silently treated as a scoped token.
 * - [MissingHostRead]: scopes are present but do not include `host:read`; the panel must not store
 *   the session and must show the version/permission mismatch state.
 */
enum class PairScopeStatus { HostRead, LegacyWide, MissingHostRead }

object PairScopePolicy {
    const val HOST_READ_SCOPE = "host:read"

    fun classify(scopes: List<String>): PairScopeStatus = when {
        scopes.isEmpty() -> PairScopeStatus.LegacyWide
        scopes.contains(HOST_READ_SCOPE) -> PairScopeStatus.HostRead
        else -> PairScopeStatus.MissingHostRead
    }

    fun hasHostRead(scopes: List<String>): Boolean = scopes.contains(HOST_READ_SCOPE)
}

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
    @SerialName("has_live_telemetry") val hasLiveTelemetry: Boolean = false,
    @SerialName("hostname") val hostName: String = "",
    val model: String = "",
    val os: String = "",
    @SerialName("cpu_percent") val cpuPercent: Float = 0f,
    @SerialName("load_avg_1m") val loadAvg1m: Float? = null,
    @SerialName("ram_percent") val ramPercent: Float = 0f,
    @SerialName("ram_used_gb") val ramUsedGb: Float = 0f,
    @SerialName("ram_total_gb") val ramTotalGb: Float = 0f,
    @SerialName("gpu_percent") val gpuPercent: Float? = null,
    @SerialName("gpu_available") val gpuAvailable: Boolean = false,
    @SerialName("thermal_c") val thermalC: Float? = null,
    @SerialName("thermal_available") val thermalAvailable: Boolean = false,
    @SerialName("thermal_state") val thermalState: String = "",
    @SerialName("active_app") val activeApp: String = "",
    @SerialName("active_track") val activeTrack: String = "",
    @SerialName("media_playing") val mediaPlaying: Boolean = false,
    @SerialName("volume_percent") val volumePercent: Int? = null,
    val muted: Boolean = false,
    @SerialName("display_brightness") val displayBrightness: Int? = null,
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
    @SerialName("hold_ms") val holdMs: Long = if (tier >= 3) HOLD_TO_BREACH_MS else 0L,
    val handler: String = "bridge",
) {
    val isDestructive: Boolean
        get() = requiresConfirm || tier >= 3

    val effectiveHoldMs: Long
        get() = if (holdMs > 0L) holdMs else HOLD_TO_BREACH_MS

    val cooldownDurationMs: Long
        get() = (cooldownSec * 1000f).toLong().coerceAtLeast(500L)

    companion object {
        fun defaultTierLabel(tier: Int): String = when (tier) {
            1 -> "Tier-1 Recon"
            2 -> "Tier-2 Control"
            else -> "Tier-3 Breach"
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
    @SerialName("onboarding_status") val onboardingStatusWire: String = "LIVE_READY",
    @SerialName("pairing_hint") val pairingHint: String = "",
    val protocol: String = "",
    val protocols: List<String> = emptyList(),
    val host: String = "",
    val ip: String = "",
    val port: Int = 0,
    @SerialName("open_ports") val openPorts: List<Int> = emptyList(),
    val mac: String = "",
    val vendor: String = "",
    val model: String = "",
    val manufacturer: String = "",
    val area: String = "",
    @SerialName("signal_strength") val signalStrength: Int = 0,
    @SerialName("latency_ms") val latencyMs: Int = 0,
    @SerialName("stream_url") val streamUrl: String = "",
    @SerialName("rtsp_url") val rtspUrl: String? = null,
    @SerialName("hls_url") val hlsUrl: String? = null,
    @SerialName("whep_url") val whepUrl: String? = null,
    @SerialName("snapshot_url") val snapshotUrl: String = "",
    @SerialName("has_video") val hasVideo: Boolean = false,
    val source: String = "bridge",
    val state: Map<String, String> = emptyMap(),
    val metrics: Map<String, String> = emptyMap(),
    val actions: List<SignalActionSpec> = emptyList(),
    val anchor: SpatialDeviceAnchorWire? = null,
) {
    val deviceKind: DeviceKind
        get() = DeviceKind.fromWire(kind)

    val onboardingStatus: OnboardingStatus
        get() = OnboardingStatus.fromWire(onboardingStatusWire)

    val effectiveHost: String
        get() = ip.ifBlank { host }

    val supportsVideoFeed: Boolean
        get() = hasVideo ||
            !rtspUrl.isNullOrBlank() ||
            !hlsUrl.isNullOrBlank() ||
            streamUrl.isNotBlank()

    /**
     * Enables seamless Cyber Optics handoff from a scanned workstation/Mac/headset/GazeDrop peer
     * straight into GazeDrop XR (`gazedrop://beam?...`).
     */
    val canHandOffToGazeDrop: Boolean
        get() = effectiveHost.isNotBlank() && (
            deviceKind == DeviceKind.WORKSTATION ||
                deviceKind == DeviceKind.COMPUTE ||
                deviceKind == DeviceKind.GAZEDROP_PEER ||
                protocol.equals("gazedrop", ignoreCase = true) ||
                protocol.equals("macos", ignoreCase = true) ||
                protocol.equals("ssh", ignoreCase = true) ||
                protocol.equals("adb", ignoreCase = true)
            )

    fun buildGazeDropDeepLink(): String {
        val encPeer = URLEncoder.encode(id, "UTF-8")
        val encHost = URLEncoder.encode(effectiveHost, "UTF-8")
        val encName = URLEncoder.encode(name, "UTF-8")
        val encKind = URLEncoder.encode(deviceKind.wireKey, "UTF-8")
        val portPart = if (port > 0) "&port=$port" else ""
        return "gazedrop://beam?peer=$encPeer&host=$encHost&name=$encName&kind=$encKind$portPart"
    }

    /**
     * Formats live hardware/telemetry metrics into concise human-readable HUD chips
     * (e.g. "CPU 77% · RAM 54%") without ever exposing raw snake_case wire keys.
     */
    fun formatMetricSubline(): String {
        val parts = mutableListOf<String>()

        fun numericOf(vararg keys: String): Float? {
            for (k in keys) {
                val raw = metrics[k]?.trim()?.removeSuffix("%")?.removeSuffix("°C")?.removeSuffix("ms")
                val parsed = raw?.toFloatOrNull()
                if (parsed != null && parsed.isFinite()) return parsed
            }
            return null
        }

        numericOf("cpu_percent", "cpu_pct", "cpu")?.let {
            parts.add("CPU ${it.toInt().coerceIn(0, 100)}%")
        }
        numericOf("gpu_percent", "gpu_pct", "gpu")?.let {
            parts.add("GPU ${it.toInt().coerceIn(0, 100)}%")
        }
        val ramPct = numericOf("ram_percent", "mem_percent", "memory_percent")
        if (ramPct != null) {
            parts.add("RAM ${ramPct.toInt().coerceIn(0, 100)}%")
        } else {
            numericOf("ram_used_gb")?.let {
                parts.add("RAM ${"%.1f".format(Locale.US, it)}GB")
            }
        }
        numericOf("thermal_c", "temp_c", "temperature")?.let {
            parts.add("${it.toInt()}°C")
        }
        numericOf("battery_percent", "battery")?.let {
            parts.add("BAT ${it.toInt().coerceIn(0, 100)}%")
        }
        numericOf("volume_percent", "volume")?.let {
            parts.add("VOL ${it.toInt().coerceIn(0, 100)}%")
        }
        numericOf("brightness")?.let {
            parts.add("BRI ${it.toInt().coerceIn(0, 100)}%")
        }
        numericOf("latency_ms")?.let {
            parts.add("${it.toInt().coerceAtLeast(1)}ms")
        }

        if (parts.isNotEmpty()) {
            return parts.take(2).joinToString(" · ")
        }

        val proto = protocol.uppercase(Locale.US).takeIf { it.isNotBlank() }
        val detail = metrics["agents"]?.takeIf { it.isNotBlank() }
            ?: effectiveHost.takeIf { it.isNotBlank() }
            ?: model.takeIf { it.isNotBlank() }
            ?: vendor.takeIf { it.isNotBlank() }
        return listOfNotNull(proto, detail).joinToString(" · ")
    }
}

@Serializable
data class SpatialDeviceAnchorWire(
    @SerialName("device_id") val deviceId: String = "",
    @SerialName("world_anchor_uuid") val worldAnchorUuid: String = "",
    val label: String = "",
    val kind: String = "",
    @SerialName("world_x") val worldX: Float = 0f,
    @SerialName("world_y") val worldY: Float = 1.25f,
    @SerialName("world_z") val worldZ: Float = -1.65f,
    @SerialName("viewport_x") val viewportX: Float = 0.5f,
    @SerialName("viewport_y") val viewportY: Float = 0.5f,
)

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
    @SerialName("hold_ms") val holdMs: Long = HOLD_TO_BREACH_MS,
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
    val holdMs: Long = HOLD_TO_BREACH_MS,
    val updatedDevice: DeviceNode? = null,
    val timestamp: String = "",
)

data class TelemetrySnapshot(
    val type: String = "telemetry",
    val seq: Long = 0L,
    val mode: String = "live",
    val timestamp: String = "",
    val host: HostTelemetry = HostTelemetry(),
    val ramBudget: RamBudget = RamBudget(),
    val devices: List<DeviceNode> = emptyList(),
    val recentEvents: List<ActionEvent> = emptyList(),
    val actionEvent: ActionEvent? = null,
    val updatedDevice: DeviceNode? = null,
)

data class DiscoveryScanResult(
    val devices: List<DeviceNode> = emptyList(),
    val scannedAt: String = "",
    val durationMs: Long = 0L,
    val liveReadyCount: Int = 0,
    val pairingRequiredCount: Int = 0,
    val configuredCount: Int = 0,
)

data class ProtocolHubSummary(
    val homeAssistantConfigured: Boolean = false,
    val homeAssistantConnected: Boolean = false,
    val homeAssistantUrl: String = "",
    val homeAssistantEntities: Int = 0,
    val homeAssistantError: String = "",
    val matterConfigured: Boolean = false,
    val matterConnected: Boolean = false,
    val matterWsUrl: String = "",
    val matterNodes: Int = 0,
    val matterError: String = "",
    val miioCount: Int = 0,
    val onvifCount: Int = 0,
    val smartTvCount: Int = 0,
    val computeCount: Int = 0,
)

data class ProtocolHubConfigResult(
    val ok: Boolean,
    val kind: ProtocolHubKind,
    val message: String,
)

/**
 * Spatial placement of a physical device in normalized MR viewport space (0..1)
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
    val holdMs: Long = HOLD_TO_BREACH_MS,
    val holdProgress: Float = 0f,
    val holdActive: Boolean = false,
    val holdSource: String = "",
)

data class DiscoveredBridge(
    val serviceName: String,
    val host: String,
    val port: Int,
    val isLoopback: Boolean = false,
    val autoPairAvailable: Boolean = false,
    val version: String = "",
    val devicesCount: Int = 0,
) {
    val baseUrl: String
        get() = "http://$host:$port"
}

const val HOLD_TO_BREACH_MS = 1500L
