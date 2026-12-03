import type { AestheticTheme, BridgeLinkState, RailView } from '../protocol/types'
import { useI18n } from '../i18n'
import { AudioIcon, BridgeIcon, GlobeIcon, ReticleIcon, SignalsIcon, ThemeIcon } from './Icons'

interface SpatialRailProps {
  activeView: RailView
  theme: AestheticTheme
  sfxEnabled: boolean
  linkState: BridgeLinkState
  eventCount: number
  onSelectView: (view: RailView) => void
  onToggleTheme: () => void
  onToggleSfx: () => void
}

export function SpatialRail({
  activeView,
  theme,
  sfxEnabled,
  linkState,
  eventCount,
  onSelectView,
  onToggleTheme,
  onToggleSfx,
}: SpatialRailProps) {
  const { locale, toggleLocale, t } = useI18n()

  const linkDotClass =
    linkState === 'connected'
      ? 'is-live'
      : linkState === 'reconnecting' || linkState === 'connecting' || linkState === 'probing'
        ? 'is-reconnecting'
        : 'is-unpaired'

  return (
    <aside
      className="spatial-rail glass-hud"
      data-testid="spatial-rail"
      enable-xr
      aria-label={t('navPrimaryLabel')}
    >
      <div className="rail-brand" title={t('appTitle')}>
        <span className="brand-mark">NS</span>
      </div>

      {/* <= 3 primary views per visionOS / PICO OS 6 spatial ergonomics */}
      <nav className="rail-group" role="tablist" aria-orientation="vertical" aria-label={t('navPrimaryLabel')}>
        <button
          type="button"
          role="tab"
          aria-selected={activeView === 'stage'}
          className={`rail-btn ${activeView === 'stage' ? 'is-active' : ''}`}
          data-testid="rail-view-stage"
          onClick={() => onSelectView('stage')}
          aria-label={t('navStageFull')}
        >
          <ReticleIcon size={22} />
          <span className="rail-label">{t('navStage')}</span>
        </button>

        <button
          type="button"
          role="tab"
          aria-selected={activeView === 'signals'}
          className={`rail-btn ${activeView === 'signals' ? 'is-active' : ''}`}
          data-testid="rail-view-signals"
          onClick={() => onSelectView('signals')}
          aria-label={t('navSignalsFull')}
        >
          <SignalsIcon size={22} />
          <span className="rail-label">{t('navSignals')}</span>
          {eventCount > 0 && <span className="rail-count">{eventCount}</span>}
        </button>

        <button
          type="button"
          role="tab"
          aria-selected={activeView === 'bridge'}
          className={`rail-btn ${activeView === 'bridge' ? 'is-active' : ''}`}
          data-testid="rail-view-bridge"
          onClick={() => onSelectView('bridge')}
          aria-label={t('navBridgeFull')}
        >
          <BridgeIcon size={22} />
          <span className="rail-label">{t('navBridge')}</span>
          <span className={`rail-link-dot ${linkDotClass}`} />
        </button>
      </nav>

      <div className="rail-divider" aria-hidden="true" />

      {/* Dual Aesthetic Switcher, Instant 中/EN Locale Toggle & Opt-in SFX */}
      <div className="rail-utilities">
        <button
          type="button"
          className="rail-btn"
          data-testid="locale-toggle-btn"
          data-locale={locale}
          onClick={toggleLocale}
          aria-label={t('localeToggleLabel')}
          title={t('localeToggleLabel')}
        >
          <GlobeIcon size={20} />
          <span className="rail-label">{t('localeToggleShort')}</span>
        </button>

        <button
          type="button"
          className="rail-btn"
          data-testid="theme-toggle-btn"
          onClick={onToggleTheme}
          aria-label={
            theme === 'cyber-optics' ? t('themeSwitchToCtos') : t('themeSwitchToCyber')
          }
          title={theme === 'cyber-optics' ? t('themeCyberFull') : t('themeCtosFull')}
        >
          <ThemeIcon size={20} />
          <span className="rail-label">
            {theme === 'cyber-optics' ? t('themeCyber') : t('themeCtos')}
          </span>
        </button>

        <button
          type="button"
          className={`rail-btn ${sfxEnabled ? 'is-active-subtle' : ''}`}
          data-testid="sfx-toggle-btn"
          onClick={onToggleSfx}
          aria-pressed={sfxEnabled}
          aria-label={sfxEnabled ? t('sfxToggleMute') : t('sfxToggleEnable')}
          title={t('sfxToggleEnable')}
        >
          <AudioIcon enabled={sfxEnabled} size={20} />
          <span className="rail-label">{sfxEnabled ? t('sfxOn') : t('sfxMuted')}</span>
        </button>
      </div>
    </aside>
  )
}
