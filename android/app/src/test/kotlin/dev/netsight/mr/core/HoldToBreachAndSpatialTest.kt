package dev.netsight.mr.core

import dev.netsight.mr.audio.TacticalWaveformSynth
import dev.netsight.mr.model.DeviceKind
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.HOLD_TO_BREACH_MS
import dev.netsight.mr.model.InputRaySource
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.model.OpticsSfxCue
import dev.netsight.mr.model.SpatialDeviceAnchor
import dev.netsight.mr.model.VideoPlaybackBackend
import dev.netsight.mr.network.LanServiceClassifier
import dev.netsight.mr.network.NetDeckBridgeClient
import dev.netsight.mr.network.SecureBridgeTokenStore
import dev.netsight.mr.network.StoredBridgeSession
import dev.netsight.mr.spatial.DeviceAnchorRepository
import dev.netsight.mr.spatial.HoldToBreachTracker
import dev.netsight.mr.spatial.RayPose
import dev.netsight.mr.spatial.SpatialRayMath
import dev.netsight.mr.ui.VideoSourceResolver
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HoldToBreachAndSpatialTest {

    @Test
    fun holdToBreachRequiresFull1500MsContinuousHoldAndResetsOnEarlyRelease() {
        val tracker = HoldToBreachTracker(HOLD_TO_BREACH_MS)

        val partial = tracker.tick(isPressed = true, deltaMs = 600L)
        assertTrue(partial.isHolding)
        assertFalse(partial.completedThisTick)
        assertEquals(0.4f, partial.progress, 0.01f)

        // Releasing early resets progress safely to zero
        val released = tracker.tick(isPressed = false, deltaMs = 50L)
        assertFalse(released.isHolding)
        assertFalse(released.completedThisTick)
        assertEquals(0f, released.progress, 0.001f)

        // Holding continuously for full 1500ms completes exactly once
        val mid = tracker.tick(isPressed = true, deltaMs = 1000L)
        assertFalse(mid.completedThisTick)
        val done = tracker.tick(isPressed = true, deltaMs = 500L)
        assertTrue(done.completedThisTick)
        assertEquals(1f, done.progress, 0.001f)

        // Subsequent ticks while still held must not double-fire
        val latched = tracker.tick(isPressed = true, deltaMs = 100L)
        assertFalse(latched.completedThisTick)
    }

    @Test
    fun spatialRayMathAndAnchorRepositoryBindAndUnbindCleanly() {
        val anchors = listOf(
            SpatialDeviceAnchor(
                deviceId = "mac-studio",
                kind = DeviceKind.WORKSTATION,
                label = "StudioMac",
                viewportX = 0.5f,
                viewportY = 0.5f,
                worldX = -0.68f,
                worldY = 1.26f,
                worldZ = -1.65f,
            ),
            SpatialDeviceAnchor(
                deviceId = "front-door-cam",
                kind = DeviceKind.CAMERA,
                label = "Front Door ONVIF",
                viewportX = 0.25f,
                viewportY = 0.3f,
                worldX = 0.85f,
                worldY = 1.6f,
                worldZ = -1.9f,
            ),
        )
        val repo = DeviceAnchorRepository(context = null, initialAnchors = anchors)

        val mac = anchors.first()
        val ray = RayPose(
            originX = 0f,
            originY = mac.worldY,
            originZ = 0f,
            dirX = mac.worldX,
            dirY = 0f,
            dirZ = mac.worldZ,
            source = InputRaySource.EYE_GAZE,
        )
        assertEquals("mac-studio", SpatialRayMath.findRayHitDeviceId(ray, anchors))

        repo.bindAnchor(mac.copy(worldAnchorUuid = "pico-world-uuid-1", pinnedByUser = true))
        assertTrue(repo.anchors.value.first { it.deviceId == "mac-studio" }.pinnedByUser)

        repo.unbindAnchor("mac-studio")
        assertNull(repo.anchors.value.firstOrNull { it.deviceId == "mac-studio" })
    }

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
    fun videoSourceResolverPrefersMedia3RtspThenHlsThenMjpegThenDiagnostic() {
        val cam = DeviceNode(
            id = "cam-1",
            name = "Front Door",
            kind = "camera",
            rtspUrl = "rtsp://192.0.2.80:554/stream1",
            hlsUrl = "http://127.0.0.1:9477/hls/cam-1.m3u8",
            streamUrl = "/stream/cam-1.mjpeg",
            hasVideo = true,
        )
        val primary = VideoSourceResolver.resolve(cam, mjpegAvailable = true, media3FailedForUri = null)
        assertEquals(VideoPlaybackBackend.MEDIA3_RTSP, primary.backend)

        val afterRtspFail = VideoSourceResolver.resolve(cam, mjpegAvailable = true, media3FailedForUri = cam.rtspUrl)
        assertEquals(VideoPlaybackBackend.MEDIA3_HLS, afterRtspFail.backend)

        val mjpegOnly = cam.copy(rtspUrl = null, hlsUrl = null)
        val mjpeg = VideoSourceResolver.resolve(mjpegOnly, mjpegAvailable = true, media3FailedForUri = null)
        assertEquals(VideoPlaybackBackend.MJPEG_FALLBACK, mjpeg.backend)

        val smartLight = DeviceNode(id = "light-1", name = "Desk Lamp", kind = "smart_node", hasVideo = false)
        val diag = VideoSourceResolver.resolve(smartLight, mjpegAvailable = true, media3FailedForUri = null)
        assertEquals(VideoPlaybackBackend.DIAGNOSTIC_IDLE, diag.backend)
    }

    @Test
    fun backoffAndTokenStoreAndWaveformSynthBehaveDeterministically() {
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

        OpticsSfxCue.entries.forEach { cue ->
            val pcm = TacticalWaveformSynth.synthesize(cue)
            assertTrue("Expected non-empty PCM for $cue", pcm.size > 1000)
            assertTrue("Expected non-zero energy for $cue", pcm.any { it != 0.toShort() })
        }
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
