package dev.netsight.mr.network

import dev.netsight.mr.model.ActionConfirmResponse
import dev.netsight.mr.model.ActionEvent
import dev.netsight.mr.model.ActionExecuteResult
import dev.netsight.mr.model.DeviceKind
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.DiscoveryScanResult
import dev.netsight.mr.model.HOLD_TO_BREACH_MS
import dev.netsight.mr.model.HealthResponse
import dev.netsight.mr.model.HostTelemetry
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.model.PairClaimResponse
import dev.netsight.mr.model.ProtocolHubSummary
import dev.netsight.mr.model.RamBudget
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.model.SpatialDeviceAnchor
import dev.netsight.mr.model.SpatialDeviceAnchorWire
import dev.netsight.mr.model.TelemetrySnapshot
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.floatOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.longOrNull

/**
 * Tolerant JSON parser for the canonical netdeck-bridge v2 live protocol.
 * Never synthesizes fake telemetry or demo pairing codes when fields are absent.
 */
object NetDeckProtocolParser {
    val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
    }

    fun parseHealth(raw: String): HealthResponse {
        val root = json.parseToJsonElement(raw).jsonObject
        val status = root.str("status") ?: if (root.bool("ok") == false) "error" else "ok"
        return HealthResponse(
            status = status,
            ok = root.bool("ok") ?: (status == "ok" || status == "healthy"),
            service = root.str("service") ?: "netdeck-bridge",
            version = root.str("version") ?: "0.2.0",
            mode = root.str("mode") ?: "live",
            pairRequired = root.bool("pair_required") ?: root.bool("pairing_required") ?: true,
            autoPairAvailable = root.bool("auto_pair_available") ?: false,
            bridgeId = root.str("bridge_id").orEmpty(),
            hostName = root.str("hostname") ?: root.str("host_name").orEmpty(),
            devicesCount = root.int("devices_count") ?: 0,
            liveReadyCount = root.int("live_ready_count") ?: 0,
            pairingRequiredCount = root.int("pairing_required_count") ?: 0,
            wsPath = root.str("ws_path") ?: "/ws/telemetry",
            discoveryPath = root.str("discovery_path") ?: "/api/v1/discovery/scan",
        )
    }

    fun parsePairClaim(raw: String): PairClaimResponse {
        val root = json.parseToJsonElement(raw).jsonObject
        val scopes = (root["scopes"] as? JsonArray)
            ?.mapNotNull { (it as? JsonPrimitive)?.content }
            ?: emptyList()
        return PairClaimResponse(
            token = root.str("token").orEmpty(),
            expiresAt = root.str("expires_at").orEmpty(),
            scopes = scopes,
            sessionId = root.str("session_id") ?: root.str("bridge_id").orEmpty(),
            autoPaired = root.bool("auto_paired") ?: false,
        )
    }

    fun parseDevicesResponse(raw: String): TelemetrySnapshot {
        val root = json.parseToJsonElement(raw).jsonObject
        return parsePayloadObject(
            type = "snapshot",
            seq = 0L,
            timestamp = root.str("timestamp").orEmpty(),
            payload = root,
        )
    }

    fun parseDiscoveryScan(raw: String): DiscoveryScanResult {
        val root = json.parseToJsonElement(raw).jsonObject
        val devicesArr = root["devices"] as? JsonArray
        val devices = devicesArr?.mapNotNull { (it as? JsonObject)?.let(::parseDeviceNode) } ?: emptyList()
        val counts = root["counts"] as? JsonObject
        val liveReady = counts?.int("live_ready")
            ?: devices.count { it.onboardingStatus == OnboardingStatus.LIVE_READY }
        val pairingReq = counts?.int("pairing_required")
            ?: devices.count { it.onboardingStatus == OnboardingStatus.PAIRING_REQUIRED }
        val configured = counts?.int("configured")
            ?: devices.count { it.onboardingStatus == OnboardingStatus.CONFIGURED }
        return DiscoveryScanResult(
            devices = devices,
            scannedAt = root.str("scanned_at") ?: root.str("timestamp").orEmpty(),
            durationMs = root.long("duration_ms") ?: 0L,
            liveReadyCount = liveReady,
            pairingRequiredCount = pairingReq,
            configuredCount = configured,
        )
    }

    fun parseHubsSummary(raw: String): ProtocolHubSummary {
        val root = json.parseToJsonElement(raw).jsonObject
        val ha = root["home_assistant"] as? JsonObject
        val matter = root["matter"] as? JsonObject
        val miio = root["miio_devices"] as? JsonArray
        val onvif = root["onvif_cameras"] as? JsonArray
        val tvs = root["smart_tvs"] as? JsonArray
        val compute = root["compute_hosts"] as? JsonArray
        return ProtocolHubSummary(
            homeAssistantConfigured = ha?.bool("configured") ?: false,
            homeAssistantConnected = ha?.bool("connected") ?: false,
            homeAssistantUrl = ha?.str("url").orEmpty(),
            homeAssistantEntities = ha?.int("entity_count") ?: 0,
            homeAssistantError = ha?.str("error").orEmpty(),
            matterConfigured = matter?.bool("configured") ?: false,
            matterConnected = matter?.bool("connected") ?: false,
            matterWsUrl = matter?.str("ws_url").orEmpty(),
            matterNodes = matter?.int("node_count") ?: 0,
            matterError = matter?.str("error").orEmpty(),
            miioCount = miio?.size ?: 0,
            onvifCount = onvif?.size ?: 0,
            smartTvCount = tvs?.size ?: 0,
            computeCount = compute?.size ?: 0,
        )
    }

    fun parseAnchorsResponse(raw: String): List<SpatialDeviceAnchor> {
        val root = json.parseToJsonElement(raw).jsonObject
        val arr = root["anchors"] as? JsonArray ?: return emptyList()
        return arr.mapNotNull { el ->
            val obj = el as? JsonObject ?: return@mapNotNull null
            val wire = parseAnchorWire(obj) ?: return@mapNotNull null
            SpatialDeviceAnchor(
                deviceId = wire.deviceId,
                kind = DeviceKind.fromWire(wire.kind),
                label = wire.label.ifBlank { wire.deviceId },
                viewportX = wire.viewportX.coerceIn(0.08f, 0.92f),
                viewportY = wire.viewportY.coerceIn(0.14f, 0.86f),
                worldX = wire.worldX,
                worldY = wire.worldY,
                worldZ = wire.worldZ,
                worldAnchorUuid = wire.worldAnchorUuid.takeIf { it.isNotBlank() },
                pinnedByUser = true,
            )
        }
    }

    fun parseTelemetryFrame(raw: String): TelemetrySnapshot {
        val root = json.parseToJsonElement(raw).jsonObject
        val type = root.str("type") ?: "telemetry"
        val seq = root.long("seq") ?: 0L
        val timestamp = root.str("timestamp") ?: root.long("ts_ms")?.toString().orEmpty()
        val payload = (root["payload"] as? JsonObject) ?: root

        if (type == "action_event") {
            val eventObj = (root["payload"] as? JsonObject) ?: (root["event"] as? JsonObject) ?: root
            return TelemetrySnapshot(
                type = type,
                seq = seq,
                timestamp = timestamp,
                actionEvent = parseActionEvent(eventObj),
            )
        }
        if (type == "device_state") {
            val devObj = (payload["device"] as? JsonObject) ?: payload
            return TelemetrySnapshot(
                type = type,
                seq = seq,
                timestamp = timestamp,
                updatedDevice = if (!devObj.str("id").isNullOrBlank()) parseDeviceNode(devObj) else null,
            )
        }
        return parsePayloadObject(type = type, seq = seq, timestamp = timestamp, payload = payload)
    }

    fun parseActionConfirm(raw: String): ActionConfirmResponse {
        val root = json.parseToJsonElement(raw).jsonObject
        return ActionConfirmResponse(
            confirmToken = root.str("confirm_token").orEmpty(),
            expiresAt = root.str("expires_at").orEmpty(),
            deviceId = root.str("device_id").orEmpty(),
            actionId = root.str("action_id").orEmpty(),
            holdMs = root.long("hold_ms") ?: HOLD_TO_BREACH_MS,
        )
    }

    fun parseActionExecute(raw: String, statusCode: Int): ActionExecuteResult {
        val root = json.parseToJsonElement(raw).jsonObject
        val errorObj = root["error"] as? JsonObject
        val ok = root.bool("ok") ?: (statusCode in 200..299)
        val ramObj = (root["ram_budget"] as? JsonObject) ?: (root["ram"] as? JsonObject)
        val deviceObj = root["device"] as? JsonObject
        val errorCode = root.str("error_code")
            ?: errorObj?.str("code")
            ?: root.str("code")
            ?: if (!ok) root.str("error") else null
        val output = root.str("output")
            ?: root.str("message")
            ?: errorObj?.str("message")
            ?: root.str("summary")
            ?: ""
        return ActionExecuteResult(
            ok = ok,
            statusCode = statusCode,
            executionId = root.str("execution_id").orEmpty(),
            deviceId = root.str("device_id").orEmpty(),
            actionId = root.str("action_id").orEmpty(),
            label = root.str("label").orEmpty(),
            tier = root.int("tier") ?: 1,
            ramCost = root.int("ram_cost") ?: root.int("ram_spent") ?: 0,
            ramBudget = ramObj?.let(::parseRamBudget),
            cooldownUntil = root.str("cooldown_until") ?: root.long("cooldown_until_ms")?.toString().orEmpty(),
            retryAfterMs = root.long("retry_after_ms") ?: 0L,
            output = output,
            errorCode = errorCode,
            confirmToken = root.str("confirm_token"),
            holdMs = root.long("hold_ms") ?: HOLD_TO_BREACH_MS,
            updatedDevice = deviceObj?.let(::parseDeviceNode),
            timestamp = root.str("timestamp").orEmpty(),
        )
    }

    private fun parsePayloadObject(
        type: String,
        seq: Long,
        timestamp: String,
        payload: JsonObject,
    ): TelemetrySnapshot {
        val hostObj = payload["host"] as? JsonObject
        val ramObj = (payload["ram_budget"] as? JsonObject) ?: (payload["ram"] as? JsonObject)
        val devicesArr = payload["devices"] as? JsonArray
        val eventsArr = payload["recent_events"] as? JsonArray
        val singleEventObj = payload["event"] as? JsonObject

        return TelemetrySnapshot(
            type = type,
            seq = seq,
            mode = payload.str("mode") ?: "live",
            timestamp = timestamp,
            host = hostObj?.let(::parseHostTelemetry) ?: HostTelemetry(),
            ramBudget = ramObj?.let(::parseRamBudget) ?: RamBudget(),
            devices = devicesArr?.mapNotNull { (it as? JsonObject)?.let(::parseDeviceNode) } ?: emptyList(),
            recentEvents = eventsArr?.mapNotNull { (it as? JsonObject)?.let(::parseActionEvent) } ?: emptyList(),
            actionEvent = singleEventObj?.let(::parseActionEvent),
        )
    }

    private fun parseHostTelemetry(obj: JsonObject): HostTelemetry {
        val gpuAvailable = obj.bool("gpu_available") ?: (obj.flt("gpu_percent") != null)
        val thermalAvailable = obj.bool("thermal_available") ?: (obj.flt("thermal_c") != null)
        return HostTelemetry(
            hasLiveTelemetry = true,
            hostName = obj.str("hostname") ?: obj.str("host_name").orEmpty(),
            model = obj.str("model").orEmpty(),
            os = obj.str("os").orEmpty(),
            cpuPercent = obj.flt("cpu_percent") ?: obj.flt("cpu_pct") ?: 0f,
            loadAvg1m = obj.flt("load_avg_1m"),
            ramPercent = obj.flt("ram_percent") ?: obj.flt("mem_pct") ?: 0f,
            ramUsedGb = obj.flt("ram_used_gb") ?: 0f,
            ramTotalGb = obj.flt("ram_total_gb") ?: 0f,
            gpuPercent = if (gpuAvailable) obj.flt("gpu_percent") ?: obj.flt("gpu_pct") else null,
            gpuAvailable = gpuAvailable,
            thermalC = if (thermalAvailable) obj.flt("thermal_c") ?: obj.flt("temp_c") else null,
            thermalAvailable = thermalAvailable,
            thermalState = obj.str("thermal_state").orEmpty(),
            activeApp = obj.str("active_app").orEmpty(),
            activeTrack = obj.str("active_track").orEmpty(),
            mediaPlaying = obj.bool("media_playing") ?: false,
            volumePercent = obj.int("volume_percent"),
            muted = obj.bool("muted") ?: false,
            displayBrightness = obj.int("display_brightness"),
            uptimeSec = obj.long("uptime_sec") ?: 0L,
        )
    }

    fun parseRamBudget(obj: JsonObject): RamBudget {
        val max = obj.int("max") ?: 12
        val available = obj.flt("available") ?: obj.flt("current") ?: max.toFloat()
        val availableInt = obj.int("available_int") ?: available.toInt()
        return RamBudget(
            available = available.coerceIn(0f, max.toFloat()),
            availableInt = availableInt.coerceIn(0, max),
            max = max,
            rechargePerSec = obj.flt("recharge_per_sec") ?: 1.0f,
            updatedAt = obj.str("updated_at") ?: obj.long("updated_at_ms")?.toString().orEmpty(),
        )
    }

    private fun parseDeviceNode(obj: JsonObject): DeviceNode {
        val id = obj.str("id").orEmpty()
        val actionsArr = obj["actions"] as? JsonArray
        val protocols = (obj["protocols"] as? JsonArray)
            ?.mapNotNull { (it as? JsonPrimitive)?.content }
            ?: emptyList()
        val openPorts = (obj["open_ports"] as? JsonArray)
            ?.mapNotNull { (it as? JsonPrimitive)?.intOrNull }
            ?: emptyList()
        val hasVideo = obj.bool("has_video") ?: false
        val streamUrl = obj.str("stream_url").orEmpty()
        val rtspUrl = obj.str("rtsp_url")?.takeIf { it.isNotBlank() }
        val hlsUrl = obj.str("hls_url")?.takeIf { it.isNotBlank() }
        val whepUrl = obj.str("whep_url")?.takeIf { it.isNotBlank() }
        val snapshotUrl = obj.str("snapshot_url").orEmpty()
        val anchorObj = obj["anchor"] as? JsonObject

        return DeviceNode(
            id = id,
            name = obj.str("name") ?: id,
            kind = obj.str("kind") ?: obj.str("category") ?: "smart_node",
            subtitle = obj.str("subtitle") ?: obj.str("summary").orEmpty(),
            status = obj.str("status") ?: "online",
            onboardingStatusWire = obj.str("onboarding_status")
                ?: if ((obj.str("status") ?: "").equals("pairing_required", ignoreCase = true)) {
                    "PAIRING_REQUIRED"
                } else {
                    "LIVE_READY"
                },
            pairingHint = obj.str("pairing_hint").orEmpty(),
            protocol = obj.str("protocol") ?: protocols.firstOrNull().orEmpty(),
            protocols = protocols,
            host = obj.str("host").orEmpty(),
            ip = obj.str("ip").orEmpty(),
            port = obj.int("port") ?: 0,
            openPorts = openPorts,
            mac = obj.str("mac").orEmpty(),
            vendor = obj.str("vendor") ?: obj.str("manufacturer").orEmpty(),
            model = obj.str("model").orEmpty(),
            manufacturer = obj.str("manufacturer").orEmpty(),
            area = obj.str("area").orEmpty(),
            signalStrength = obj.int("signal_strength") ?: 0,
            latencyMs = obj.int("latency_ms") ?: 0,
            streamUrl = streamUrl,
            rtspUrl = rtspUrl,
            hlsUrl = hlsUrl,
            whepUrl = whepUrl,
            snapshotUrl = snapshotUrl,
            hasVideo = hasVideo || rtspUrl != null || hlsUrl != null || streamUrl.isNotBlank(),
            source = "bridge",
            state = obj.stringMap("state"),
            metrics = obj.stringMap("metrics"),
            actions = actionsArr?.mapNotNull { (it as? JsonObject)?.let(::parseActionSpec) } ?: emptyList(),
            anchor = anchorObj?.let(::parseAnchorWire),
        )
    }

    private fun parseAnchorWire(obj: JsonObject): SpatialDeviceAnchorWire? {
        val deviceId = obj.str("device_id") ?: return null
        return SpatialDeviceAnchorWire(
            deviceId = deviceId,
            worldAnchorUuid = obj.str("world_anchor_uuid").orEmpty(),
            label = obj.str("label").orEmpty(),
            kind = obj.str("kind").orEmpty(),
            worldX = obj.flt("world_x") ?: 0f,
            worldY = obj.flt("world_y") ?: 1.25f,
            worldZ = obj.flt("world_z") ?: -1.65f,
            viewportX = obj.flt("viewport_x") ?: 0.5f,
            viewportY = obj.flt("viewport_y") ?: 0.5f,
        )
    }

    private fun parseActionSpec(obj: JsonObject): SignalActionSpec {
        val tier = obj.int("tier") ?: 1
        val cooldownSec = obj.flt("cooldown_sec")
            ?: obj.long("cooldown_ms")?.let { it / 1000f }
            ?: 4f
        val requiresConfirm = obj.bool("requires_confirm") ?: obj.bool("destructive") ?: (tier >= 3)
        return SignalActionSpec(
            id = obj.str("id").orEmpty(),
            label = obj.str("label") ?: obj.str("id").orEmpty(),
            description = obj.str("description").orEmpty(),
            tier = tier,
            tierLabel = obj.str("tier_label") ?: SignalActionSpec.defaultTierLabel(tier),
            ramCost = obj.int("ram_cost") ?: SignalActionSpec.defaultRamCost(tier),
            cooldownSec = cooldownSec,
            cooldownRemainingMs = obj.long("cooldown_remaining_ms") ?: 0L,
            requiresConfirm = requiresConfirm,
            holdMs = obj.long("hold_ms") ?: if (requiresConfirm) HOLD_TO_BREACH_MS else 0L,
            handler = obj.str("handler") ?: "bridge",
        )
    }

    private fun parseActionEvent(obj: JsonObject): ActionEvent = ActionEvent(
        executionId = obj.str("execution_id").orEmpty(),
        deviceId = obj.str("device_id").orEmpty(),
        actionId = obj.str("action_id").orEmpty(),
        label = obj.str("label") ?: obj.str("action_id").orEmpty(),
        ok = obj.bool("ok") ?: true,
        output = obj.str("output") ?: obj.str("message").orEmpty(),
        tier = obj.int("tier") ?: 1,
        ramCost = obj.int("ram_cost") ?: 0,
        timestamp = obj.str("timestamp").orEmpty(),
    )

    private fun JsonObject.str(key: String): String? =
        (this[key] as? JsonPrimitive)?.takeIf { !it.isString || it.content != "null" }?.content

    private fun JsonObject.bool(key: String): Boolean? =
        (this[key] as? JsonPrimitive)?.booleanOrNull

    private fun JsonObject.int(key: String): Int? =
        (this[key] as? JsonPrimitive)?.intOrNull

    private fun JsonObject.long(key: String): Long? =
        (this[key] as? JsonPrimitive)?.longOrNull

    private fun JsonObject.flt(key: String): Float? =
        (this[key] as? JsonPrimitive)?.floatOrNull

    private fun JsonObject.stringMap(key: String): Map<String, String> {
        val mapObj = this[key] as? JsonObject ?: return emptyMap()
        return mapObj.entries.associate { (k, v) -> k to stringifyElement(v) }
    }

    private fun stringifyElement(el: JsonElement): String = when (el) {
        is JsonPrimitive -> el.content
        else -> el.toString()
    }
}
