package dev.netsight.mr.network

import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.decodeFromJsonElement
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Request

class HostHttpException(val status: Int) : IOException("HTTP $status")

@Serializable
data class ComputerReadings(
    val hostname: String = "",
    val model: String = "",
    val os: String = "",
    @SerialName("cpu_percent") val cpu: Float? = null,
    @SerialName("ram_percent") val memory: Float? = null,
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
            return json.decodeFromJsonElement(host)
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
    private var legacyOrigin: String? = null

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
        return StoredBridgeSession(origin, claim.token, claim.sessionId, claim.expiresAt)
    }

    suspend fun read(session: StoredBridgeSession): ComputerReadings = withContext(Dispatchers.IO) {
        val origin = requireNotNull(computerOrigin(session.baseUrl))
        fun request(path: String): ComputerReadings {
            val request = Request.Builder().url("$origin$path")
                .header("Authorization", "Bearer ${session.token}")
                .build()
            return http.newCall(request).execute().use { response ->
                if (!response.isSuccessful) throw HostHttpException(response.code)
                ComputerReadings.parse(response.body?.string().orEmpty())
            }
        }

        if (origin != legacyOrigin) {
            try {
                return@withContext request("/api/v1/host")
            } catch (err: HostHttpException) {
                if (err.status != 404) throw err
            }
        }
        // v0.2 includes host readings in the devices response. No discovery request is needed.
        request("/api/v1/devices").also { legacyOrigin = origin }
    }
}
