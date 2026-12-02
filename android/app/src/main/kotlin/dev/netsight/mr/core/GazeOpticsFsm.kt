package dev.netsight.mr.core

import dev.netsight.mr.model.OpticsSfxCue
import dev.netsight.mr.model.OpticsState

/**
 * Configuration for gaze/head-ray hysteresis so brief eye saccades never jitter or trigger Midas-touch noise.
 */
data class GazeFsmConfig(
    val acquireDwellMs: Long = 420L,
    val releaseGraceMs: Long = 350L,
    val executingDurationMs: Long = 450L,
    val defaultCooldownMs: Long = 900L,
)

data class OpticsFsmSnapshot(
    val state: OpticsState = OpticsState.SCANNING,
    val candidateDeviceId: String? = null,
    val lockedDeviceId: String? = null,
    val acquireProgress: Float = 0f,
    val lockStrength: Float = 0f,
    val activeActionId: String? = null,
    val cooldownRemainingMs: Long = 0L,
    val cooldownTotalMs: Long = 0L,
)

data class OpticsFsmStep(
    val snapshot: OpticsFsmSnapshot,
    val sfxCue: OpticsSfxCue? = null,
)

/**
 * Pure deterministic FSM for NetSight MR Optics:
 * SCANNING -> ACQUIRING -> LOCKED -> DECK_OPEN -> EXECUTING -> COOLDOWN -> (DECK_OPEN | LOCKED | SCANNING)
 *
 * Anti-Midas-Touch invariant:
 * - Casual gaze hover (`SCANNING -> ACQUIRING`) emits ZERO audio cues.
 * - SFX cues fire ONLY on deliberate lock commit, deck open, action execution, or rejection.
 */
class GazeOpticsFsm(
    private val config: GazeFsmConfig = GazeFsmConfig(),
) {
    private var state: OpticsState = OpticsState.SCANNING
    private var candidateDeviceId: String? = null
    private var lockedDeviceId: String? = null
    private var dwellElapsedMs: Long = 0L
    private var offTargetElapsedMs: Long = 0L
    private var phaseElapsedMs: Long = 0L
    private var activeActionId: String? = null
    private var cooldownDurationMs: Long = config.defaultCooldownMs

    fun snapshot(): OpticsFsmSnapshot {
        val acquireProgress = when (state) {
            OpticsState.SCANNING -> 0f
            OpticsState.ACQUIRING -> (dwellElapsedMs.toFloat() / config.acquireDwellMs.coerceAtLeast(1L)).coerceIn(0f, 1f)
            OpticsState.LOCKED,
            OpticsState.DECK_OPEN,
            OpticsState.EXECUTING,
            OpticsState.COOLDOWN -> 1f
        }
        val lockStrength = when (state) {
            OpticsState.SCANNING -> 0f
            OpticsState.ACQUIRING -> acquireProgress * 0.65f
            OpticsState.LOCKED -> 1f
            OpticsState.DECK_OPEN,
            OpticsState.EXECUTING,
            OpticsState.COOLDOWN -> 1f
        }
        val cooldownRem = if (state == OpticsState.COOLDOWN) {
            (cooldownDurationMs - phaseElapsedMs).coerceAtLeast(0L)
        } else {
            0L
        }
        return OpticsFsmSnapshot(
            state = state,
            candidateDeviceId = candidateDeviceId,
            lockedDeviceId = lockedDeviceId,
            acquireProgress = acquireProgress,
            lockStrength = lockStrength,
            activeActionId = activeActionId,
            cooldownRemainingMs = cooldownRem,
            cooldownTotalMs = if (state == OpticsState.COOLDOWN) cooldownDurationMs else 0L,
        )
    }

    /**
     * Advances the FSM by [deltaMs] given the currently gazed/aimed [hoveredDeviceId] (or null when looking at empty space).
     */
    fun onGazeTick(hoveredDeviceId: String?, deltaMs: Long): OpticsFsmStep {
        val dt = deltaMs.coerceAtLeast(0L)
        var cue: OpticsSfxCue? = null

        when (state) {
            OpticsState.SCANNING -> {
                if (hoveredDeviceId != null) {
                    state = OpticsState.ACQUIRING
                    candidateDeviceId = hoveredDeviceId
                    dwellElapsedMs = dt
                    offTargetElapsedMs = 0L
                    if (dwellElapsedMs >= config.acquireDwellMs) {
                        state = OpticsState.LOCKED
                        lockedDeviceId = hoveredDeviceId
                        cue = OpticsSfxCue.LOCK_COMMIT
                    }
                }
            }

            OpticsState.ACQUIRING -> {
                if (hoveredDeviceId == candidateDeviceId && hoveredDeviceId != null) {
                    offTargetElapsedMs = 0L
                    dwellElapsedMs += dt
                    if (dwellElapsedMs >= config.acquireDwellMs) {
                        state = OpticsState.LOCKED
                        lockedDeviceId = hoveredDeviceId
                        cue = OpticsSfxCue.LOCK_COMMIT
                    }
                } else if (hoveredDeviceId != null && hoveredDeviceId != candidateDeviceId) {
                    // Shifted gaze to a different device: restart dwell quietly (no SFX).
                    candidateDeviceId = hoveredDeviceId
                    dwellElapsedMs = dt
                    offTargetElapsedMs = 0L
                } else {
                    // Brief eye blink / saccade hysteresis before dropping acquisition.
                    offTargetElapsedMs += dt
                    if (offTargetElapsedMs >= config.releaseGraceMs) {
                        resetToScanning()
                    }
                }
            }

            OpticsState.LOCKED -> {
                if (hoveredDeviceId == lockedDeviceId) {
                    offTargetElapsedMs = 0L
                } else if (hoveredDeviceId == null) {
                    offTargetElapsedMs += dt
                    if (offTargetElapsedMs >= config.releaseGraceMs) {
                        resetToScanning()
                    }
                } else {
                    // Looking steadily at another device exceeds release grace -> acquire new device.
                    offTargetElapsedMs += dt
                    if (offTargetElapsedMs >= config.releaseGraceMs) {
                        state = OpticsState.ACQUIRING
                        candidateDeviceId = hoveredDeviceId
                        lockedDeviceId = null
                        dwellElapsedMs = 0L
                        offTargetElapsedMs = 0L
                    }
                }
            }

            OpticsState.DECK_OPEN -> {
                // Once the Signal Deck is deliberately opened, keep lock steady so the user can look freely at the deck & live feed!
                offTargetElapsedMs = 0L
            }

            OpticsState.EXECUTING -> {
                phaseElapsedMs += dt
                if (phaseElapsedMs >= config.executingDurationMs) {
                    state = OpticsState.COOLDOWN
                    phaseElapsedMs = 0L
                }
            }

            OpticsState.COOLDOWN -> {
                phaseElapsedMs += dt
                if (phaseElapsedMs >= cooldownDurationMs) {
                    state = if (lockedDeviceId != null) OpticsState.DECK_OPEN else OpticsState.SCANNING
                    phaseElapsedMs = 0L
                    activeActionId = null
                }
            }
        }

        return OpticsFsmStep(snapshot(), cue)
    }

    /**
     * Deliberate commit (pinch, controller trigger, or direct tap) targeting [deviceId].
     * Transitions immediately to DECK_OPEN and emits an intentional audio cue.
     */
    fun onDeliberateSelect(deviceId: String): OpticsFsmStep {
        val alreadyLockedSame = lockedDeviceId == deviceId &&
            (state == OpticsState.LOCKED || state == OpticsState.DECK_OPEN)
        candidateDeviceId = deviceId
        lockedDeviceId = deviceId
        dwellElapsedMs = config.acquireDwellMs
        offTargetElapsedMs = 0L
        phaseElapsedMs = 0L
        activeActionId = null
        state = OpticsState.DECK_OPEN
        val cue = if (alreadyLockedSame && state == OpticsState.DECK_OPEN) {
            OpticsSfxCue.DECK_OPEN
        } else {
            OpticsSfxCue.DECK_OPEN
        }
        return OpticsFsmStep(snapshot(), cue)
    }

    /**
     * Deliberately opens the Signal Deck from a LOCKED target.
     */
    fun openDeck(): OpticsFsmStep {
        val target = lockedDeviceId ?: candidateDeviceId ?: return OpticsFsmStep(snapshot(), null)
        lockedDeviceId = target
        candidateDeviceId = target
        state = OpticsState.DECK_OPEN
        offTargetElapsedMs = 0L
        return OpticsFsmStep(snapshot(), OpticsSfxCue.DECK_OPEN)
    }

    /**
     * Begins executing a Signal Action on the currently locked device.
     */
    fun beginExecution(actionId: String, cooldownMs: Long = config.defaultCooldownMs): OpticsFsmStep {
        if (lockedDeviceId == null) {
            return OpticsFsmStep(snapshot(), OpticsSfxCue.ACTION_REJECTED)
        }
        state = OpticsState.EXECUTING
        activeActionId = actionId
        phaseElapsedMs = 0L
        cooldownDurationMs = cooldownMs.coerceAtLeast(300L)
        return OpticsFsmStep(snapshot(), OpticsSfxCue.ACTION_EXECUTE)
    }

    /**
     * Completes an external execution early (e.g. HTTP response returned) and enters COOLDOWN.
     */
    fun finishExecutionToCooldown(cooldownMs: Long? = null): OpticsFsmStep {
        if (state == OpticsState.EXECUTING) {
            state = OpticsState.COOLDOWN
            phaseElapsedMs = 0L
            if (cooldownMs != null) {
                cooldownDurationMs = cooldownMs.coerceAtLeast(300L)
            }
        }
        return OpticsFsmStep(snapshot(), null)
    }

    fun dismissDeck(): OpticsFsmStep {
        resetToScanning()
        return OpticsFsmStep(snapshot(), null)
    }

    private fun resetToScanning() {
        state = OpticsState.SCANNING
        candidateDeviceId = null
        lockedDeviceId = null
        dwellElapsedMs = 0L
        offTargetElapsedMs = 0L
        phaseElapsedMs = 0L
        activeActionId = null
    }
}
