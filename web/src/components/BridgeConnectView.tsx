import { useState } from 'react'
import type { ConnectionMode, HealthResponse } from '../protocol/types'

interface BridgeConnectViewProps {
  mode: ConnectionMode
  bridgeUrl: string
  bridgeConnected: boolean
  bridgeHealth: HealthResponse | null
  bridgeStatusText: string
  bridgeError: string | null
  wsRttMs: number | null
  onSwitchToSimGrid: () => void
  onProbeBridge: (url: string) => Promise<void>
  onClaimAndConnect: (url: string, code: string) => Promise<void>
  onReturnToStage: () => void
}

export function BridgeConnectView({
  mode,
  bridgeUrl,
  bridgeConnected,
  bridgeHealth,
  bridgeStatusText,
  bridgeError,
  wsRttMs,
  onSwitchToSimGrid,
  onProbeBridge,
  onClaimAndConnect,
  onReturnToStage,
}: BridgeConnectViewProps) {
  const [urlInput, setUrlInput] = useState(bridgeUrl)
  const [codeInput, setCodeInput] = useState('')
  const [busy, setBusy] = useState(false)

  const handleProbe = async () => {
    setBusy(true)
    try {
      await onProbeBridge(urlInput)
    } finally {
      setBusy(false)
    }
  }

  const handlePair = async (overrideCode?: string) => {
    const finalCode = (overrideCode ?? codeInput).trim()
    if (!finalCode) return
    setBusy(true)
    try {
      await onClaimAndConnect(urlInput, finalCode)
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="overlay-panel glass-hud" data-testid="bridge-connect-view" enable-xr>
      <div className="panel-header">
        <div>
          <div className="deck-eyebrow">SPATIAL BACKEND UPLINK · _netsight._tcp</div>
          <h1 className="panel-title">SimGrid &amp; netdeck-bridge</h1>
        </div>
        <button type="button" className="spatial-cta-btn" onClick={onReturnToStage}>
          Return to Stage
        </button>
      </div>

      <div className="mode-cards-grid">
        <div className={`mode-card ${mode === 'simgrid' ? 'is-selected' : ''}`}>
          <div className="mode-card-top">
            <span className="tier-badge tier-1">ZERO-BACKEND DEFAULT</span>
            {mode === 'simgrid' && <span className="status-chip status-online">ACTIVE</span>}
          </div>
          <h2>SimGrid Local MR Engine</h2>
          <p>
            Deterministic 60fps procedural device streams, full 12-RAM quickhack recharge, and live spatial lighting feedback with zero external server required.
          </p>
          <button
            type="button"
            className="spatial-secondary-btn"
            data-testid="select-simgrid-btn"
            onClick={onSwitchToSimGrid}
            disabled={mode === 'simgrid'}
          >
            {mode === 'simgrid' ? 'SimGrid Active' : 'Switch to SimGrid'}
          </button>
        </div>

        <div className={`mode-card ${mode === 'bridge' ? 'is-selected' : ''}`}>
          <div className="mode-card-top">
            <span className="tier-badge tier-2">LIVE WEBSOCKET + MJPEG</span>
            <span className={`status-chip ${bridgeConnected ? 'status-online' : 'status-dimmed'}`}>
              {bridgeConnected ? `LINKED${wsRttMs ? ` · ${wsRttMs}ms` : ''}` : 'STANDBY'}
            </span>
          </div>
          <h2>Live netdeck-bridge</h2>
          <p>
            Connect to a local Go <code>netdeck-bridge</code> daemon over WebSocket telemetry and live MJPEG streams using an ephemeral 6-digit pairing code.
          </p>

          {/* Zero autoFocus attributes — explicit tap-to-focus per PICO OS 6 ergonomics */}
          <div className="bridge-form">
            <label className="field-label" htmlFor="bridge-url-input">
              Bridge Endpoint URL
            </label>
            <div className="field-row">
              <input
                id="bridge-url-input"
                type="url"
                className="spatial-input"
                value={urlInput}
                onChange={(e) => setUrlInput(e.target.value)}
                placeholder="http://127.0.0.1:9477"
              />
              <button
                type="button"
                className="spatial-secondary-btn"
                data-testid="probe-bridge-btn"
                disabled={busy}
                onClick={() => void handleProbe()}
              >
                Probe Health
              </button>
            </div>

            {bridgeHealth && (
              <div className="bridge-health-pill" data-testid="bridge-health-pill">
                <span>
                  {bridgeHealth.service ?? 'netdeck-bridge'} v{bridgeHealth.version} · mode:{' '}
                  <strong>{bridgeHealth.mode}</strong>
                </span>
                {bridgeHealth.demo_pair_code && (
                  <button
                    type="button"
                    className="spatial-cta-btn"
                    data-testid="demo-pair-btn"
                    disabled={busy}
                    onClick={() => void handlePair(bridgeHealth.demo_pair_code)}
                  >
                    1-Tap Demo Pair ({bridgeHealth.demo_pair_code})
                  </button>
                )}
              </div>
            )}

            <label className="field-label" htmlFor="bridge-code-input">
              6-Digit Ephemeral Pairing Code
            </label>
            <div className="field-row">
              <input
                id="bridge-code-input"
                type="text"
                inputMode="numeric"
                maxLength={12}
                className="spatial-input"
                value={codeInput}
                onChange={(e) => setCodeInput(e.target.value)}
                placeholder="Enter 6-digit code"
              />
              <button
                type="button"
                className="spatial-cta-btn"
                data-testid="pair-bridge-btn"
                disabled={busy || !codeInput.trim()}
                onClick={() => void handlePair()}
              >
                Pair &amp; Link
              </button>
            </div>

            <div className="bridge-status-line" role="status">
              {bridgeError ? (
                <span className="status-error">{bridgeError}</span>
              ) : (
                <span>{bridgeStatusText}</span>
              )}
            </div>
          </div>
        </div>
      </div>
    </section>
  )
}
