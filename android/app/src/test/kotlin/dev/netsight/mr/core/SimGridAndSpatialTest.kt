package dev.netsight.mr.core

import dev.netsight.mr.audio.TacticalWaveformSynth
import dev.netsight.mr.model.InputRaySource
import dev.netsight.mr.model.OpticsSfxCue
import dev.netsight.mr.plugin.SignalAdapterRegistry
import dev.netsight.mr.plugin.SimGridSignalAdapter
import dev.netsight.mr.spatial.DeviceAnchorRepository
import dev.netsight.mr.spatial.RayPose
import dev.netsight.mr.spatial.SpatialRayMath
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class SimGridAndSpatialTest {

    @Test
    fun simGridProvidesFourCanonicalTargetsAndExecutesSafeAndTier3Actions() {
        val engine = SimGridEngine()
        val initial = engine.snapshot()
        assertEquals(4, initial.devices.size)
        assertEquals(
            listOf(
                SimGridEngine.WORKSTATION_ID,
                SimGridEngine.CONSOLE_ID,
                SimGridEngine.SMART_NODE_ID,
                SimGridEngine.CAMERA_ID,
            ),
            initial.devices.map { it.id },
        )

        // Tier-2 Screen Dim mutates Workstation state and deducts 4 RAM
        val dimResult = engine.executeAction(SimGridEngine.WORKSTATION_ID, "trigger-dim")
        assertTrue(dimResult.ok)
        assertEquals(8, dimResult.ramBudget?.availableInt)
        assertEquals("dimmed", dimResult.updatedDevice?.status)

        // Tier-3 Lock Terminal without confirm_token returns 428 + fresh confirm_token
        val unconfirmed = engine.executeAction(SimGridEngine.WORKSTATION_ID, "lock-terminal")
        assertFalse(unconfirmed.ok)
        assertEquals(428, unconfirmed.statusCode)
        assertEquals("confirmation_required", unconfirmed.errorCode)
        assertNotNull(unconfirmed.confirmToken)

        // Re-submit with valid confirm_token succeeds and locks workstation
        val confirmed = engine.executeAction(
            SimGridEngine.WORKSTATION_ID,
            "lock-terminal",
            confirmToken = unconfirmed.confirmToken,
        )
        assertTrue(confirmed.ok)
        assertEquals("locked", confirmed.updatedDevice?.status)
        assertEquals(2, confirmed.ramBudget?.availableInt)

        // Tick clock forward to recharge RAM & advance procedural telemetry
        val recharged = engine.tick(5_000L)
        assertEquals(7, recharged.ramBudget.availableInt)
        assertEquals(16, recharged.audioSpectrum.size)
        assertEquals(20, recharged.roomPowerHistory.size)
    }

    @Test
    fun spatialRayMathFindsClosestDeviceAndAnchorRepoBindUnbindWorks() {
        val engine = SimGridEngine()
        val anchors = engine.defaultAnchors()
        val repo = DeviceAnchorRepository(context = null, initialAnchors = anchors)

        val ws = anchors.first { it.deviceId == SimGridEngine.WORKSTATION_ID }
        // Ray pointing directly from origin (0, 1.26, 0) toward Workstation (-0.68, 1.26, -1.65)
        val ray = RayPose(
            originX = 0f,
            originY = ws.worldY,
            originZ = 0f,
            dirX = ws.worldX,
            dirY = 0f,
            dirZ = ws.worldZ,
            source = InputRaySource.SPACE_CONTROLLER,
        )
        assertEquals(SimGridEngine.WORKSTATION_ID, SpatialRayMath.findRayHitDeviceId(ray, anchors))

        val bound = ws.copy(worldAnchorUuid = "anchor-uuid-01", pinnedByUser = true)
        repo.bindAnchor(bound)
        assertTrue(repo.anchors.value.first { it.deviceId == ws.deviceId }.pinnedByUser)

        repo.unbindAnchor(ws.deviceId)
        assertFalse(repo.anchors.value.first { it.deviceId == ws.deviceId }.pinnedByUser)
    }

    @Test
    fun signalAdapterRegistryAndWaveformSynthWorkCleanly() = runTest {
        val engine = SimGridEngine()
        val registry = SignalAdapterRegistry()
        registry.register(SimGridSignalAdapter(engine))

        val console = engine.snapshot().devices.first { it.id == SimGridEngine.CONSOLE_ID }
        val mediaToggle = console.actions.first { it.id == "media-toggle" }
        val adapter = registry.resolve(console, mediaToggle)
        assertNotNull(adapter)

        val res = adapter!!.execute(console, mediaToggle, confirmToken = null)
        assertTrue(res.ok)
        assertEquals("paused", res.updatedDevice?.status)

        // Verify procedural SFX synthesizer produces valid non-empty PCM16 waves for every intentional cue
        OpticsSfxCue.entries.forEach { cue ->
            val pcm = TacticalWaveformSynth.synthesize(cue)
            assertTrue("Expected non-empty PCM for $cue", pcm.size > 1000)
            assertTrue("Expected non-zero energy for $cue", pcm.any { it != 0.toShort() })
        }
    }
}
