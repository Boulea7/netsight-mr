import { describe, expect, it } from 'vitest'
import {
  acquisitionReducer,
  createInitialAcquisitionState,
  DEFAULT_DWELL_LOCK_MS,
} from '../fsm'

describe('Gaze / Pointer Acquisition FSM', () => {
  it('transitions SCANNING -> ACQUIRING -> LOCKED -> DECK_OPEN cleanly', () => {
    let state = createInitialAcquisitionState(1000)
    expect(state.phase).toBe('SCANNING')
    expect(state.lockedDeviceId).toBeNull()

    state = acquisitionReducer(state, {
      type: 'GAZE_ENTER',
      deviceId: 'workstation-mac',
      nowMs: 1100,
    })
    expect(state.phase).toBe('ACQUIRING')
    expect(state.gazedDeviceId).toBe('workstation-mac')
    expect(state.dwellProgress).toBe(0)

    state = acquisitionReducer(state, {
      type: 'GAZE_TICK',
      nowMs: 1100 + DEFAULT_DWELL_LOCK_MS / 2,
    })
    expect(state.phase).toBe('ACQUIRING')
    expect(state.dwellProgress).toBeCloseTo(0.5, 2)

    state = acquisitionReducer(state, {
      type: 'GAZE_TICK',
      nowMs: 1100 + DEFAULT_DWELL_LOCK_MS,
    })
    expect(state.phase).toBe('LOCKED')
    expect(state.lockedDeviceId).toBe('workstation-mac')
    expect(state.dwellProgress).toBe(1)

    state = acquisitionReducer(state, { type: 'OPEN_DECK', nowMs: 1800 })
    expect(state.phase).toBe('DECK_OPEN')
    expect(state.lockedDeviceId).toBe('workstation-mac')
  })

  it('aborts ACQUIRING back to SCANNING if gaze leaves early', () => {
    let state = createInitialAcquisitionState(0)
    state = acquisitionReducer(state, {
      type: 'GAZE_ENTER',
      deviceId: 'camera-uplink',
      nowMs: 100,
    })
    state = acquisitionReducer(state, { type: 'GAZE_TICK', nowMs: 250 })
    expect(state.phase).toBe('ACQUIRING')

    state = acquisitionReducer(state, {
      type: 'GAZE_LEAVE',
      deviceId: 'camera-uplink',
      nowMs: 280,
    })
    expect(state.phase).toBe('SCANNING')
    expect(state.lockedDeviceId).toBeNull()
    expect(state.dwellProgress).toBe(0)
  })

  it('prevents casual gaze from stealing lock while DECK_OPEN', () => {
    let state = createInitialAcquisitionState(0)
    state = acquisitionReducer(state, {
      type: 'LOCK_IMMEDIATE',
      deviceId: 'workstation-mac',
      openDeck: true,
      nowMs: 500,
    })
    expect(state.phase).toBe('DECK_OPEN')

    state = acquisitionReducer(state, {
      type: 'GAZE_ENTER',
      deviceId: 'room-lighting',
      nowMs: 600,
    })
    expect(state.phase).toBe('DECK_OPEN')
    expect(state.lockedDeviceId).toBe('workstation-mac')
    expect(state.gazedDeviceId).toBe('room-lighting')
  })

  it('supports CLOSE_DECK and DISENGAGE reset cleanly', () => {
    let state = createInitialAcquisitionState(0)
    state = acquisitionReducer(state, {
      type: 'LOCK_IMMEDIATE',
      deviceId: 'console-deck',
      openDeck: true,
      nowMs: 100,
    })
    state = acquisitionReducer(state, { type: 'CLOSE_DECK', nowMs: 200 })
    expect(state.phase).toBe('LOCKED')
    expect(state.lockedDeviceId).toBe('console-deck')

    state = acquisitionReducer(state, { type: 'DISENGAGE', nowMs: 300 })
    expect(state.phase).toBe('SCANNING')
    expect(state.lockedDeviceId).toBeNull()
  })
})
