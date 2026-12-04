package dev.netsight.mr.network

import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.decodeFromJsonElement
import dev.netsight.mr.model.PairScopePolicy
import okhttp3.Call
import okhttp3.Callback
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response
import okhttp3.RequestBody.Companion.toRequestBody
import kotlin.coroutines.resumeWithException

/** HTTP failure carrying the bridge's machine-readable `error` code when the body is JSON. */
class HostHttpException(val status: Int, val errorCode: String? = null) :
    IOException("HTTP $status${errorCode?.let { " ($it)" } ?: ""}")

/**
 * The bridge rejected a request because the session lacks the required scope
 * (`error == "insufficient_scope"`). The panel keeps the session and shows the dedicated
 * version/permission mismatch state instead of treating this as an expired pairing.
 */
data class HostScopeMismatch(
    val requiredScope: String = PairScopePolicy.HOST_READ_SCOPE,
    val grantedScopes: List<String> = emptyList(),
)

/** Pairing succeeded at the transport level but the granted scopes do not include `host:read`. */
class PairScopeRejectedException(val grantedScopes: List<String>) :
    IOException("Pair response scopes do not include ${PairScopePolicy.HOST_READ_SCOPE}: $grantedScopes")

@Serializable
data class ComputerReadings(
    val hostname: String = "",
    val model: String = "",
    val os: String = "",
    @SerialName("cpu_percent") val cpu: Float? = null,
    @SerialName("cpu_available") val cpuAvailable: Boolean? = null,
    @SerialName("ram_percent") val memory: Float? = null,
    @SerialName("ram_available") val memoryAvailable: Boolean? = null,
    @SerialName("ram_used_gb") val memoryUsed: Float? = null,
    @SerialName("ram_total_gb") val memoryTotal: Float? = null,
    @SerialName("gpu_percent") val gpu: Float? = null,
    @SerialName("gpu_available") val gpuAvailable: Boolean? = null,
) {
    companion object {
        fun parse(body: String): ComputerReadings {
            val json = NetDeckProtocolParser.json
            val host = (json.parseToJsonElement(body) as? JsonObject)?.get("host") as? JsonObject
            require(host != null) { "Missing host readings" }
            val readings = json.decodeFromJsonElement<ComputerReadings>(host)
            // The released companion returned an all-zero memory total on unsupported Windows hosts.
            val missingWindowsSensors = readings.os.substringBefore('/').equals("windows", ignoreCase = true) &&
                readings.cpu == 0f && readings.memory == 0f && readings.memoryTotal == 0f
            val hasCpu = readings.cpuAvailable ?: !missingWindowsSensors
            val hasMemory = readings.memoryAvailable ?: !missingWindowsSensors
            return readings.copy(
                cpu = readings.cpu.takeIf { hasCpu }, memory = readings.memory.takeIf { hasMemory },
                memoryUsed = readings.memoryUsed.takeIf { hasMemory }, memoryTotal = readings.memoryTotal.takeIf { hasMemory },
            )
        }
    }
}

fun computerOrigin(raw: String): String? {
    val value = raw.trim()
    val url = (if ("://" in value) value else "https://$value").toHttpUrlOrNull() ?: return null
    if (url.username.isNotEmpty() || url.password.isNotEmpty() || url.encodedPath != "/" ||
        url.query != null || url.fragment != null
    ) return null
    if (!url.isHttps && url.host !in setOf("127.0.0.1", "localhost", "::1")) return null
    return url.toString().removeSuffix("/")
}

class HostMonitor(
    private val http: OkHttpClient = OkHttpClient.Builder()
        .callTimeout(7, TimeUnit.SECONDS)
        .followRedirects(false)
        .followSslRedirects(false)
        .build(),
) {
    private val bridge = NetDeckBridgeClient(http)

    suspend fun pair(address: String, code: String?): StoredBridgeSession {
        val origin = requireNotNull(computerOrigin(address))
        val claim = if (code == null) {
            require(origin == NetDeckBridgeClient.DEFAULT_LOOPBACK_URL)
            bridge.claimAutoPair(origin, hostOnly = true)
        } else {
            require(code.length == 6 && code.all { it in '0'..'9' })
            bridge.claimPairCode(origin, code, hostOnly = true)
        }.getOrThrow()
        require(claim.token.isNotBlank())
        // Validate the granted scopes before persisting anything: a non-empty scope set without
        // host:read is a version/permission mismatch; an empty set is a legacy wide grant.
        when (PairScopePolicy.classify(claim.scopes)) {
            dev.netsight.mr.model.PairScopeStatus.HostRead,
            dev.netsight.mr.model.PairScopeStatus.LegacyWide -> Unit
            dev.netsight.mr.model.PairScopeStatus.MissingHostRead ->
                throw PairScopeRejectedException(claim.scopes)
        }
        return StoredBridgeSession(origin, claim.token, claim.sessionId, claim.expiresAt, claim.scopes)
    }

    /**
     * Best-effort server-side revocation before the local pairing is removed.
     * Never throws: a failed revocation must not block the local clear (T02/B3).
     */
    suspend fun revokePairing(session: StoredBridgeSession): Boolean {
        val base = computerOrigin(session.baseUrl) ?: return false
        val request = Request.Builder()
            .url("$base/api/v1/pair/revoke")
            .header("Authorization", "Bearer ${session.token}")
            .post("{}".toRequestBody("application/json; charset=utf-8".toMediaType()))
            .build()
        return suspendCancellableCoroutine { pending ->
            val call = http.newCall(request)
            call.timeout().timeout(REVOKE_TIMEOUT_SECONDS, TimeUnit.SECONDS)
            pending.invokeOnCancellation { call.cancel() }
            call.enqueue(object : Callback {
                override fun onFailure(call: Call, e: IOException) {
                    pending.resumeWith(Result.success(false))
                }

                override fun onResponse(call: Call, response: Response) {
                    response.use { pending.resumeWith(Result.success(it.code in 200..299)) }
                }
            })
        }
    }

    fun reader(session: StoredBridgeSession) = Reader(session)

    inner class Reader internal constructor(private val session: StoredBridgeSession) {
        private val origin = computerOrigin(session.baseUrl)
        private var legacy = false

        suspend fun read(): ComputerReadings {
            // A fresh pairing gets a fresh reader even when the companion uses the same loopback tunnel.
            if (!legacy) {
                readHostIfAvailable()?.let { return it }
            }
            return try {
                request("/api/v1/devices").also { legacy = true }
            } catch (err: HostHttpException) {
                // A live upgrade may restrict its old inventory route while still granting host status.
                if (!legacy || (err.status != 403 && err.status != 404)) throw err
                legacy = false
                readHostIfAvailable() ?: throw err
            }
        }

        private suspend fun readHostIfAvailable(): ComputerReadings? = try {
            request("/api/v1/host")
        } catch (err: HostHttpException) {
            if (err.status != 404) throw err
            null
        }

        private suspend fun request(path: String): ComputerReadings {
            val base = requireNotNull(origin)
            val request = Request.Builder().url("$base$path")
                .header("Authorization", "Bearer ${session.token}")
                .build()
            val call = http.newCall(request)
            return suspendCancellableCoroutine { pending ->
                pending.invokeOnCancellation { call.cancel() }
                call.enqueue(object : Callback {
                    override fun onFailure(call: Call, e: IOException) = pending.resumeWithException(e)

                    override fun onResponse(call: Call, response: Response) {
                        pending.resumeWith(runCatching {
                            response.use {
                                if (!it.isSuccessful) {
                                    throw HostHttpException(it.code, parseErrorCode(it.body?.string().orEmpty()))
                                }
                                ComputerReadings.parse(it.body?.string().orEmpty())
                            }
                        })
                    }
                })
            }
        }
    }

    companion object {
        private const val REVOKE_TIMEOUT_SECONDS = 3L

        /** Extracts the bridge error code (`error` field) from a JSON error body, if present. */
        internal fun parseErrorCode(body: String): String? = runCatching {
            val obj = NetDeckProtocolParser.json.parseToJsonElement(body) as? JsonObject ?: return@runCatching null
            (obj["error"] as? JsonPrimitive)?.content?.takeIf { it.isNotBlank() }
        }.getOrNull()
    }
}
