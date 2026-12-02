package dev.netsight.mr.core

import dev.netsight.mr.model.OpticsSfxCue
import dev.netsight.mr.model.OpticsState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class GazeOpticsFsmTest {

    @Test
    fun casualHoverEmitsZeroSfxAndLocksAfterDwell() {
        val fsm = GazeOpticsFsm(GazeFsmConfig(acquireDwellMs = 400L, releaseGraceMs = 300L))

        val s1 = fsm.onGazeTick("workstation-mac", 150L)
        assertEquals(OpticsState.ACQUIRING, s1.snapshot.state)
        assertNull("Anti-Midas-touch: casual hover must remain completely silent", s1.sfxCue)
        assertTrue(s1.snapshot.acquireProgress in 0.35f..0.40f)

        val s2 = fsm.onGazeTick("workstation-mac", 150L)
        assertEquals(OpticsState.ACQUIRING, s2.snapshot.state)
        assertNull(s2.sfxCue)

        val s3 = fsm.onGazeTick("workstation-mac", 120L)
        assertEquals(OpticsState.LOCKED, s3.snapshot.state)
        assertEquals("workstation-mac", s3.snapshot.lockedDeviceId)
        assertEquals(OpticsSfxCue.LOCK_COMMIT, s3.sfxCue)
    }

    @Test
    fun briefBlinkHysteresisPreservesLockUntilReleaseGraceExpires() {
        val fsm = GazeOpticsFsm(GazeFsmConfig(acquireDwellMs = 300L, releaseGraceMs = 350L))
        fsm.onGazeTick("console-deck", 300L)
        assertEquals(OpticsState.LOCKED, fsm.snapshot().state)

        // Blink / saccade for 200ms (< 350ms release grace) -> stays LOCKED
        val blink = fsm.onGazeTick(null, 200L)
        assertEquals(OpticsState.LOCKED, blink.snapshot.state)
        assertEquals("console-deck", blink.snapshot.lockedDeviceId)

        // Gaze returns -> resets grace timer
        val returned = fsm.onGazeTick("console-deck", 50L)
        assertEquals(OpticsState.LOCKED, returned.snapshot.state)

        // Sustained look away >= 350ms -> drops back cleanly to SCANNING with zero SFX
        val dropped = fsm.onGazeTick(null, 360L)
        assertEquals(OpticsState.SCANNING, dropped.snapshot.state)
        assertNull(dropped.snapshot.lockedDeviceId)
        assertNull(dropped.sfxCue)
    }

    @Test
    fun fullLifecycleThroughDeckOpenExecutingAndCooldown() {
        val fsm = GazeOpticsFsm(
            GazeFsmConfig(
                acquireDwellMs = 400L,
                executingDurationMs = 400L,
                defaultCooldownMs = 800L,
            ),
        )

        val selected = fsm.onDeliberateSelect("camera-uplink")
        assertEquals(OpticsState.DECK_OPEN, selected.snapshot.state)
        assertEquals("camera-uplink", selected.snapshot.lockedDeviceId)
        assertEquals(OpticsSfxCue.DECK_OPEN, selected.sfxCue)

        // Looking away while DECK_OPEN keeps target locked so user can interact with floating feed/deck
        val lookAway = fsm.onGazeTick(null, 1000L)
        assertEquals(OpticsState.DECK_OPEN, lookAway.snapshot.state)

        val exec = fsm.beginExecution("snapshot", cooldownMs = 600L)
        assertEquals(OpticsState.EXECUTING, exec.snapshot.state)
        assertEquals(OpticsSfxCue.ACTION_EXECUTE, exec.sfxCue)

        val cooling = fsm.onGazeTick(null, 450L)
        assertEquals(OpticsState.COOLDOWN, cooling.snapshot.state)
        assertTrue(cooling.snapshot.cooldownRemainingMs > 0L)

        val done = fsm.onGazeTick(null, 650L)
        assertEquals(OpticsState.DECK_OPEN, done.snapshot.state)
        assertEquals(0L, done.snapshot.cooldownRemainingMs)

        val closed = fsm.dismissDeck()
        assertEquals(OpticsState.SCANNING, closed.snapshot.state)
    }
}
