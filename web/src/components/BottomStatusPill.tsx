import { useSpatialReady } from '@webspatial/react-sdk'
import type {
  AcquisitionPhase,
  AestheticTheme,
  BridgeLinkState,
  HostTelemetry,
  RamBudget,
} from '../protocol/types'
import { useI18n, type TranslationKey } from '../i18n'

interface BottomStatusPillProps {
  linkState: BridgeLinkState
  reconnectInfo: { attempt: number; delayMs: number } | null
  phase: AcquisitionPhase
  lockedDeviceName: string | null
  host: HostTelemetry | null
  ram: RamBudget
  theme: AestheticTheme
  wsRttMs: number | null
  onDisengage: () => void
}

function phaseLabelKey(phase: AcquisitionPhase): TranslationKey {
  switch (phase) {
    case 'SCANNING':
      return 'phaseScanning'
    case 'ACQUIRING':
      return 'phaseAcquiring'
    case 'LOCKED':
      return 'phaseLocked'
    case 'DECK_OPEN':
      return 'phaseDeckOpen'
  }
}

export function BottomStatusPill({
  linkState,
  reconnectInfo,
  phase,
  lockedDeviceName,
  host,
  ram,
  theme,
  wsRttMs,
  onDisengage,
}: BottomStatusPillProps) {
  const { t } = useI18n()
  const spatialReady = useSpatialReady()

  const linkLabel =
    linkState === 'connected'
      ? `${t('linkLive')}${wsRttMs ? ` · ${wsRttMs}ms` : ''}`
      : linkState === 'reconnecting'
        ? t('linkReconnecting', { sec: Math.round((reconnectInfo?.delayMs ?? 1000) / 1000) })
        : linkState === 'connecting'
          ? t('linkConnecting')
          : linkState === 'probing'
            ? t('linkProbing')
            : t('linkUnpaired')

  const dotClass =
    linkState === 'connected'
      ? 'is-live'
      : linkState === 'reconnecting' || linkState === 'connecting' || linkState === 'probing'
        ? 'is-reconnecting'
        : 'is-unpaired'

  return (
    <footer
      className="bottom-status-pill glass-hud"
      data-testid="bottom-status-pill"
      data-link-state={linkState}
      enable-xr
      aria-label={t('statusBarLabel')}
    >
      <div className="pill-segment">
        <span className={`pill-dot ${dotClass}`} />
        <span className="pill-strong">{linkLabel}</span>
      </div>

      <span className="pill-sep" aria-hidden="true" />

      <div className="pill-segment" data-testid="pill-fsm-state" data-phase={phase}>
        <span className="pill-key">{t('opticsLabel')}</span>
        <span className={`pill-phase phase-${phase.toLowerCase()}`}>{t(phaseLabelKey(phase))}</span>
        {lockedDeviceName && <span className="pill-target">· {lockedDeviceName}</span>}
      </div>

      <span className="pill-sep" aria-hidden="true" />

      <div className="pill-segment pill-metrics">
        <span>
          {t('metricCpu')} {host ? `${host.cpu_percent.toFixed(0)}%` : t('metricUnavailable')}
        </span>
        <span>
          {t('metricMem')} {host ? `${host.ram_percent.toFixed(0)}%` : t('metricUnavailable')}
        </span>
        {host?.thermal_available && host.thermal_c !== null && (
          <span>{host.thermal_c.toFixed(0)}°C</span>
        )}
        <span className="pill-ram">
          {t('metricRam')} {ram.available_int}/{ram.max}
        </span>
      </div>

      <span className="pill-sep pill-hide-sm" aria-hidden="true" />

      <div className="pill-segment pill-hide-sm">
        <span className="pill-key">
          {spatialReady
            ? t('webspatialXr')
            : theme === 'cyber-optics'
              ? t('themeCyberFull')
              : t('themeCtosFull')}
        </span>
      </div>

      {lockedDeviceName && (
        <button
          type="button"
          className="pill-action-btn"
          data-testid="pill-unlock-btn"
          onClick={onDisengage}
        >
          {t('unlockBtn')}
        </button>
      )}
    </footer>
  )
}
