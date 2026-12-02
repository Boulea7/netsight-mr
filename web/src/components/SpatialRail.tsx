import type { AestheticTheme, ConnectionMode, RailView } from '../protocol/types'
import { AudioIcon, BridgeIcon, ReticleIcon, SignalsIcon, ThemeIcon } from './Icons'

interface SpatialRailProps {
  activeView: RailView
  theme: AestheticTheme
  sfxEnabled: boolean
  mode: ConnectionMode
  bridgeConnected: boolean
  eventCount: number
  onSelectView: (view: RailView) => void
  onToggleTheme: () => void
  onToggleSfx: () => void
}

export function SpatialRail({
  activeView,
  theme,
  sfxEnabled,
  mode,
  bridgeConnected,
  eventCount,
  onSelectView,
  onToggleTheme,
  onToggleSfx,
}: SpatialRailProps) {
  return (
    <nav
      className="spatial-rail glass-hud"
      data-testid="spatial-rail"
      enable-xr
      aria-label="Primary spatial navigation"
    >
      <div className="rail-brand" title="NetSight MR">
        <span className="brand-mark">NS</span>
      </div>

      {/* <= 3 primary views per visionOS / PICO OS 6 ergonomics */}
      <div className="rail-group" role="tablist" aria-orientation="vertical">
        <button
          type="button"
          role="tab"
          aria-selected={activeView === 'stage'}
          className={`rail-btn ${activeView === 'stage' ? 'is-active' : ''}`}
          data-testid="rail-view-stage"
          onClick={() => onSelectView('stage')}
          aria-label="Spatial Stage"
        >
          <ReticleIcon size={22} />
          <span className="rail-label">Stage</span>
        </button>

        <button
          type="button"
          role="tab"
          aria-selected={activeView === 'signals'}
          className={`rail-btn ${activeView === 'signals' ? 'is-active' : ''}`}
          data-testid="rail-view-signals"
          onClick={() => onSelectView('signals')}
          aria-label="Signals Log"
        >
          <SignalsIcon size={22} />
          <span className="rail-label">Signals</span>
          {eventCount > 0 && <span className="rail-count">{eventCount}</span>}
        </button>

        <button
          type="button"
          role="tab"
          aria-selected={activeView === 'bridge'}
          className={`rail-btn ${activeView === 'bridge' ? 'is-active' : ''}`}
          data-testid="rail-view-bridge"
          onClick={() => onSelectView('bridge')}
          aria-label="Bridge Link"
        >
          <BridgeIcon size={22} />
          <span className="rail-label">Bridge</span>
          <span
            className={`rail-link-dot ${
              mode === 'bridge' && bridgeConnected ? 'is-live' : 'is-sim'
            }`}
          />
        </button>
      </div>

      <div className="rail-divider" aria-hidden="true" />

      {/* Dual Aesthetic Switcher & Opt-in SFX Toggle */}
      <div className="rail-utilities">
        <button
          type="button"
          className="rail-btn"
          data-testid="theme-toggle-btn"
          onClick={onToggleTheme}
          aria-label={
            theme === 'cyber-optics'
              ? 'Switch to ctOS Minimal theme'
              : 'Switch to Cyber-Optics theme'
          }
          title={theme === 'cyber-optics' ? 'Theme: Cyber-Optics' : 'Theme: ctOS Minimal'}
        >
          <ThemeIcon size={20} />
          <span className="rail-label">{theme === 'cyber-optics' ? 'Cyber' : 'ctOS'}</span>
        </button>

        <button
          type="button"
          className={`rail-btn ${sfxEnabled ? 'is-active-subtle' : ''}`}
          data-testid="sfx-toggle-btn"
          onClick={onToggleSfx}
          aria-pressed={sfxEnabled}
          aria-label={sfxEnabled ? 'Mute spatial audio cues' : 'Enable opt-in spatial audio cues'}
          title="Opt-in Click/Lock Audio SFX (Silent on hover)"
        >
          <AudioIcon enabled={sfxEnabled} size={20} />
          <span className="rail-label">{sfxEnabled ? 'SFX On' : 'Muted'}</span>
        </button>
      </div>
    </nav>
  )
}
