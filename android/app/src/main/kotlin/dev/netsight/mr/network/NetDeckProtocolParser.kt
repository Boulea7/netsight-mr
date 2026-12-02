package dev.netsight.mr.network

import dev.netsight.mr.model.ActionConfirmResponse
import dev.netsight.mr.model.ActionEvent
import dev.netsight.mr.model.ActionExecuteResult
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.HealthResponse
import dev.netsight.mr.model.HostTelemetry
import dev.netsight.mr.model.PairClaimResponse
import dev.netsight.mr.model.RamBudget
import dev.netsight.mr.model.SignalActionSpec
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
 * Tolerant JSON parser for the canonical netdeck-bridge v1 protocol (#14).
 * Accepts both canonical snake_case envelope payloads and compact aliases cleanly.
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
        val mode = root.str("mode") ?: if (root.bool("demo_mode") == true) "demo" else "live"
        return HealthResponse(
            status = status,
            ok = root.bool("ok") ?: (status == "ok" || status == "healthy"),
            service = root.str("service") ?: "netdeck-bridge",
            version = root.str("version") ?: "0.1.0",
            mode = mode,
            pairRequired = root.bool("pair_required") ?: root.bool("pairing_required") ?: true,
            demoPairCode = root.str("demo_pair_code"),
            devicesCount = root.int("devices_count") ?: 0,
            wsPath = root.str("ws_path") ?: "/ws/telemetry",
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
        return parsePayloadObject(type = type, seq = seq, timestamp = timestamp, payload = payload)
    }

    fun parseActionConfirm(raw: String): ActionConfirmResponse {
        val root = json.parseToJsonElement(raw).jsonObject
        return ActionConfirmResponse(
            confirmToken = root.str("confirm_token").orEmpty(),
            expiresAt = root.str("expires_at").orEmpty(),
            deviceId = root.str("device_id").orEmpty(),
            actionId = root.str("action_id").orEmpty(),
            holdMs = root.long("hold_ms") ?: 1200L,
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

    private fun parseHostTelemetry(obj: JsonObject): HostTelemetry = HostTelemetry(
        cpuPercent = obj.flt("cpu_percent") ?: obj.flt("cpu_pct") ?: 0f,
        ramPercent = obj.flt("ram_percent") ?: obj.flt("mem_pct") ?: 0f,
        ramUsedGb = obj.flt("ram_used_gb") ?: 0f,
        ramTotalGb = obj.flt("ram_total_gb") ?: 32f,
        gpuPercent = obj.flt("gpu_percent") ?: obj.flt("gpu_pct") ?: 0f,
        thermalC = obj.flt("thermal_c") ?: obj.flt("temp_c") ?: 42f,
        thermalState = obj.str("thermal_state") ?: "nominal",
        activeApp = obj.str("active_app") ?: "Host",
        activeTrack = obj.str("active_track") ?: "",
        mediaPlaying = obj.bool("media_playing") ?: false,
        displayBrightness = obj.int("display_brightness") ?: 75,
        uptimeSec = obj.long("uptime_sec") ?: 0L,
    )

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
        return DeviceNode(
            id = id,
            name = obj.str("name") ?: id,
            kind = obj.str("kind") ?: obj.str("category") ?: "smart_node",
            subtitle = obj.str("subtitle") ?: obj.str("summary").orEmpty(),
            status = obj.str("status") ?: "online",
            signalStrength = obj.int("signal_strength") ?: 90,
            latencyMs = obj.int("latency_ms") ?: 12,
            streamUrl = obj.str("stream_url") ?: "/stream/$id.mjpeg",
            snapshotUrl = obj.str("snapshot_url") ?: "/api/v1/devices/$id/snapshot.jpg",
            state = obj.stringMap("state"),
            metrics = obj.stringMap("metrics"),
            actions = actionsArr?.mapNotNull { (it as? JsonObject)?.let(::parseActionSpec) } ?: emptyList(),
        )
    }

    private fun parseActionSpec(obj: JsonObject): SignalActionSpec {
        val tier = obj.int("tier") ?: 1
        val cooldownSec = obj.flt("cooldown_sec")
            ?: obj.long("cooldown_ms")?.let { it / 1000f }
            ?: 4f
        return SignalActionSpec(
            id = obj.str("id").orEmpty(),
            label = obj.str("label") ?: obj.str("id").orEmpty(),
            description = obj.str("description").orEmpty(),
            tier = tier,
            tierLabel = obj.str("tier_label") ?: SignalActionSpec.defaultTierLabel(tier),
            ramCost = obj.int("ram_cost") ?: SignalActionSpec.defaultRamCost(tier),
            cooldownSec = cooldownSec,
            cooldownRemainingMs = obj.long("cooldown_remaining_ms") ?: 0L,
            requiresConfirm = obj.bool("requires_confirm") ?: obj.bool("destructive") ?: (tier >= 3),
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
