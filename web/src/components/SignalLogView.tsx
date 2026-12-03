import type { ActionEvent, DeviceNode, HostTelemetry, RamBudget } from '../protocol/types'
import { useI18n } from '../i18n'

interface SignalLogViewProps {
  events: ActionEvent[]
  host: HostTelemetry | null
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
  const { t } = useI18n()

  const gpuDisplay =
    host && host.gpu_available && host.gpu_percent !== null
      ? `${host.gpu_percent.toFixed(1)}%`
      : t('metricUnavailable')

  const thermalLine = !host
    ? t('logHostAwaiting')
    : host.thermal_available && host.thermal_c !== null
      ? t('logHostThermal', { temp: `${host.thermal_c.toFixed(1)}°C`, state: host.thermal_state })
      : t('logHostThermalNa')

  return (
    <section className="overlay-panel glass-hud" data-testid="signals-log-view" enable-xr>
      <div className="panel-header">
        <div>
          <div className="deck-eyebrow">{t('logEyebrow')}</div>
          <h1 className="panel-title">{t('logTitle')}</h1>
        </div>
        <button
          type="button"
          className="spatial-cta-btn"
          onClick={() => onReturnToStage()}
        >
          {t('logReturnStage')}
        </button>
      </div>

      <div className="telemetry-summary-grid">
        <div className="telemetry-tile">
          <span className="tile-label">{t('logHostCpuGpu')}</span>
          <strong className="tile-value">
            {host ? `${host.cpu_percent.toFixed(1)}% / ${gpuDisplay}` : t('metricUnavailable')}
          </strong>
          <span className="tile-sub">
            {host ? host.active_app || host.hostname || host.os || t('metricUnavailable') : t('logHostAwaiting')}
          </span>
        </div>

        <div className="telemetry-tile">
          <span className="tile-label">{t('logHostMemory')}</span>
          <strong className="tile-value">
            {host
              ? `${host.ram_used_gb.toFixed(1)} / ${host.ram_total_gb.toFixed(0)} GB`
              : t('metricUnavailable')}
          </strong>
          <span className="tile-sub">{thermalLine}</span>
        </div>

        <div className="telemetry-tile">
          <span className="tile-label">{t('logCyberdeckRam')}</span>
          <strong className="tile-value">
            {ram.available_int} / {ram.max} RAM
          </strong>
          <span className="tile-sub">
            {t('ramRechargeUnit', { rate: ram.recharge_per_sec.toFixed(1) })} ·{' '}
            {t('logActiveNodes', { count: devices.length })}
          </span>
        </div>
      </div>

      <div className="events-list">
        {events.length === 0 ? (
          <div className="empty-state-card">
            <p>{t('logEmpty')}</p>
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
                  {t('logLockBtn')}
                </button>
              </div>
            </article>
          ))
        )}
      </div>
    </section>
  )
}
