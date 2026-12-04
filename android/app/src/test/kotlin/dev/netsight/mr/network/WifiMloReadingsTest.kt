package dev.netsight.mr.network

import org.junit.Assert.*
import org.junit.Test

class WifiMloReadingsTest {
    private val first = WifiLinkReading(2, LinkBand.Ghz5, 36, LinkState.Active, 864, 720, true)
    private val second = WifiLinkReading(7, LinkBand.Ghz6, 53, LinkState.Idle, 0, null, true)

    @Test fun mergesSameIdAndKeepsEndpointReadingsIndependent() {
        val advertised = listOf(
            first.copy(associated = false, rxMbps = 400), second.copy(associated = false, rxMbps = 600, txMbps = 0),
            first.copy(id = 8, channel = 40, state = LinkState.Unassociated, rxMbps = null, txMbps = null, associated = false),
        )
        val merged = mergeWifiLinks(listOf(first, second), advertised)
        assertEquals(3, merged.size)
        assertEquals(864, merged[0].rxMbps)
        assertEquals(0, merged[1].rxMbps)
        assertEquals(0, merged[1].txMbps)
        assertNull(merged[2].rxMbps)
        assertFalse(merged[2].associated)
        assertEquals(LinkState.Unassociated, merged[2].state)
    }

    @Test fun redactionAndSameChannelWithDifferentIdsNeverCreateMeasuredRates() {
        val redacted = WifiLinkReading(null, null, null, LinkState.Unknown, null, null, false)
        assertTrue(mergeWifiLinks(emptyList(), listOf(redacted)).isEmpty())
        val advertised = first.copy(id = 7, rxMbps = 100, associated = false)
        assertEquals(listOf(first, advertised), mergeWifiLinks(listOf(first), listOf(advertised)))
        val unknownId = first.copy(id = null, rxMbps = null)
        val reports = mergeWifiLinks(listOf(unknownId), listOf(unknownId.copy(associated = false, rxMbps = 90)))
        assertEquals(1, reports.size)
        assertEquals(90, reports.single().rxMbps)
    }
}
