package dev.netsight.mr.network

import dev.netsight.mr.ui.displaySystem
import dev.netsight.mr.ui.hostPercentFormatter
import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Test

class HostSampleTest {
    @Test fun measuredTenthsRemainDistinctFromIdleInBothPanelLanguages() {
        assertEquals("Windows · x64", displaySystem("windows/amd64"))
        assertEquals("macOS", displaySystem("darwin"))
        assertEquals("OtherOS", displaySystem("OtherOS"))
        listOf(Locale.ENGLISH, Locale.SIMPLIFIED_CHINESE).forEach { locale ->
            val format = hostPercentFormatter(locale)
            assertEquals(listOf("0%", "0.4%", "4.6%", "4.8%", "59.4%"),
                listOf(0.0, 0.4, 4.6, 4.8, 59.4).map { format.format(it / 100) })
        }
    }

    @Test fun boundedHistoryKeepsAnOutageOnceAndReceivesTheNextRealZero() {
        val real = ComputerReadings(cpu = 0f)
        var history = emptyList<HostSample>()
        repeat(15) { history = history.withSample(HostSample(it.toLong(), real)) }
        assertEquals((14L downTo 3L).toList(), history.map { it.receivedAt })
        val disconnected = history.withSample(HostSample(16, null))
        assertSame(disconnected, disconnected.withSample(HostSample(17, null)))
        history = disconnected.withSample(HostSample(18, real))
        assertEquals(listOf(18L, 16L, 14L), history.take(3).map { it.receivedAt })
        assertEquals(0f, history.first().readings!!.cpu!!.measuredPercent()!!, 0f)
        assertNull(history[1].readings)
        assertNull((-1f).measuredPercent())
        assertNull(Float.NaN.measuredPercent())
    }

    @Test fun oldWindowsCompanionPlaceholdersAreMissingWhileMeasuredZeroSurvives() {
        val empty = ComputerReadings.parse("""{"host":{"os":"windows/amd64","cpu_percent":0,"ram_percent":0,"ram_total_gb":0}}""")
        assertNull(empty.cpu)
        assertNull(empty.memory)
        val idle = ComputerReadings.parse("""{"host":{"os":"windows/amd64","cpu_percent":0,"ram_percent":27,"ram_total_gb":12}}""")
        assertEquals(0f, idle.cpu!!, 0f)
        val explicit = ComputerReadings.parse("""{"host":{"os":"windows/amd64","cpu_available":true,"cpu_percent":0,"ram_available":false,"ram_percent":0,"ram_total_gb":0}}""")
        assertEquals(0f, explicit.cpu!!, 0f)
        assertNull(explicit.memory)
    }
}
