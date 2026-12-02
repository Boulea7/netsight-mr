import { useSpatialReady } from '@webspatial/react-sdk'
import type {
  AcquisitionPhase,
  AestheticTheme,
  ConnectionMode,
  HostTelemetry,
  RamBudget,
} from '../protocol/types'

interface BottomStatusPillProps {
  mode: ConnectionMode
  bridgeConnected: boolean
  phase: AcquisitionPhase
  lockedDeviceName: string | null
  host: HostTelemetry
  ram: RamBudget
  theme: AestheticTheme
  wsRttMs: number | null
  onDisengage: () => void
}

export function BottomStatusPill({
  mode,
  bridgeConnected,
  phase,
  lockedDeviceName,
  host,
  ram,
  theme,
  wsRttMs,
  onDisengage,
}: BottomStatusPillProps) {
  const spatialReady = useSpatialReady()

  return (
    <footer
      className="bottom-status-pill glass-hud"
      data-testid="bottom-status-pill"
      enable-xr
      aria-label="NetSight spatial status bar"
    >
      <div className="pill-segment">
        <span className={`pill-dot ${mode === 'bridge' && bridgeConnected ? 'is-live' : 'is-sim'}`} />
        <span className="pill-strong">
          {mode === 'bridge'
            ? bridgeConnected
              ? `BRIDGE LIVE${wsRttMs ? ` · ${wsRttMs}ms` : ''}`
              : 'BRIDGE STANDBY'
            : 'SIMGRID MR'}
        </span>
      </div>

      <span className="pill-sep" aria-hidden="true" />

      <div className="pill-segment" data-testid="pill-fsm-state">
        <span className="pill-key">OPTICS</span>
        <span className={`pill-phase phase-${phase.toLowerCase()}`}>{phase}</span>
        {lockedDeviceName && <span className="pill-target">· {lockedDeviceName}</span>}
      </div>

      <span className="pill-sep" aria-hidden="true" />

      <div className="pill-segment pill-metrics">
        <span>CPU {host.cpu_percent.toFixed(0)}%</span>
        <span>MEM {host.ram_percent.toFixed(0)}%</span>
        <span>{host.thermal_c.toFixed(0)}°C</span>
        <span className="pill-ram">
          RAM {ram.available_int}/{ram.max}
        </span>
      </div>

      <span className="pill-sep pill-hide-sm" aria-hidden="true" />

      <div className="pill-segment pill-hide-sm">
        <span className="pill-key">
          {spatialReady ? 'WEBSPATIAL XR' : theme === 'cyber-optics' ? 'CYBER-OPTICS' : 'ctOS MINIMAL'}
        </span>
      </div>

      {lockedDeviceName && (
        <button
          type="button"
          className="pill-action-btn"
          data-testid="pill-unlock-btn"
          onClick={onDisengage}
        >
          Unlock
        </button>
      )}
    </footer>
  )
}
