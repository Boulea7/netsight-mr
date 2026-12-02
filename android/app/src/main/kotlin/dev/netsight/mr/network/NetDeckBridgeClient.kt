package dev.netsight.mr.network

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import dev.netsight.mr.model.ActionConfirmRequest
import dev.netsight.mr.model.ActionConfirmResponse
import dev.netsight.mr.model.ActionExecuteRequest
import dev.netsight.mr.model.ActionExecuteResult
import dev.netsight.mr.model.DiscoveredBridge
import dev.netsight.mr.model.HealthResponse
import dev.netsight.mr.model.PairClaimRequest
import dev.netsight.mr.model.PairClaimResponse
import dev.netsight.mr.model.TelemetrySnapshot
import java.io.IOException
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener

/**
 * Full netdeck-bridge client:
 * - mDNS discovery (`_netsight._tcp.`) via Android NsdManager
 * - Health & 6-digit pairing claim (`POST /api/v1/pair/claim`)
 * - Authenticated REST device list + Tier-3 confirmation + action execution
 * - Real-time telemetry WebSocket (`WS /ws/telemetry?token=...`)
 * - Streaming MJPEG frame decoder (`GET /stream/:deviceId.mjpeg?fps=10&token=...`)
 */
class NetDeckBridgeClient(
    private val httpClient: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(6, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.MILLISECONDS) // Required for long-lived WS and MJPEG streams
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

    suspend fun claimPairCode(
        baseUrl: String,
        code: String,
        clientName: String = "NetSight-MR-Android",
    ): Result<PairClaimResponse> = withContext(Dispatchers.IO) {
        runCatching {
            val url = "${normalizeBaseUrl(baseUrl)}/api/v1/pair/claim"
            val payload = NetDeckProtocolParser.json.encodeToString(
                PairClaimRequest(code = code.trim(), clientName = clientName),
            )
            val req = Request.Builder()
                .url(url)
                .post(payload.toRequestBody(jsonMediaType))
                .build()
            httpClient.newCall(req).execute().use { resp ->
                val body = resp.body?.string().orEmpty()
                if (!resp.isSuccessful) {
                    throw IOException("Pairing rejected (${resp.code}): $body")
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

    fun observeTelemetry(
        baseUrl: String,
        token: String?,
        wsPath: String = "/ws/telemetry",
    ): Flow<Result<TelemetrySnapshot>> = callbackFlow {
        val cleanBase = normalizeBaseUrl(baseUrl)
        val wsBase = when {
            cleanBase.startsWith("https://") -> "wss://${cleanBase.removePrefix("https://")}"
            cleanBase.startsWith("http://") -> "ws://${cleanBase.removePrefix("http://")}"
            else -> "ws://$cleanBase"
        }
        val query = if (!token.isNullOrBlank()) {
            "?token=${URLEncoder.encode(token, "UTF-8")}"
        } else {
            ""
        }
        val reqBuilder = Request.Builder().url("$wsBase$wsPath$query")
        if (!token.isNullOrBlank()) {
            reqBuilder.header("Authorization", "Bearer $token")
        }

        val socket = httpClient.newWebSocket(
            reqBuilder.build(),
            object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    webSocket.send("""{"type":"ping"}""")
                }

                override fun onMessage(webSocket: WebSocket, text: String) {
                    val parsed = runCatching { NetDeckProtocolParser.parseTelemetryFrame(text) }
                    parsed.onSuccess { snap ->
                        if (snap.type != "pong") {
                            trySend(Result.success(snap))
                        }
                    }.onFailure { err ->
                        trySend(Result.failure(err))
                    }
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    trySend(Result.failure(t))
                    close()
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    close()
                }
            },
        )
        awaitClose {
            socket.close(1000, "client_closed")
        }
    }

    /**
     * Streams live MJPEG frames for [streamPath] (e.g. `/stream/workstation-mac.mjpeg`) into decoded Bitmaps.
     */
    suspend fun streamMjpegFrames(
        baseUrl: String,
        streamPath: String,
        token: String?,
        fps: Int = 10,
        onBitmap: (Bitmap) -> Unit,
    ) = withContext(Dispatchers.IO) {
        val cleanBase = normalizeBaseUrl(baseUrl)
        val separator = if (streamPath.contains('?')) '&' else '?'
        val tokenPart = if (!token.isNullOrBlank()) {
            "&token=${URLEncoder.encode(token, "UTF-8")}"
        } else {
            ""
        }
        val url = "$cleanBase$streamPath${separator}fps=$fps$tokenPart"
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

    /**
     * Discovers local `netdeck-bridge` instances advertising `_netsight._tcp.` on LAN via mDNS.
     */
    fun discoverBridges(context: Context): Flow<DiscoveredBridge> = callbackFlow {
        val nsdManager = context.applicationContext.getSystemService(Context.NSD_SERVICE) as? NsdManager
        if (nsdManager == null) {
            close()
            return@callbackFlow
        }

        val listener = object : NsdManager.DiscoveryListener {
            override fun onDiscoveryStarted(regType: String) = Unit
            override fun onDiscoveryStopped(serviceType: String) = Unit
            override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
                close()
            }

            override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) = Unit
            override fun onServiceLost(serviceInfo: NsdServiceInfo) = Unit

            @Suppress("DEPRECATION")
            override fun onServiceFound(serviceInfo: NsdServiceInfo) {
                if (!serviceInfo.serviceType.contains("_netsight._tcp")) return
                runCatching {
                    nsdManager.resolveService(
                        serviceInfo,
                        object : NsdManager.ResolveListener {
                            override fun onResolveFailed(info: NsdServiceInfo, errorCode: Int) = Unit
                            override fun onServiceResolved(info: NsdServiceInfo) {
                                val host = info.host?.hostAddress ?: return
                                if (info.port > 0) {
                                    trySend(
                                        DiscoveredBridge(
                                            serviceName = info.serviceName,
                                            host = host,
                                            port = info.port,
                                        ),
                                    )
                                }
                            }
                        },
                    )
                }
            }
        }

        val started = runCatching {
            nsdManager.discoverServices(MDNS_SERVICE_TYPE, NsdManager.PROTOCOL_DNS_SD, listener)
        }.isSuccess

        awaitClose {
            if (started) {
                runCatching { nsdManager.stopServiceDiscovery(listener) }
            }
        }
    }

    companion object {
        const val MDNS_SERVICE_TYPE = "_netsight._tcp."
    }
}
