import { act, fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { App } from '../../App'
import { SignalLogView } from '../SignalLogView'
import { createInitialHostTelemetry } from '../../engine/simgrid'
import { createInitialRamBudget } from '../../engine/ram'

describe('NetSight MR App — Spatial Stage, Signal Deck & Dual Aesthetics', () => {
  it('renders 4 spatial devices, collapsed <=3 rail views, and bottom pill in SimGrid mode', () => {
    render(<App />)

    expect(screen.getByTestId('device-node-workstation-mac')).toBeInTheDocument()
    expect(screen.getByTestId('device-node-console-deck')).toBeInTheDocument()
    expect(screen.getByTestId('device-node-room-lighting')).toBeInTheDocument()
    expect(screen.getByTestId('device-node-camera-uplink')).toBeInTheDocument()

    // Leading spatial rail must have <= 3 views
    const tabs = screen.getAllByRole('tab')
    expect(tabs.length).toBeLessThanOrEqual(3)

    expect(screen.getByTestId('bottom-status-pill')).toHaveTextContent('SIMGRID MR')
    expect(screen.getByTestId('pill-fsm-state')).toHaveTextContent('SCANNING')
  })

  it('locks a device, renders Bézier Data Tether + Live Feed + Signal Deck, and executes actions with RAM deduction', () => {
    render(<App />)

    fireEvent.click(screen.getByTestId('device-node-workstation-mac'))

    expect(screen.getByTestId('pill-fsm-state')).toHaveTextContent('DECK_OPEN')
    expect(screen.getByTestId('live-device-feed')).toBeInTheDocument()
    expect(screen.getByTestId('signal-action-deck')).toBeInTheDocument()
    expect(screen.getByTestId('bezier-tether')).toHaveAttribute('data-tether-active', 'true')
    expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('12/12 RAM')

    // Execute Tier-1 Snapshot (-2 RAM -> 10/12 RAM)
    fireEvent.click(screen.getByTestId('action-btn-snapshot'))
    expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('10/12 RAM')
    expect(screen.getByTestId('deck-result-bar')).toHaveTextContent('Snapshot')

    // Execute Tier-2 Trigger Dim (-4 RAM -> 6/12 RAM)
    fireEvent.click(screen.getByTestId('action-btn-trigger-dim'))
    expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('6/12 RAM')
    expect(screen.getByTestId('deck-result-bar')).toHaveTextContent('stealth luminance')
  })

  it('requires hold-to-confirm on Tier-3 Isolate Node (short click does NOT execute)', () => {
    vi.useFakeTimers()
    try {
      render(<App initialLockedDeviceId="camera-uplink" />)

      const isolateBtn = screen.getByTestId('action-btn-isolate-node')
      expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('12/12 RAM')

      // Short tap should NOT deduct RAM or isolate node
      fireEvent.pointerDown(isolateBtn)
      act(() => {
        vi.advanceTimersByTime(300)
      })
      fireEvent.pointerUp(isolateBtn)
      expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('12/12 RAM')

      // Full 1.2s hold executes Tier-3 Isolate Node (-6 RAM -> 6/12 RAM)
      fireEvent.pointerDown(isolateBtn)
      act(() => {
        vi.advanceTimersByTime(1400)
      })
      expect(screen.getByTestId('ram-budget-value')).toHaveTextContent('6/12 RAM')
      expect(screen.getByTestId('deck-result-bar')).toHaveTextContent('quarantined')
    } finally {
      vi.useRealTimers()
    }
  })

  it('toggles between Cyber-Optics and ctOS Minimal aesthetics and switches rail views cleanly', () => {
    render(<App />)

    const shell = screen.getByTestId('netsight-shell')
    expect(shell).toHaveAttribute('data-theme', 'cyber-optics')

    fireEvent.click(screen.getByTestId('theme-toggle-btn'))
    expect(shell).toHaveAttribute('data-theme', 'ctos-minimal')
    expect(document.documentElement).toHaveAttribute('data-theme', 'ctos-minimal')

    // Switch to Signals view and Bridge view
    fireEvent.click(screen.getByTestId('rail-view-signals'))
    expect(screen.getByTestId('signals-log-view')).toBeInTheDocument()

    fireEvent.click(screen.getByTestId('rail-view-bridge'))
    expect(screen.getByTestId('bridge-connect-view')).toBeInTheDocument()
  })

  it('falls back to device_id in SignalLogView when device_name is empty', () => {
    render(
      <SignalLogView
        events={[
          {
            execution_id: 'exec-fallback-1',
            device_id: 'camera-uplink',
            device_name: '',
            action_id: 'snapshot',
            label: 'Snapshot',
            tier: 1,
            ram_cost: 2,
            ok: true,
            output: 'Captured JPEG',
            timestamp: '2026-12-03T04:12:00.000Z',
          },
        ]}
        host={createInitialHostTelemetry()}
        devices={[]}
        ram={createInitialRamBudget()}
        onReturnToStage={() => {}}
      />,
    )

    expect(screen.getByText('→ camera-uplink')).toBeInTheDocument()
  })
})
