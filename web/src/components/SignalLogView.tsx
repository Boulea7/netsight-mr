import type { ActionEvent, DeviceNode, HostTelemetry, RamBudget } from '../protocol/types'

interface SignalLogViewProps {
  events: ActionEvent[]
  host: HostTelemetry
  devices: DeviceNode[]
  ram: RamBudget
  onReturnToStage: (deviceId?: string) => void
}

export function SignalLogView({
  events,
  host,
  devices,
  ram,
  onReturnToStage,
}: SignalLogViewProps) {
  return (
    <section className="overlay-panel glass-hud" data-testid="signals-log-view" enable-xr>
      <div className="panel-header">
        <div>
          <div className="deck-eyebrow">TELEMETRY & SIGNAL ARCHIVE</div>
          <h1 className="panel-title">Signal Execution Log</h1>
        </div>
        <button
          type="button"
          className="spatial-cta-btn"
          onClick={() => onReturnToStage()}
        >
          Return to Stage
        </button>
      </div>

      <div className="telemetry-summary-grid">
        <div className="telemetry-tile">
          <span className="tile-label">HOST CPU / GPU</span>
          <strong className="tile-value">
            {host.cpu_percent.toFixed(1)}% / {host.gpu_percent.toFixed(1)}%
          </strong>
          <span className="tile-sub">{host.active_app}</span>
        </div>

        <div className="telemetry-tile">
          <span className="tile-label">HOST MEMORY</span>
          <strong className="tile-value">
            {host.ram_used_gb.toFixed(1)} / {host.ram_total_gb.toFixed(0)} GB
          </strong>
          <span className="tile-sub">Thermal {host.thermal_c.toFixed(1)}°C · {host.thermal_state}</span>
        </div>

        <div className="telemetry-tile">
          <span className="tile-label">CYBERDECK RAM</span>
          <strong className="tile-value">
            {ram.available_int} / {ram.max} RAM
          </strong>
          <span className="tile-sub">+{ram.recharge_per_sec.toFixed(1)} RAM/s · {devices.length} active nodes</span>
        </div>
      </div>

      <div className="events-list">
        {events.length === 0 ? (
          <div className="empty-state-card">
            <p>No Signal Actions dispatched yet. Lock onto any spatial node on the Stage to execute Recon, Control, or System quickhacks.</p>
          </div>
        ) : (
          events.map((evt) => (
            <article key={evt.execution_id} className="event-row">
              <div className="event-row-left">
                <span className={`tier-badge tier-${evt.tier}`}>T{evt.tier}</span>
                <div>
                  <div className="event-title">
                    {evt.label} <span className="event-device">→ {evt.device_name || evt.device_id}</span>
                  </div>
                  <div className="event-output">{evt.output}</div>
                </div>
              </div>
              <div className="event-row-right">
                <span className="ram-cost-pill tier-1">-{evt.ram_cost} RAM</span>
                <span className="event-time">{evt.timestamp.slice(11, 19)}</span>
                <button
                  type="button"
                  className="spatial-secondary-btn"
                  onClick={() => onReturnToStage(evt.device_id)}
                >
                  Lock
                </button>
              </div>
            </article>
          ))
        )}
      </div>
    </section>
  )
}
