package dev.netsight.mr.core

import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.network.LanServiceClassifier
import dev.netsight.mr.network.NetDeckBridgeClient
import dev.netsight.mr.network.SecureBridgeTokenStore
import dev.netsight.mr.network.StoredBridgeSession
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

// T07 route B: the hold-to-breach / spatial-ray / anchor-repository / video-
// resolver / waveform-synth cases lived in the deleted legacy HUD stack and
// were removed with their production classes (preserved on archive/legacy-hud).
// This file keeps the cases that still cover code reachable from the panel:
// the LAN service classifier, shared backoff/token storage, and metric formatting.
class LegacySharedContractTest {

    @Test
    fun lanRadarClassifierMapsRealMdnsServicesAndGazeDropDeepLinks() {
        val cast = LanServiceClassifier.toDeviceNode(
            serviceType = "_googlecast._tcp.",
            serviceName = "Q990H",
            host = "192.0.2.42",
            port = 8009,
            txtAttributes = mapOf("fn" to "Q990H", "md" to "Samsung Soundbar"),
        )
        assertNotNull(cast)
        assertEquals(OnboardingStatus.LIVE_READY, cast!!.onboardingStatus)
        assertEquals("chromecast", cast.protocol)
        assertEquals("Q990H", cast.name)

        val gazePeer = LanServiceClassifier.toDeviceNode(
            serviceType = "_gazedrop._tcp.",
            serviceName = "StudioMac",
            host = "192.0.2.10",
            port = 9499,
            txtAttributes = mapOf("id" to "peer-mac-01", "name" to "StudioMac", "agents" to "claude-code,antigravity"),
        )
        assertNotNull(gazePeer)
        assertTrue(gazePeer!!.canHandOffToGazeDrop)
        val deepLink = gazePeer.buildGazeDropDeepLink()
        assertTrue(deepLink.startsWith("gazedrop://beam?"))
        assertTrue(deepLink.contains("peer=peer-mac-01"))
        assertTrue(deepLink.contains("host=192.0.2.10"))

        val ha = LanServiceClassifier.toDeviceNode(
            serviceType = "_home-assistant._tcp.",
            serviceName = "Home",
            host = "192.0.2.20",
            port = 8123,
        )
        assertEquals(OnboardingStatus.PAIRING_REQUIRED, ha!!.onboardingStatus)
    }

    @Test
    fun backoffAndTokenStoreBehaveDeterministically() {
        assertEquals(1_000L, NetDeckBridgeClient.computeBackoffMs(1))
        assertEquals(2_000L, NetDeckBridgeClient.computeBackoffMs(2))
        assertEquals(4_000L, NetDeckBridgeClient.computeBackoffMs(3))
        assertEquals(8_000L, NetDeckBridgeClient.computeBackoffMs(4))
        assertEquals(15_000L, NetDeckBridgeClient.computeBackoffMs(5))
        assertEquals(15_000L, NetDeckBridgeClient.computeBackoffMs(9))

        val store = SecureBridgeTokenStore(context = null)
        assertNull(store.load())
        store.save(StoredBridgeSession(baseUrl = "http://127.0.0.1:9477", token = "tok-unit-test", sessionId = "s1"))
        assertEquals("tok-unit-test", store.load()?.token)
        store.clear()
        assertNull(store.load())
    }

    @Test
    fun deviceMetricSublineFormatsTelemetryCleanlyWithoutRawSnakeCaseKeys() {
        val host = DeviceNode(
            id = "local-host",
            name = "StudioMac",
            kind = "workstation",
            protocol = "macos",
            metrics = mapOf(
                "cpu_percent" to "77.4",
                "gpu_available" to "false",
                "ram_percent" to "54.2",
                "thermal_c" to "49.1",
            ),
        )
        val formatted = host.formatMetricSubline()
        assertEquals("CPU 77% · RAM 54%", formatted)
        assertFalse(formatted.contains("cpu_percent"))
        assertFalse(formatted.contains("gpu_"))

        val withGpu = host.copy(
            metrics = mapOf(
                "cpu_percent" to "42.0",
                "gpu_percent" to "18.8",
                "ram_percent" to "60.0",
            ),
        )
        assertEquals("CPU 42% · GPU 18%", withGpu.formatMetricSubline())

        val airplay = DeviceNode(
            id = "tv-living",
            name = "Living Room TV",
            kind = "display",
            protocol = "airplay",
            ip = "192.0.2.88",
            metrics = mapOf("ip" to "192.0.2.88", "port" to "7000"),
        )
        assertEquals("AIRPLAY · 192.0.2.88", airplay.formatMetricSubline())
    }
}
