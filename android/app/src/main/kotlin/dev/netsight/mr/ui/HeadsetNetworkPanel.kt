package dev.netsight.mr.ui

import android.content.res.Resources
import android.net.ConnectivityManager
import android.net.wifi.WifiManager
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.findViewTreeLifecycleOwner
import com.pico.spatial.ui.design.Text
import dev.netsight.mr.R
import dev.netsight.mr.network.*
import java.text.DateFormat
import java.text.NumberFormat
import java.util.Date
import java.util.Locale
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch

internal data class CompletedCheck(val at: Long, val result: HeadsetCheckResult)

@Composable
internal fun HeadsetNetworkPanel(res: Resources, locale: Locale, previous: CompletedCheck?,
    onCompleted: (CompletedCheck) -> Unit, onBack: () -> Unit) {
    val context = LocalContext.current.applicationContext
    val manager = remember { context.getSystemService(ConnectivityManager::class.java) }
    val wifi = remember { context.getSystemService(WifiManager::class.java) }
    val probe = remember { PublicNetworkProbe() }
    var result by remember { mutableStateOf(previous?.result) }
    var finishedAt by remember { mutableStateOf(previous?.at) }
    var stopped by remember { mutableStateOf(false) }
    var job by remember { mutableStateOf<Job?>(null) }
    val scope = rememberCoroutineScope()
    val owner = LocalView.current.findViewTreeLifecycleOwner()
    DisposableEffect(owner) {
        val observer = LifecycleEventObserver { _, event ->
            if (event == Lifecycle.Event.ON_STOP && job != null) {
                stopped = true
                job?.cancel()
            }
        }
        owner?.lifecycle?.addObserver(observer)
        onDispose { owner?.lifecycle?.removeObserver(observer) }
    }

    Title(res.getString(R.string.net_title))
    Detail(res.getString(R.string.net_intro))
    Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
        if (job == null) {
            PanelButton(res.getString(if (result == null) R.string.net_start else R.string.net_again), primary = true) {
                if (job != null) return@PanelButton
                stopped = false
                finishedAt = null
                result = null
                val check = scope.launch(start = CoroutineStart.LAZY) {
                    try {
                        runHeadsetCheck({ appPath(manager, wifi) }, ::resolveStore, probe) { result = it }
                        result?.let {
                            val at = System.currentTimeMillis()
                            finishedAt = at
                            onCompleted(CompletedCheck(at, it))
                        }
                    } finally {
                        job = null
                    }
                }
                job = check
                check.start()
            }
        } else PanelButton(res.getString(R.string.net_stop), primary = true) {
            stopped = true
            job?.cancel()
        }
        PanelButton(res.getString(R.string.net_back), onClick = onBack)
    }
    if (stopped) Detail(res.getString(R.string.net_stopped))
    finishedAt?.let {
        Detail(res.getString(R.string.net_completed, DateFormat.getTimeInstance(DateFormat.MEDIUM, locale).format(Date(it))))
    }
    val current = result ?: return
    NetworkLine(res.getString(R.string.net_route), res.getString(when (current.path.transport) {
        AppTransport.Vpn -> R.string.net_vpn
        AppTransport.Wifi -> R.string.net_wifi
        AppTransport.Ethernet -> R.string.net_ethernet
        AppTransport.Cellular -> R.string.net_cell
        AppTransport.Other -> R.string.net_other
        AppTransport.Unknown -> R.string.net_unknown
        AppTransport.Offline -> R.string.net_offline
    }) + if (current.path.systemProxy) res.getString(R.string.net_proxy) else "")
    val format = remember(locale) { NumberFormat.getNumberInstance(locale).apply { maximumFractionDigits = 1 } }
    NetworkLine(res.getString(R.string.net_wireless), res.getString(when (current.path.wifiObservation) {
        WifiObservation.Associated -> R.string.net_wireless_connected
        WifiObservation.NotAssociated -> R.string.net_wireless_disconnected
        WifiObservation.NotSampled -> R.string.net_wireless_unchecked
        WifiObservation.NoReport -> R.string.net_wireless_no_report
        WifiObservation.Denied -> R.string.net_wireless_denied
    }))
    if (current.path.wifiObservation == WifiObservation.Associated) {
        val link = current.path.wifiRxMbps?.let { res.getString(R.string.net_link_value, format.format(it)) }
            ?: res.getString(R.string.net_unknown)
        val note = when {
            current.path.mlo == null -> ""
            current.path.mlo.links.isNotEmpty() -> res.getString(R.string.net_mlo_see)
            current.path.mlo.confirmed -> res.getString(R.string.net_mlo_hidden)
            else -> res.getString(R.string.net_mlo_wifi7)
        }
        NetworkLine(res.getString(R.string.net_link), if (note.isEmpty()) link else "$link\n$note")
    }
    Divider()
    fun detail(reading: NetworkReading?, value: (NetworkReading) -> String) = when {
        reading == null -> res.getString(if (job == null) R.string.net_unmeasured else R.string.net_pending)
        reading.issue == null -> value(reading)
        else -> issueText(res, reading)
    }
    when {
        current.networkChanged -> NetworkLine(res.getString(R.string.net_internet), res.getString(R.string.net_changed))
        !current.path.canProbeDefaultRoute -> NetworkLine(res.getString(R.string.net_internet), res.getString(R.string.net_offline_hint))
        else -> {
            NetworkLine(res.getString(R.string.net_dns), detail(current.dns) { res.getString(R.string.net_dns_ok, it.elapsedMs) })
            NetworkLine(res.getString(R.string.net_https), detail(current.store) { res.getString(R.string.net_store_ok, it.elapsedMs) })
            NetworkLine(res.getString(R.string.net_download), detail(current.download) {
                val speed = it.megabitsPerSecond
                if (speed != null) res.getString(R.string.net_speed, format.format(speed), it.elapsedMs)
                else res.getString(R.string.net_speed_below_clock)
            })
            Detail(res.getString(when {
                current.store?.issue == null && current.store != null && current.dns?.issue != null -> R.string.net_dns_split
                current.store?.issue != null && current.download?.issue == null && current.download != null -> R.string.net_store_split
                current.download?.issue != null && current.store?.issue == null && current.store != null -> R.string.net_download_split
                else -> R.string.net_scope
            }))
        }
    }
    val links = current.path.mlo?.links.orEmpty()
    if (links.isNotEmpty()) {
        Divider()
        Text(res.getString(R.string.net_mlo_title), color = Ink, fontSize = 21.sp, fontWeight = FontWeight.SemiBold)
        for (link in links) {
            val label = listOfNotNull(link.band?.let { "${it.ghz} GHz" }, link.channel?.let {
                res.getString(R.string.net_mlo_channel, it)
            }).joinToString(" · ").ifEmpty {
                link.id?.let { res.getString(R.string.net_mlo_link_id, it) } ?: res.getString(R.string.net_mlo_unnamed)
            }
            val state = res.getString(when (link.state) {
                LinkState.Active -> R.string.net_mlo_active
                LinkState.Idle -> R.string.net_mlo_idle
                LinkState.Unassociated -> R.string.net_mlo_unassociated
                LinkState.Unknown -> if (link.associated) R.string.net_mlo_associated else R.string.net_mlo_advertised
            })
            fun rate(value: Int?) = value?.let { "${format.format(it)} Mbps" } ?: res.getString(R.string.net_mlo_missing)
            NetworkLine(label, res.getString(R.string.net_mlo_rates, state, rate(link.rxMbps), rate(link.txMbps)))
        }
        Detail(res.getString(R.string.net_mlo_scope))
    }
}

@Composable
private fun NetworkLine(label: String, value: String) {
    BoxWithConstraints(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}) {
        if (maxWidth >= 470.dp) {
            val labelWidth = if (maxWidth >= 600.dp) 210.dp else 180.dp
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(16.dp)) {
                Text(label, modifier = Modifier.width(labelWidth), color = Ink,
                    fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
                Detail(value)
            }
        } else {
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(label, color = Ink, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
                Detail(value)
            }
        }
    }
}

private fun issueText(res: Resources, reading: NetworkReading) = when (reading.issue) {
    CheckIssue.Timeout -> res.getString(R.string.net_timeout)
    CheckIssue.Dns -> res.getString(R.string.net_unresolved)
    CheckIssue.Tls -> res.getString(R.string.net_tls_issue)
    CheckIssue.Http -> res.getString(R.string.net_http_issue, reading.status)
    CheckIssue.UnexpectedReply -> res.getString(R.string.net_reply_issue)
    CheckIssue.Range -> res.getString(R.string.net_range_issue)
    CheckIssue.Incomplete -> res.getString(R.string.net_incomplete)
    else -> res.getString(R.string.net_connect_issue)
}
