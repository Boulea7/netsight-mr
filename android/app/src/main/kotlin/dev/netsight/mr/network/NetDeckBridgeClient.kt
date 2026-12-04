package dev.netsight.mr.network

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import dev.netsight.mr.model.ActionConfirmRequest
import dev.netsight.mr.model.ActionConfirmResponse
import dev.netsight.mr.model.ActionExecuteRequest
import dev.netsight.mr.model.ActionExecuteResult
import dev.netsight.mr.model.DiscoveryScanResult
import dev.netsight.mr.model.HealthResponse
import dev.netsight.mr.model.PairAutoRequest
import dev.netsight.mr.model.PairClaimRequest
import dev.netsight.mr.model.PairClaimResponse
import dev.netsight.mr.model.ProtocolHubConfigResult
import dev.netsight.mr.model.ProtocolHubKind
import dev.netsight.mr.model.ProtocolHubSummary
import dev.netsight.mr.model.SpatialDeviceAnchor
import dev.netsight.mr.model.TelemetrySnapshot
import java.io.IOException
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener

sealed class BridgeWsEvent {
    data object Connected : BridgeWsEvent()
    data class Frame(val snapshot: TelemetrySnapshot) : BridgeWsEvent()
    data class Reconnecting(val attempt: Int, val nextDelayMs: Long, val reason: String) : BridgeWsEvent()
    data class Unauthorized(val reason: String) : BridgeWsEvent()
}

/**
 * Full netdeck-bridge v2 live client:
 * - Public health probe + strict loopback 1-tap auto-pair (`POST /api/v1/pair/auto`) + LAN 6-digit claim
 * - Authenticated live LAN discovery scan (`POST /api/v1/discovery/scan`)
 * - Stage 2 Protocol Hub management (`GET /api/v1/hubs`, `POST|DELETE /api/v1/hubs/...`)
 * - Stage 3 Spatial Anchor sync (`GET|POST|DELETE /api/v1/anchors`)
 * - Exponential-backoff auto-reconnecting WebSocket telemetry (`/ws/telemetry`)
 * - Authenticated MJPEG frame decoder (`/stream/:deviceId.mjpeg`) fallback alongside Media3 RTSP/HLS
 */
class NetDeckBridgeClient(
    private val httpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(4, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .pingInterval(20, TimeUnit.SECONDS)
        .build(),
) {
    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()

    fun normalizeBaseUrl(raw: String): String {
        val trimmed = raw.trim().removeSuffix("/")
        if (trimmed.isEmpty()) return ""
        return if (trimmed.startsWith("http://") || trimmed.startsWith("https://")) {
            trimmed
        } else {
            "http://$trimmed"
        }
    }

    /**
     * Builds a media URL without putting the pairing token in the query string.
     * Long-lived tokens in URLs leak through logs, history and referrers (T25/M10).
     * Callers authenticate the request with the Authorization: Bearer header.
     * Browser-only endpoints that cannot set headers must use the short-lived
     * one-time ticket contract owned by bridge task T13 instead of `?token=`.
     * The [token] parameter is accepted for call-site compatibility but never
     * embedded in the returned URL.
     */
    fun buildAuthedMediaUrl(baseUrl: String, pathOrUrl: String, token: String?): String {
        val cleanBase = normalizeBaseUrl(baseUrl)
        return if (pathOrUrl.startsWith("http://") || pathOrUrl.startsWith("https://") || pathOrUrl.startsWith("rtsp://")) {
            pathOrUrl
        } else {
            val normalizedPath = if (pathOrUrl.startsWith("/")) pathOrUrl else "/$pathOrUrl"
            "$cleanBase$normalizedPath"
        }
    }

    /**
     * Builds the WebSocket URL without a token query parameter. OkHttp sends the
     * Authorization header on the WS upgrade (see [openSingleWebSocket]); the
     * token must never appear in the URL (T25/M10).
     */
    fun buildWsUrl(baseUrl: String, wsPath: String): String {
        val cleanBase = normalizeBaseUrl(baseUrl)
        val wsBase = when {
            cleanBase.startsWith("https://") -> "wss://${cleanBase.removePrefix("https://")}"
            cleanBase.startsWith("http://") -> "ws://${cleanBase.removePrefix("http://")}"
            else -> "ws://$cleanBase"
        }
        val normalizedPath = if (wsPath.startsWith("/")) wsPath else "/$wsPath"
        return "$wsBase$normalizedPath"
    }

    suspend fun fetchHealth(baseUrl: String): Result<HealthResponse> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/health"
            val req = Request.Builder().url(url).get().build()
            httpClient.newCall(req).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    throw IOException("Health check failed (${resp.code}): $body")
                }
                NetDeckProtocolParser.parseHealth(body)
            }
        }
    }

    suspend fun claimAutoPair(
        baseUrl: String,
        clientName: String = "NetSight-MR-Android",
        hostOnly: Boolean = false,
    ): Result<PairClaimResponse> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/pair/auto"
            val payload = NetDeckProtocolParser.json.encodeToString(
                PairAutoRequest(clientName = clientName, hostOnly = hostOnly),
            )
            val req = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            httpClient.newCall(req).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    throw HostHttpException(resp.code)
                }
                NetDeckProtocolParser.parsePairClaim(body)
            }
        }
    }

    suspend fun claimPairCode(
        baseUrl: String,
        code: String,
        clientName: String = "NetSight-MR-Android",
        hostOnly: Boolean = false,
    ): Result<PairClaimResponse> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/pair/claim"
            val payload = NetDeckProtocolParser.json.encodeToString(
                PairClaimRequest(code = code.trim(), clientName = clientName, hostOnly = hostOnly),
            )
            val req = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            httpClient.newCall(req).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    throw HostHttpException(resp.code)
                }
                NetDeckProtocolParser.parsePairClaim(body)
            }
        }
    }

    suspend fun fetchDevices(baseUrl: String, token: String?): Result<TelemetrySnapshot> =
        withContext(Dispatchers.IO) {
            runCatching {
                val url = "${normalizeBaseUrl(baseUrl)}/api/v1/devices"
                val builder = Request.Builder().url(url).get()
                if (!token.isNullOrBlank()) {
                    builder.header("Authorization", "Bearer $token")
                }
                httpClient.newCall(builder.build()).execute().use { resp ->
                    val body = resp.body?.string().orEmpty()
                    if (!resp.isSuccessful) {
                        throw IOException("Device fetch failed (${resp.code}): $body")
                    }
                    NetDeckProtocolParser.parseDevicesResponse(body)
                }
            }
        }

    suspend fun triggerDiscoveryScan(
        baseUrl: String,
        token: String?,
        timeoutMs: Int = 3500,
    ): Result<DiscoveryScanResult> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/discovery/scan"
            val payload = buildJsonObject {
                put("timeout_ms", timeoutMs)
                put("probe_ports", true)
            }.toString()
            val builder = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
            if (!token.isNullOrBlank()) {
                builder.header("Authorization", "Bearer $token")
            }
            httpClient.newCall(builder.build()).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    throw IOException("Discovery scan failed (${resp.code}): $body")
                }
                NetDeckProtocolParser.parseDiscoveryScan(body)
            }
        }
    }

    suspend fun fetchHubs(baseUrl: String, token: String?): Result<ProtocolHubSummary> =
        withContext(Dispatchers.IO) {
            runCatching {
                val url = "${normalizeBaseUrl(baseUrl)}/api/v1/hubs"
                val builder = Request.Builder().url(url).get()
                if (!token.isNullOrBlank()) {
                    builder.header("Authorization", "Bearer $token")
                }
                httpClient.newCall(builder.build()).execute().use { resp ->
                    val body = resp.body?.string().orEmpty()
                    if (!resp.isSuccessful) {
                        throw IOException("Fetch hubs failed (${resp.code}): $body")
                    }
                    NetDeckProtocolParser.parseHubsSummary(body)
                }
            }
        }

    suspend fun configureProtocolHub(
        baseUrl: String,
        token: String?,
        kind: ProtocolHubKind,
        fields: Map<String, String>,
    ): Result<ProtocolHubConfigResult> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/hubs/${kind.wireId}"
            val payload = buildJsonObject {
                fields.forEach { (k, v) ->
                    val trimmed = v.trim()
                    if (trimmed.isNotEmpty()) {
                        val intVal = if (k == "port") trimmed.toIntOrNull() else null
                        if (intVal != null) {
                            put(k, intVal)
                        } else {
                            put(k, trimmed)
                        }
                    }
                }
            }.toString()

            val builder = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
            if (!token.isNullOrBlank()) {
                builder.header("Authorization", "Bearer $token")
            }
            httpClient.newCall(builder.build()).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                val parsedObj = runCatching {
                    NetDeckProtocolParser.json.parseToJsonElement(body) as? JsonObject
                }.getOrNull()
                val msg = (parsedObj?.get("message") as? JsonPrimitive)?.content
                    ?: (parsedObj?.get("error") as? JsonPrimitive)?.content
                    ?: if (resp.isSuccessful) "Hub configured" else "HTTP ${resp.code}"
                ProtocolHubConfigResult(
                    ok = resp.isSuccessful,
                    kind = kind,
                    message = msg,
                )
            }
        }
    }

    suspend fun fetchAnchors(baseUrl: String, token: String?): Result<List<SpatialDeviceAnchor>> =
        withContext(Dispatchers.IO) {
            runCatching {
                val url = "${normalizeBaseUrl(baseUrl)}/api/v1/anchors"
                val builder = Request.Builder().url(url).get()
                if (!token.isNullOrBlank()) {
                    builder.header("Authorization", "Bearer $token")
                }
                httpClient.newCall(builder.build()).execute().use { resp ->
                    val body = resp.body?.string().orEmpty()
                    if (!resp.isSuccessful) {
                        throw IOException("Fetch anchors failed (${resp.code}): $body")
                    }
                    NetDeckProtocolParser.parseAnchorsResponse(body)
                }
            }
        }

    suspend fun upsertAnchor(
        baseUrl: String,
        token: String?,
        anchor: SpatialDeviceAnchor,
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/anchors"
            val payload = buildJsonObject {
                put("device_id", anchor.deviceId)
                put("world_anchor_uuid", anchor.worldAnchorUuid.orEmpty())
                put("label", anchor.label)
                put("kind", anchor.kind.wireKey)
                put("world_x", anchor.worldX)
                put("world_y", anchor.worldY)
                put("world_z", anchor.worldZ)
                put("viewport_x", anchor.viewportX)
                put("viewport_y", anchor.viewportY)
            }.toString()
            val builder = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
            if (!token.isNullOrBlank()) {
                builder.header("Authorization", "Bearer $token")
            }
            httpClient.newCall(builder.build()).execute().use { resp ->
                if (!resp.isSuccessful) {
                    throw IOException("Anchor sync failed (${resp.code})")
                }
            }
        }
    }

    suspend fun deleteAnchor(baseUrl: String, token: String?, deviceId: String): Result<Unit> =
        withContext(Dispatchers.IO) {
            runCatching {
                val enc = URLEncoder.encode(deviceId, "UTF-8")
                val url = "${normalizeBaseUrl(baseUrl)}/api/v1/anchors/$enc"
                val builder = Request.Builder().url(url).delete()
                if (!token.isNullOrBlank()) {
                    builder.header("Authorization", "Bearer $token")
                }
                httpClient.newCall(builder.build()).execute().use { resp ->
                    if (!resp.isSuccessful && resp.code != 404) {
                        throw IOException("Delete anchor failed (${resp.code})")
                    }
                }
            }
        }

    suspend fun requestActionConfirm(
        baseUrl: String,
        token: String?,
        deviceId: String,
        actionId: String,
    ): Result<ActionConfirmResponse> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/actions/confirm"
            val payload = NetDeckProtocolParser.json.encodeToString(
                ActionConfirmRequest(deviceId = deviceId, actionId = actionId),
            )
            val builder = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
            if (!token.isNullOrBlank()) {
                builder.header("Authorization", "Bearer $token")
            }
            httpClient.newCall(builder.build()).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    throw IOException("Confirm request failed (${resp.code}): $body")
                }
                NetDeckProtocolParser.parseActionConfirm(body)
            }
        }
    }

    suspend fun executeAction(
        baseUrl: String,
        token: String?,
        deviceId: String,
        actionId: String,
        confirmToken: String? = null,
    ): Result<ActionExecuteResult> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/actions/execute"
            val payload = NetDeckProtocolParser.json.encodeToString(
                ActionExecuteRequest(
                    deviceId = deviceId,
                    actionId = actionId,
                    confirmToken = confirmToken,
                ),
            )
            val builder = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
            if (!token.isNullOrBlank()) {
                builder.header("Authorization", "Bearer $token")
            }
            httpClient.newCall(builder.build()).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (body.isBlank()) {
                    ActionExecuteResult(
                        ok = resp.isSuccessful,
                        statusCode = resp.code,
                        deviceId = deviceId,
                        actionId = actionId,
                        output = if (resp.isSuccessful) "Executed" else "HTTP ${resp.code}",
                    )
                } else {
                    NetDeckProtocolParser.parseActionExecute(body, resp.code)
                }
            }
        }
    }

    /**
     * Observes `/ws/telemetry` with automatic exponential backoff reconnect (1s -> 2s -> 4s -> 8s -> 15s cap).
     * Stops retrying immediately on HTTP 401/403 so the controller can re-trigger auto-pair or prompt re-pair.
     */
    fun observeTelemetryWithReconnect(
        baseUrl: String,
        tokenProvider: () -> String?,
        wsPath: String = "/ws/telemetry",
    ): Flow<BridgeWsEvent> = flow {
        var attempt = 0
        while (true) {
            var unauthorized = false
            var lastError = "closed"
            var receivedOpen = false

            openSingleWebSocket(baseUrl, tokenProvider(), wsPath).collect { event ->
                when (event) {
                    is SingleWsSignal.Opened -> {
                        receivedOpen = true
                        attempt = 0
                        emit(BridgeWsEvent.Connected)
                    }

                    is SingleWsSignal.Snapshot -> {
                        attempt = 0
                        emit(BridgeWsEvent.Frame(event.snapshot))
                    }

                    is SingleWsSignal.AuthRejected -> {
                        unauthorized = true
                        lastError = event.reason
                    }

                    is SingleWsSignal.Failed -> {
                        lastError = event.reason
                    }
                }
            }

            if (unauthorized) {
                emit(BridgeWsEvent.Unauthorized(lastError))
                break
            }

            attempt += 1
            val delayMs = computeBackoffMs(attempt)
            emit(
                BridgeWsEvent.Reconnecting(
                    attempt = attempt,
                    nextDelayMs = delayMs,
                    reason = if (receivedOpen) "Connection dropped ($lastError)" else lastError,
                ),
            )
            delay(delayMs)
        }
    }

    private sealed class SingleWsSignal {
        data object Opened : SingleWsSignal()
        data class Snapshot(val snapshot: TelemetrySnapshot) : SingleWsSignal()
        data class AuthRejected(val reason: String) : SingleWsSignal()
        data class Failed(val reason: String) : SingleWsSignal()
    }

    private fun openSingleWebSocket(
        baseUrl: String,
        token: String?,
        wsPath: String,
    ): Flow<SingleWsSignal> = callbackFlow {
        // T25: no long-lived token in the WS URL query; authenticate via Bearer header.
        val url = buildWsUrl(baseUrl, wsPath)
        val reqBuilder = Request.Builder().url(url)
        if (!token.isNullOrBlank()) {
            reqBuilder.header("Authorization", "Bearer $token")
        }

        val socket = httpClient.newWebSocket(
            reqBuilder.build(),
            object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    trySend(SingleWsSignal.Opened)
                    webSocket.send("""{"type":"ping"}""")
                }

                override fun onMessage(webSocket: WebSocket, text: String) {
                    runCatching { NetDeckProtocolParser.parseTelemetryFrame(text) }
                        .onSuccess { snap ->
                            if (snap.type != "pong") {
                                trySend(SingleWsSignal.Snapshot(snap))
                            }
                        }
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    val code = response?.code
                    if (code == 401 || code == 403) {
                        trySend(SingleWsSignal.AuthRejected("HTTP $code unauthorized"))
                    } else {
                        trySend(SingleWsSignal.Failed(t.message ?: "transport_error"))
                    }
                    close()
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    trySend(SingleWsSignal.Failed(reason.ifBlank { "code_$code" }))
                    close()
                }
            },
        )
        awaitClose {
            socket.close(1000, "client_closed")
        }
    }

    /**
     * Streams live MJPEG frames for [streamPath] into decoded Bitmaps (fallback when Media3 RTSP/HLS is absent).
     */
    suspend fun streamMjpegFrames(
        baseUrl: String,
        streamPath: String,
        token: String?,
        fps: Int = 15,
        onBitmap: (Bitmap) -> Unit,
    ) = withContext(Dispatchers.IO) {
        val baseStreamUrl = buildAuthedMediaUrl(baseUrl, streamPath, token)
        val sep = if (baseStreamUrl.contains('?')) '&' else '?'
        val url = "$baseStreamUrl${sep}fps=$fps"
        val reqBuilder = Request.Builder().url(url).get()
        if (!token.isNullOrBlank()) {
            reqBuilder.header("Authorization", "Bearer $token")
        }
        val running = AtomicBoolean(true)
        httpClient.newCall(reqBuilder.build()).execute().use { resp ->
            if (!resp.isSuccessful) {
                throw IOException("MJPEG stream HTTP ${resp.code}")
            }
            val body = resp.body ?: return@use
            val contentType = resp.header("Content-Type")
            MjpegFrameDecoder.readFrames(
                inputStream = body.byteStream(),
                contentType = contentType,
                shouldContinue = { isActive && running.get() },
            ) { jpegBytes ->
                val bmp = BitmapFactory.decodeByteArray(jpegBytes, 0, jpegBytes.size)
                if (bmp != null) {
                    onBitmap(bmp)
                }
            }
        }
    }

    companion object {
        const val DEFAULT_LOOPBACK_URL = "http://127.0.0.1:9477"

        fun computeBackoffMs(attempt: Int): Long {
            val clamped = attempt.coerceIn(1, 5)
            val exp = 1000L shl (clamped - 1)
            return exp.coerceAtMost(15_000L)
        }
    }
}
