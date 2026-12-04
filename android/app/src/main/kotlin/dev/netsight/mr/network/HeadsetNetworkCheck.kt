package dev.netsight.mr.network

import android.net.ConnectivityManager
import android.net.DnsResolver
import android.net.NetworkCapabilities
import android.net.wifi.SupplicantState
import android.net.wifi.WifiInfo
import android.net.wifi.WifiManager
import android.os.CancellationSignal
import java.io.IOException
import java.net.InetAddress
import java.net.UnknownHostException
import java.util.concurrent.Executor
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLException
import kotlin.coroutines.resume
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import okhttp3.Call
import okhttp3.Callback
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.Response

internal enum class AppTransport { Offline, Vpn, Wifi, Ethernet, Cellular, Other, Unknown }
internal enum class CheckIssue { Timeout, Dns, Tls, Connect, Http, UnexpectedReply, Range, Incomplete }
internal enum class WifiObservation { NotSampled, Associated, NotAssociated, NoReport, Denied }
internal enum class WifiSource { DefaultNetwork, WifiManager }
internal data class AppPath(
    val transport: AppTransport,
    val networkHandle: Long? = null,
    val wifiRxMbps: Int? = null,
    val systemProxy: Boolean = false,
    val mlo: WifiMloReadings? = null,
    val wifiObservation: WifiObservation = if (wifiRxMbps != null || mlo != null) WifiObservation.Associated else WifiObservation.NotSampled,
    val wifiSource: WifiSource? = null,
) {
    val canProbeDefaultRoute: Boolean
        get() = transport != AppTransport.Offline && (transport != AppTransport.Unknown || networkHandle != null)
}

private class WifiSnapshot(val state: WifiObservation, val source: WifiSource?, val info: WifiInfo? = null)

/** Wi-Fi can remain associated even when Android exposes no default network to this UID. */
@Suppress("DEPRECATION")
private fun readRadio(caps: NetworkCapabilities?, radio: WifiManager?): WifiSnapshot {
    val fromDefault = try {
        (caps?.transportInfo as? WifiInfo)?.takeIf { it.supplicantState == SupplicantState.COMPLETED }
    } catch (_: SecurityException) { null }
    if (fromDefault != null) return WifiSnapshot(WifiObservation.Associated, WifiSource.DefaultNetwork, fromDefault)
    if (radio == null) return WifiSnapshot(WifiObservation.NotSampled, null)
    return try {
        val info = radio.connectionInfo
        when {
            info == null -> WifiSnapshot(WifiObservation.NoReport, WifiSource.WifiManager)
            info.supplicantState != SupplicantState.COMPLETED -> WifiSnapshot(WifiObservation.NotAssociated, WifiSource.WifiManager)
            else -> WifiSnapshot(WifiObservation.Associated, WifiSource.WifiManager, info)
        }
    } catch (_: SecurityException) {
        WifiSnapshot(WifiObservation.Denied, WifiSource.WifiManager)
    } catch (_: RuntimeException) {
        WifiSnapshot(WifiObservation.NoReport, WifiSource.WifiManager)
    }
}

internal fun appPath(manager: ConnectivityManager, radio: WifiManager?): AppPath {
    var routeDenied = false
    val active = try { manager.activeNetwork } catch (_: SecurityException) { routeDenied = true; null }
    val caps = try { active?.let(manager::getNetworkCapabilities) } catch (_: SecurityException) { null }
    val transport = when {
        routeDenied -> AppTransport.Unknown
        active == null -> AppTransport.Offline
        caps == null -> AppTransport.Unknown
        caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN) -> AppTransport.Vpn
        caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> AppTransport.Wifi
        caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> AppTransport.Ethernet
        caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR) -> AppTransport.Cellular
        else -> AppTransport.Other
    }
    val wireless = readRadio(caps, radio)
    val wifi = wireless.info
    val proxy = active != null && try { manager.defaultProxy != null } catch (_: SecurityException) { false }
    return AppPath(transport, active?.networkHandle, wifi?.rxLinkSpeedMbps?.takeIf { it >= 0 }, proxy,
        wifi?.let(::readWifiMlo), wireless.state, wireless.source)
}

internal data class NetworkReading(
    val elapsedMs: Long,
    val issue: CheckIssue? = null,
    val status: Int? = null,
    val bytes: Int = 0,
) {
    val megabitsPerSecond: Double?
        get() = if (issue == null && bytes > 0 && elapsedMs > 0) bytes * 8.0 / (elapsedMs * 1000.0) else null
}

internal data class HeadsetCheckResult(
    val path: AppPath,
    val dns: NetworkReading? = null,
    val store: NetworkReading? = null,
    val download: NetworkReading? = null,
    val networkChanged: Boolean = false,
)

private const val StoreHost = "appstore-cn.picoxr.com"
private const val StorePing = "https://appstore-cn.picoxr.com/api/app/ping"
private const val ConnectSample = "https://lf-streaming-archives.picoxr.com/obj/pico-streaming-public/" +
    "deploy_artifacts/pico_connect_pc_swan/Windows_x64/20.6.7/20.6.7.8/PICOConnect-v20.6.7.8-win32-x64-CN.exe"
internal const val SampleSize = 1024 * 1024

internal suspend fun resolveStore(): NetworkReading {
    val start = System.nanoTime()
    val issue = withTimeoutOrNull(4_000) {
        suspendCancellableCoroutine<Boolean> { continuation ->
            val signal = CancellationSignal()
            continuation.invokeOnCancellation { signal.cancel() }
            // A null Network uses the resolver available to this app, including a system VPN.
            val callback = object : DnsResolver.Callback<List<InetAddress>> {
                override fun onAnswer(answer: List<InetAddress>, rcode: Int) {
                    continuation.resume(rcode == 0 && answer.isNotEmpty())
                }
                override fun onError(error: DnsResolver.DnsException) = continuation.resume(false)
            }
            try {
                DnsResolver.getInstance().query(null, StoreHost, DnsResolver.FLAG_EMPTY, Executor { it.run() }, signal, callback)
            } catch (_: RuntimeException) {
                continuation.resume(false)
            }
        }
    }
    return NetworkReading(elapsed(start), when (issue) {
        true -> null
        false -> CheckIssue.Dns
        null -> CheckIssue.Timeout
    })
}

private fun elapsed(start: Long) = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - start)

internal class PublicNetworkProbe(
    private val storeUrl: String = StorePing,
    private val sampleUrl: String = ConnectSample,
    private val client: OkHttpClient = OkHttpClient.Builder()
        .callTimeout(9, TimeUnit.SECONDS)
        .connectTimeout(5, TimeUnit.SECONDS)
        .readTimeout(5, TimeUnit.SECONDS)
        .followRedirects(false)
        .followSslRedirects(false)
        .retryOnConnectionFailure(false)
        .build(),
) {
    suspend fun store() = measure(storeUrl, download = false)
    suspend fun download() = measure(sampleUrl, download = true)

    private suspend fun measure(url: String, download: Boolean): NetworkReading = suspendCancellableCoroutine { result ->
        val builder = Request.Builder().url(url).header("Accept-Encoding", "identity")
        if (download) builder.header("Range", "bytes=0-${SampleSize - 1}") else builder.header("Cache-Control", "no-cache")
        val call = client.newCall(builder.build())
        val start = System.nanoTime()
        result.invokeOnCancellation { call.cancel() }
        call.enqueue(object : Callback {
            override fun onFailure(call: Call, e: IOException) {
                result.resume(NetworkReading(elapsed(start), classify(e)))
            }

            override fun onResponse(call: Call, response: Response) {
                val reading = response.use {
                    try {
                        if (download) readSample(it, start) else readPong(it, start)
                    } catch (e: IOException) {
                        NetworkReading(elapsed(start), classify(e), it.code)
                    } finally {
                        // Closing an ignored range normally permits HTTP clients to drain an unbounded response.
                        call.cancel()
                    }
                }
                result.resume(reading)
            }
        })
    }

    private fun readPong(response: Response, start: Long): NetworkReading {
        if (response.code != 200) return NetworkReading(elapsed(start), CheckIssue.Http, response.code)
        val source = response.body?.source()
        val valid = source != null && !source.request(129) && runCatching {
            val body = Json.parseToJsonElement(source.readUtf8()) as? JsonObject
            body?.get("message") == JsonPrimitive("pong")
        }.getOrDefault(false)
        return NetworkReading(elapsed(start), if (valid) null else CheckIssue.UnexpectedReply, response.code)
    }

    private fun readSample(response: Response, start: Long): NetworkReading {
        if (response.code != 206) {
            val issue = if (response.code == 200) CheckIssue.Range else CheckIssue.Http
            return NetworkReading(elapsed(start), issue, response.code)
        }
        val body = response.body
        val total = response.header("Content-Range")?.let(range::matchEntire)?.groupValues?.get(1)?.toLongOrNull()
        val length = body?.contentLength() ?: -1L
        if (body == null || total == null || total < SampleSize || (length != -1L && length != SampleSize.toLong()) ||
            !response.header("Content-Encoding", "identity").equals("identity", ignoreCase = true)
        ) return NetworkReading(elapsed(start), CheckIssue.Range, response.code)

        val input = body.byteStream()
        val buffer = ByteArray(16 * 1024)
        var received = 0
        while (received < SampleSize) {
            val n = input.read(buffer, 0, minOf(buffer.size, SampleSize - received))
            if (n < 0) return NetworkReading(elapsed(start), CheckIssue.Incomplete, response.code)
            received += n
        }
        return NetworkReading(elapsed(start), status = response.code, bytes = received)
    }

    private fun classify(error: IOException): CheckIssue = when (error) {
        is java.io.InterruptedIOException -> CheckIssue.Timeout
        is UnknownHostException -> CheckIssue.Dns
        is SSLException -> CheckIssue.Tls
        is java.io.EOFException, is java.net.ProtocolException -> CheckIssue.Incomplete
        else -> CheckIssue.Connect
    }

    private val range = Regex("bytes 0-${SampleSize - 1}/([0-9]+)", RegexOption.IGNORE_CASE)
}

internal suspend fun runHeadsetCheck(
    readPath: () -> AppPath,
    dns: suspend () -> NetworkReading,
    probe: PublicNetworkProbe,
    update: (HeadsetCheckResult) -> Unit,
) {
    val path = readPath()
    var result = HeadsetCheckResult(path)
    update(result)
    if (!path.canProbeDefaultRoute) return
    fun publish(next: HeadsetCheckResult): Boolean {
        val current = readPath()
        if (current.networkHandle != path.networkHandle || current.transport != path.transport ||
            current.systemProxy != path.systemProxy
        ) {
            update(HeadsetCheckResult(current, networkChanged = true))
            return false
        }
        result = next.copy(path = current)
        update(result)
        return true
    }
    if (!publish(result.copy(dns = dns()))) return
    if (!publish(result.copy(store = probe.store()))) return
    publish(result.copy(download = probe.download()))
}
