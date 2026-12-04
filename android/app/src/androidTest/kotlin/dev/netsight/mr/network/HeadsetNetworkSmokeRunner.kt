package dev.netsight.mr.network

import android.app.Activity
import android.app.ActivityManager
import android.app.Application
import android.app.Instrumentation
import android.content.Context
import android.net.ConnectivityManager
import android.net.wifi.WifiManager
import android.os.Bundle
import android.os.Process
import android.os.SystemClock
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeoutOrNull

/** One opt-in, offscreen invocation of the production probe in the target application's UID. */
class HeadsetNetworkSmokeRunner : Instrumentation() {
    override fun newApplication(cl: ClassLoader, className: String, context: Context): Application {
        // SpatialApplication normally registers a window. Only this test process uses a plain Application.
        val type = if (className == "dev.netsight.mr.platform.SpatialApplication") Application::class.java.name else className
        return super.newApplication(cl, type, context)
    }

    override fun onCreate(arguments: Bundle?) {
        super.onCreate(arguments)
        start()
    }

    override fun onStart() {
        val out = Bundle()
        val started = SystemClock.elapsedRealtime()
        val ctx = targetContext
        val sameUid = Process.myUid() == ctx.applicationInfo.uid
        val plainApplication = ctx.applicationContext?.javaClass == Application::class.java
        out.putBoolean("target_uid_matches", sameUid)
        out.putBoolean("plain_application", plainApplication)
        out.putInt("importance_start", importance())
        var state = "complete"
        var latest: HeadsetCheckResult? = null
        try {
            val app = ctx.packageManager.getPackageInfo(ctx.packageName, 0)
            out.putLong("version_code", app.longVersionCode)
            if (!sameUid || !plainApplication || ctx.packageName != "dev.netsight.mr" || app.longVersionCode != 5L) {
                state = "wrong_target"
            } else {
                val manager = ctx.getSystemService(ConnectivityManager::class.java)
                val radio = ctx.getSystemService(WifiManager::class.java)
                val finished = runBlocking {
                    withTimeoutOrNull(25_000) {
                        runHeadsetCheck({ appPath(manager, radio) }, ::resolveStore, PublicNetworkProbe()) { latest = it }
                        true
                    } ?: false
                }
                if (!finished) state = "deadline"
            }
        } catch (_: SecurityException) {
            state = "permission_denied"
        } catch (_: RuntimeException) {
            state = "platform_error"
        }
        latest?.let { result ->
            out.putString("default_transport", result.path.transport.name)
            out.putBoolean("default_route_available_for_probe", result.path.canProbeDefaultRoute)
            out.putString("wifi_observation_status", when (result.path.wifiObservation) {
                WifiObservation.NotSampled -> "not_sampled"
                WifiObservation.Associated -> "associated"
                WifiObservation.NotAssociated -> "queried_not_associated"
                WifiObservation.NoReport -> "queried_no_report"
                WifiObservation.Denied -> "permission_denied"
            })
            result.path.wifiSource?.let {
                out.putString("wifi_observation_source", if (it == WifiSource.WifiManager) "wifi_manager" else "default_network_capabilities")
            }
            result.path.wifiRxMbps?.let {
                out.putInt("wifi_android_rx_mbps", it)
                out.putInt("wifi_negotiated_rx_mbps", it)
            }
            val mlo = result.path.mlo
            out.putString("wifi_mlo_public_status", when {
                result.path.wifiObservation != WifiObservation.Associated -> "not_sampled"
                mlo == null -> "not_reported"
                mlo.links.isNotEmpty() -> "visible_links"
                mlo.confirmed -> "confirmed_no_visible_links"
                else -> "wifi7_mlo_unconfirmed"
            })
            out.putInt("wifi_mlo_visible_count", mlo?.links?.size ?: 0)
            mlo?.links?.forEachIndexed { index, link ->
                val key = "wifi_mlo_${index + 1}_"
                out.putString(key + "source", if (link.associated) "associated" else "affiliated")
                out.putString(key + "state", link.state.name)
                link.id?.let { out.putInt(key + "link_id", it) }
                link.band?.let { out.putString(key + "band_ghz", it.ghz) }
                link.channel?.let { out.putInt(key + "channel", it) }
                link.rxMbps?.let { out.putInt(key + "rx_mbps", it) }
                link.txMbps?.let { out.putInt(key + "tx_mbps", it) }
            }
            out.putBoolean("system_proxy_configured", result.path.systemProxy)
            out.putBoolean("network_changed", result.networkChanged)
            out.reading("dns", result.dns)
            out.reading("store", result.store)
            out.reading("download", result.download)
            out.putBoolean("store_pong", result.store?.let { it.issue == null && it.status == 200 } == true)
            out.putBoolean("complete_download", result.download?.let {
                it.issue == null && it.status == 206 && it.bytes == SampleSize
            } == true)
        }
        out.putString("check_state", state)
        out.putInt("importance_end", importance())
        out.putLong("duration_ms", SystemClock.elapsedRealtime() - started)
        finish(if (state == "complete") Activity.RESULT_OK else Activity.RESULT_CANCELED, out)
    }

    private fun Bundle.reading(key: String, value: NetworkReading?) {
        putString("${key}_result", if (value == null) "not_measured" else value.issue?.name ?: "ok")
        if (value == null) return
        putLong("${key}_ms", value.elapsedMs)
        value.status?.let { putInt("${key}_http", it) }
        if (key == "download") putInt("download_bytes", value.bytes)
    }

    private fun importance(): Int {
        val info = ActivityManager.RunningAppProcessInfo()
        ActivityManager.getMyMemoryState(info)
        return info.importance
    }
}
