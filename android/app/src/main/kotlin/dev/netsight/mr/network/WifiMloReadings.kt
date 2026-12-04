package dev.netsight.mr.network

import android.net.wifi.MloLink
import android.net.wifi.ScanResult
import android.net.wifi.WifiInfo
import android.os.Build
import androidx.annotation.RequiresApi

internal enum class LinkState { Active, Idle, Unassociated, Unknown }
internal enum class LinkBand(val ghz: String) { Ghz24("2.4"), Ghz5("5"), Ghz6("6"), Ghz60("60") }

internal data class WifiLinkReading(
    val id: Int?,
    val band: LinkBand?,
    val channel: Int?,
    val state: LinkState,
    val rxMbps: Int?,
    val txMbps: Int?,
    val associated: Boolean,
)

internal data class WifiMloReadings(val confirmed: Boolean, val links: List<WifiLinkReading>)

internal fun readWifiMlo(info: WifiInfo): WifiMloReadings? {
    if (Build.VERSION.SDK_INT < 33) return null
    val affiliated = try { info.affiliatedMloLinks } catch (_: SecurityException) { emptyList() }
    val associated = if (Build.VERSION.SDK_INT >= 34) {
        try { info.associatedMloLinks } catch (_: SecurityException) { emptyList() }
    } else emptyList()
    // Some framework snapshots initialize the top-level link ID to zero even without link records.
    val confirmed = associated.isNotEmpty() || affiliated.isNotEmpty()
    val wifi7 = try { info.wifiStandard == ScanResult.WIFI_STANDARD_11BE } catch (_: SecurityException) { false }
    if (!confirmed && !wifi7) return null
    return WifiMloReadings(confirmed, mergeWifiLinks(
        associated.map { numericLink(it, associated = true) },
        affiliated.map { numericLink(it, associated = false) },
    ))
}

@RequiresApi(33)
private fun numericLink(link: MloLink, associated: Boolean): WifiLinkReading {
    val band = when (link.band) {
        ScanResult.WIFI_BAND_24_GHZ -> LinkBand.Ghz24
        ScanResult.WIFI_BAND_5_GHZ -> LinkBand.Ghz5
        ScanResult.WIFI_BAND_6_GHZ -> LinkBand.Ghz6
        ScanResult.WIFI_BAND_60_GHZ -> LinkBand.Ghz60
        else -> null
    }
    val state = when (link.state) {
        MloLink.MLO_LINK_STATE_ACTIVE -> LinkState.Active
        MloLink.MLO_LINK_STATE_IDLE -> LinkState.Idle
        MloLink.MLO_LINK_STATE_UNASSOCIATED -> LinkState.Unassociated
        else -> LinkState.Unknown
    }
    // Link rates were added after the original MLO API. Zero is a valid report and -1 means unknown.
    val rx = if (Build.VERSION.SDK_INT >= 34) link.rxLinkSpeedMbps.takeIf { it >= 0 } else null
    val tx = if (Build.VERSION.SDK_INT >= 34) link.txLinkSpeedMbps.takeIf { it >= 0 } else null
    return WifiLinkReading(link.linkId.takeIf { it in 0..15 }, band, link.channel.takeIf { it > 0 },
        state, rx, tx, associated)
}

internal fun mergeWifiLinks(associated: List<WifiLinkReading>, affiliated: List<WifiLinkReading>): List<WifiLinkReading> {
    val remaining = affiliated.toMutableList()
    val activeSet = associated.map { link ->
        // A link ID identifies the same radio link within this WifiInfo. No hardware addresses are needed.
        val index = remaining.indexOfFirst {
            if (link.id != null) it.id == link.id
            else it.id == null && link.band != null && link.channel != null && it.band == link.band && it.channel == link.channel
        }
        if (index < 0) return@map link
        val advertised = remaining.removeAt(index)
        link.copy(band = link.band ?: advertised.band, channel = link.channel ?: advertised.channel,
            rxMbps = link.rxMbps ?: advertised.rxMbps, txMbps = link.txMbps ?: advertised.txMbps)
    }
    return (activeSet + remaining).filter {
        it.id != null || it.band != null || it.channel != null || it.state != LinkState.Unknown || it.rxMbps != null || it.txMbps != null
    }.distinct().take(16)
}
