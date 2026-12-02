import type { AcquisitionPhase } from '../protocol/types'

export const DEFAULT_DWELL_LOCK_MS = 550
export const DEFAULT_HYSTERESIS_MS = 180

export interface AcquisitionState {
  phase: AcquisitionPhase
  gazedDeviceId: string | null
  lockedDeviceId: string | null
  dwellProgress: number
  acquiringStartedAt: number | null
  lastTransitionAt: number
  pulseActionId: string | null
}

export type AcquisitionEvent =
  | { type: 'GAZE_ENTER'; deviceId: string; nowMs: number }
  | { type: 'GAZE_TICK'; nowMs: number; dwellMs?: number }
  | { type: 'GAZE_LEAVE'; deviceId?: string; nowMs: number }
  | { type: 'LOCK_IMMEDIATE'; deviceId: string; openDeck?: boolean; nowMs: number }
  | { type: 'OPEN_DECK'; nowMs: number }
  | { type: 'CLOSE_DECK'; nowMs: number }
  | { type: 'DISENGAGE'; nowMs: number }
  | { type: 'ACTION_PULSE'; actionId: string | null; nowMs: number }

export function createInitialAcquisitionState(nowMs: number = Date.now()): AcquisitionState {
  return {
    phase: 'SCANNING',
    gazedDeviceId: null,
    lockedDeviceId: null,
    dwellProgress: 0,
    acquiringStartedAt: null,
    lastTransitionAt: nowMs,
    pulseActionId: null,
  }
}

/**
 * Pure gaze / pointer acquisition state machine:
 * SCANNING -> ACQUIRING -> LOCKED -> DECK_OPEN
 */
export function acquisitionReducer(
  state: AcquisitionState,
  event: AcquisitionEvent,
): AcquisitionState {
  switch (event.type) {
    case 'GAZE_ENTER': {
      // If already locked on this exact target, preserve LOCKED / DECK_OPEN without flickering
      if (
        (state.phase === 'LOCKED' || state.phase === 'DECK_OPEN') &&
        state.lockedDeviceId === event.deviceId
      ) {
        return {
          ...state,
          gazedDeviceId: event.deviceId,
        }
      }

      // If locked on another target with deck open, track casual gaze without stealing lock
      if (state.phase === 'DECK_OPEN' && state.lockedDeviceId && state.lockedDeviceId !== event.deviceId) {
        return {
          ...state,
          gazedDeviceId: event.deviceId,
        }
      }

      // Begin acquiring the new gaze target
      if (state.phase === 'ACQUIRING' && state.gazedDeviceId === event.deviceId) {
        return state
      }

      return {
        ...state,
        phase: 'ACQUIRING',
        gazedDeviceId: event.deviceId,
        dwellProgress: 0,
        acquiringStartedAt: event.nowMs,
        lastTransitionAt: event.nowMs,
      }
    }

    case 'GAZE_TICK': {
      if (state.phase !== 'ACQUIRING' || !state.gazedDeviceId || state.acquiringStartedAt === null) {
        return state
      }
      const dwellMs = Math.max(100, event.dwellMs ?? DEFAULT_DWELL_LOCK_MS)
      const elapsed = Math.max(0, event.nowMs - state.acquiringStartedAt)
      const progress = Math.min(1, elapsed / dwellMs)

      if (progress >= 1) {
        return {
          ...state,
          phase: 'LOCKED',
          lockedDeviceId: state.gazedDeviceId,
          dwellProgress: 1,
          acquiringStartedAt: null,
          lastTransitionAt: event.nowMs,
        }
      }

      return {
        ...state,
        dwellProgress: progress,
      }
    }

    case 'GAZE_LEAVE': {
      if (event.deviceId && state.gazedDeviceId && state.gazedDeviceId !== event.deviceId) {
        return state
      }
      // If actively acquiring, abort acquisition cleanly back to SCANNING (or prior LOCKED target)
      if (state.phase === 'ACQUIRING') {
        if (state.lockedDeviceId) {
          return {
            ...state,
            phase: 'LOCKED',
            gazedDeviceId: null,
            dwellProgress: 1,
            acquiringStartedAt: null,
            lastTransitionAt: event.nowMs,
          }
        }
        return {
          ...state,
          phase: 'SCANNING',
          gazedDeviceId: null,
          dwellProgress: 0,
          acquiringStartedAt: null,
          lastTransitionAt: event.nowMs,
        }
      }
      return {
        ...state,
        gazedDeviceId: null,
      }
    }

    case 'LOCK_IMMEDIATE': {
      const targetPhase: AcquisitionPhase = event.openDeck === false ? 'LOCKED' : 'DECK_OPEN'
      return {
        ...state,
        phase: targetPhase,
        gazedDeviceId: event.deviceId,
        lockedDeviceId: event.deviceId,
        dwellProgress: 1,
        acquiringStartedAt: null,
        lastTransitionAt: event.nowMs,
        pulseActionId: null,
      }
    }

    case 'OPEN_DECK': {
      if (!state.lockedDeviceId) {
        return state
      }
      if (state.phase === 'DECK_OPEN') {
        return state
      }
      return {
        ...state,
        phase: 'DECK_OPEN',
        lastTransitionAt: event.nowMs,
      }
    }

    case 'CLOSE_DECK': {
      if (state.phase !== 'DECK_OPEN' || !state.lockedDeviceId) {
        return state
      }
      return {
        ...state,
        phase: 'LOCKED',
        lastTransitionAt: event.nowMs,
      }
    }

    case 'DISENGAGE': {
      return {
        phase: 'SCANNING',
        gazedDeviceId: null,
        lockedDeviceId: null,
        dwellProgress: 0,
        acquiringStartedAt: null,
        lastTransitionAt: event.nowMs,
        pulseActionId: null,
      }
    }

    case 'ACTION_PULSE': {
      return {
        ...state,
        pulseActionId: event.actionId,
      }
    }
  }
}
