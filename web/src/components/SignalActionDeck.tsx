import { useEffect, useRef, useState } from 'react'
import type { ActionEvent, DeviceNode, RamBudget, SignalAction } from '../protocol/types'
import { buildRamCells, getCooldownProgress } from '../engine/ram'
import { buildGazeDropBeamUrl, isGazeDropEligible } from '../bridge/client'
import { useI18n } from '../i18n'
import { BeamIcon, ShieldWarnIcon } from './Icons'

/** Canonical bridge v2 safety gate: 1500ms hold-to-breach for requires_confirm actions */
export const HOLD_CONFIRM_MS = 1500

interface SignalActionDeckProps {
  device: DeviceNode
  ram: RamBudget
  deckRef?: React.RefObject<HTMLDivElement | null>
  onExecuteAction: (deviceId: string, action: SignalAction, confirmed: boolean) => void
  onCloseDeck: () => void
  onOpenProtocolHubs: (device?: DeviceNode) => void
  latestEvent: ActionEvent | null
  errorBanner: string | null
  busyActionId: string | null
}

function CooldownRing({ ratioRemaining, label }: { ratioRemaining: number; label: string }) {
  const radius = 15
  const circumference = 2 * Math.PI * radius
  const dashOffset = circumference * (1 - ratioRemaining)

  return (
    <div className="cooldown-ring" aria-label={`Cooldown ${label}`}>
      <svg width="38" height="38" viewBox="0 0 38 38" aria-hidden="true">
        <circle cx="19" cy="19" r={radius} className="ring-track" strokeWidth="3" fill="none" />
        <circle
          cx="19"
          cy="19"
          r={radius}
          className="ring-progress"
          strokeWidth="3"
          fill="none"
          strokeDasharray={circumference}
          strokeDashoffset={dashOffset}
          transform="rotate(-90 19 19)"
        />
      </svg>
      <span className="cooldown-label">{label}</span>
    </div>
  )
}

function HoldConfirmActionCard({
  action,
  device,
  canAfford,
  cooldown,
  busy,
  onPreviewCost,
  onTriggerConfirmed,
}: {
  action: SignalAction
  device: DeviceNode
  canAfford: boolean
  cooldown: ReturnType<typeof getCooldownProgress>
  busy: boolean
  onPreviewCost: (cost: number) => void
  onTriggerConfirmed: () => void
}) {
  const { t } = useI18n()
  const [holdProgress, setHoldProgress] = useState(0)
  const [holding, setHolding] = useState(false)
  const holdStartRef = useRef<number | null>(null)
  const rafRef = useRef<number | null>(null)
  const triggeredRef = useRef(false)

  const targetHoldMs = action.hold_ms > 0 ? action.hold_ms : HOLD_CONFIRM_MS
  const holdSecLabel = (targetHoldMs / 1000).toFixed(1)
  const disabled = !canAfford || cooldown.active || busy

  const cancelHold = () => {
    setHolding(false)
    setHoldProgress(0)
    holdStartRef.current = null
    if (rafRef.current !== null) {
      cancelAnimationFrame(rafRef.current)
      rafRef.current = null
    }
  }

  useEffect(() => {
    return () => {
      if (rafRef.current !== null) {
        cancelAnimationFrame(rafRef.current)
      }
    }
  }, [])

  const startHold = () => {
    if (disabled) return
    triggeredRef.current = false
    setHolding(true)
    holdStartRef.current = performance.now()

    const step = (now: number) => {
      if (holdStartRef.current === null) return
      const elapsed = now - holdStartRef.current
      const progress = Math.min(1, elapsed / targetHoldMs)
      setHoldProgress(progress)

      if (progress >= 1 && !triggeredRef.current) {
        triggeredRef.current = true
        cancelHold()
        onTriggerConfirmed()
        return
      }
      rafRef.current = requestAnimationFrame(step)
    }

    rafRef.current = requestAnimationFrame(step)
  }

  const radius = 17
  const circumference = 2 * Math.PI * radius
  const dashOffset = circumference * (1 - holdProgress)

  return (
    <div className="tier-3-destructive-zone">
      <div className="tier-header-row">
        <span className="tier-badge tier-3">{t('tier3Badge')}</span>
        <span className="tier-hint">
          {device.state.isolated
            ? t('tierRestoreHint', { sec: holdSecLabel })
            : t('tierHoldHint', { sec: holdSecLabel })}
        </span>
      </div>

      <button
        type="button"
        className={`signal-action-btn tier-3-btn ${holding ? 'is-holding' : ''} ${disabled ? 'is-disabled' : ''}`}
        data-testid={`action-btn-${action.id}`}
        data-tier={String(action.tier)}
        data-hold-ms={String(targetHoldMs)}
        disabled={disabled}
        onPointerEnter={() => onPreviewCost(action.ram_cost)}
        onPointerLeave={() => {
          onPreviewCost(0)
          if (holding) cancelHold()
        }}
        onPointerDown={startHold}
        onPointerUp={cancelHold}
        onPointerCancel={cancelHold}
        onKeyDown={(e) => {
          if ((e.key === 'Enter' || e.key === ' ') && !e.repeat) {
            e.preventDefault()
            startHold()
          }
        }}
        onKeyUp={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            cancelHold()
          }
        }}
        onFocus={() => onPreviewCost(action.ram_cost)}
        onBlur={() => {
          onPreviewCost(0)
          cancelHold()
        }}
        aria-label={`${action.label}, ${action.ram_cost} RAM, ${t('tierHoldHint', { sec: holdSecLabel })}`}
      >
        <div className="hold-progress-fill" style={{ transform: `scaleX(${holdProgress})` }} />

        <div className="action-main">
          <div className="action-title-row">
            <span className="action-label">
              {device.state.isolated ? t('actionRestoreNode') : action.label}
            </span>
            <span className="ram-cost-pill tier-3">{action.ram_cost} RAM</span>
          </div>
          <span className="action-desc">
            {holding
              ? t('actionBreaching', { pct: Math.round(holdProgress * 100) })
              : action.description || t('tierHoldHint', { sec: holdSecLabel })}
          </span>
        </div>

        <div className="action-right-slot">
          {cooldown.active ? (
            <CooldownRing ratioRemaining={cooldown.ratioRemaining} label={cooldown.remainingSecLabel} />
          ) : (
            <div className={`hold-ring-wrap ${holding ? 'is-breaching' : ''}`} data-testid="hold-confirm-ring">
              <svg width="46" height="46" viewBox="0 0 46 46" aria-hidden="true">
                {/* Outer Kiroshi tactical dashed breach ring */}
                <circle
                  cx="23"
                  cy="23"
                  r="21"
                  className="breach-outer-arc"
                  strokeWidth="1.2"
                  strokeDasharray="6 4"
                  fill="none"
                />
                <circle cx="23" cy="23" r={radius} className="hold-ring-track" strokeWidth="3" fill="none" />
                <circle
                  cx="23"
                  cy="23"
                  r={radius}
                  className="hold-ring-progress"
                  strokeWidth="3.4"
                  fill="none"
                  strokeDasharray={circumference}
                  strokeDashoffset={dashOffset}
                  transform="rotate(-90 23 23)"
                />
              </svg>
              <span className="hold-ring-icon">
                <ShieldWarnIcon size={16} />
              </span>
            </div>
          )}
        </div>
      </button>
    </div>
  )
}

export function SignalActionDeck({
  device,
  ram,
  deckRef,
  onExecuteAction,
  onCloseDeck,
  onOpenProtocolHubs,
  latestEvent,
  errorBanner,
  busyActionId,
}: SignalActionDeckProps) {
  const { t } = useI18n()
  const [previewCost, setPreviewCost] = useState(0)
  const ramCells = buildRamCells(ram, previewCost)

  const confirmActions = device.actions.filter((a) => a.requires_confirm || a.tier === 3)
  const tier1Actions = device.actions.filter((a) => !a.requires_confirm && a.tier === 1)
  const tier2Actions = device.actions.filter((a) => !a.requires_confirm && a.tier === 2)

  const gazeDropEligible = isGazeDropEligible(device)

  const renderStandardAction = (action: SignalAction) => {
    const cooldown = getCooldownProgress(action)
    const canAfford = ram.available_int >= action.ram_cost
    const busy = busyActionId === action.id
    const disabled = !canAfford || cooldown.active || busy

    return (
      <button
        key={action.id}
        type="button"
        className={`signal-action-btn tier-${action.tier}-btn ${disabled ? 'is-disabled' : ''}`}
        data-testid={`action-btn-${action.id}`}
        data-tier={String(action.tier)}
        disabled={disabled}
        onPointerEnter={() => setPreviewCost(action.ram_cost)}
        onPointerLeave={() => setPreviewCost(0)}
        onFocus={() => setPreviewCost(action.ram_cost)}
        onBlur={() => setPreviewCost(0)}
        onClick={() => onExecuteAction(device.id, action, false)}
        aria-label={`${action.label}, Tier ${action.tier}, ${action.ram_cost} RAM`}
      >
        <div className="action-tile-top">
          <span className="action-label">{action.label}</span>
        </div>

        <div className="action-tile-bottom">
          <span className={`ram-cost-pill tier-${action.tier}`}>{action.ram_cost} RAM</span>
          <div className="action-right-slot">
            {cooldown.active ? (
              <CooldownRing ratioRemaining={cooldown.ratioRemaining} label={cooldown.remainingSecLabel} />
            ) : (
              <span className="exec-chevron">
                {busy ? t('actionBusy') : canAfford ? t('actionExec') : t('actionLowRam')}
              </span>
            )}
          </div>
        </div>
      </button>
    )
  }

  return (
    <section
      ref={deckRef}
      className="signal-action-deck glass-hud"
      data-testid="signal-action-deck"
      enable-xr
      aria-label={t('deckAriaLabel', { name: device.name })}
    >
      <div className="deck-header">
        <div className="deck-header-main">
          <div className="deck-eyebrow">{t('deckEyebrow')}</div>
          <h2 className="deck-title">{device.name}</h2>
          {gazeDropEligible && (
            <a
              className="deck-gazedrop-pill"
              data-testid="deck-gazedrop-link"
              href={buildGazeDropBeamUrl(device)}
            >
              <BeamIcon size={13} />
              <span>{t('feedGazeDropBtn')}</span>
            </a>
          )}
        </div>
        <button
          type="button"
          className="deck-close-btn"
          data-testid="deck-close-btn"
          onClick={onCloseDeck}
          aria-label={t('deckCloseAria')}
        >
          {t('deckClose')}
        </button>
      </div>

      {/* Segmented Tactical RAM Budget Gauge */}
      <div className="ram-gauge-card" data-testid="ram-budget-gauge">
        <div className="ram-gauge-top">
          <span className="ram-gauge-label">{t('ramBudgetLabel')}</span>
          <span className="ram-gauge-value" data-testid="ram-budget-value">
            {ram.available_int}/{ram.max} RAM
          </span>
        </div>
        <div
          className="ram-cells-track"
          role="meter"
          aria-valuenow={ram.available_int}
          aria-valuemin={0}
          aria-valuemax={ram.max}
          aria-label={t('ramBudgetLabel')}
        >
          {ramCells.map((cell) => (
            <div key={cell.index} className={`ram-cell state-${cell.state}`}>
              <div
                className="ram-cell-fill"
                style={{ transform: `scaleY(${cell.fillFraction})` }}
              />
            </div>
          ))}
        </div>
        <div className="ram-gauge-meta">
          <span>{t('ramRechargeUnit', { rate: ram.recharge_per_sec.toFixed(1) })}</span>
          <span>
            {previewCost > 0
              ? previewCost > ram.available_int
                ? t('ramNeed', { cost: previewCost })
                : t('ramCostPreview', { cost: previewCost })
              : t('ramReady')}
          </span>
        </div>
      </div>

      {/* Tier 1, Tier 2 & Hold-to-Breach Actions */}
      <div className="deck-tiers-scroll">
        {device.actions.length === 0 ? (
          <div className="deck-empty-actions" data-testid="deck-empty-actions">
            <div className="deck-empty-title">{t('actionEmptyTitle')}</div>
            <p className="deck-empty-desc">
              {device.pairing_hint || t('actionEmptyDesc')}
            </p>
            <button
              type="button"
              className="spatial-cta-btn"
              onClick={() => onOpenProtocolHubs(device)}
            >
              {t('actionOpenHubsBtn')}
            </button>
          </div>
        ) : (
          <>
            {tier1Actions.length > 0 && (
              <div className="tier-group">
                <div className="tier-header-row">
                  <span className="tier-badge tier-1">{t('tier1Badge')}</span>
                  <span className="tier-hint">2 RAM</span>
                </div>
                <div className="tier-actions-list">{tier1Actions.map(renderStandardAction)}</div>
              </div>
            )}

            {tier2Actions.length > 0 && (
              <div className="tier-group">
                <div className="tier-header-row">
                  <span className="tier-badge tier-2">{t('tier2Badge')}</span>
                  <span className="tier-hint">4 RAM</span>
                </div>
                <div className="tier-actions-list">{tier2Actions.map(renderStandardAction)}</div>
              </div>
            )}

            {confirmActions.map((action) => (
              <HoldConfirmActionCard
                key={action.id}
                action={action}
                device={device}
                canAfford={ram.available_int >= action.ram_cost}
                cooldown={getCooldownProgress(action)}
                busy={busyActionId === action.id}
                onPreviewCost={setPreviewCost}
                onTriggerConfirmed={() => onExecuteAction(device.id, action, true)}
              />
            ))}
          </>
        )}
      </div>

      {/* Execution status readout */}
      {(errorBanner || latestEvent) && (
        <div
          className={`deck-result-bar ${errorBanner ? 'is-error' : 'is-ok'}`}
          data-testid="deck-result-bar"
          role="status"
        >
          {errorBanner ? (
            <span>{errorBanner}</span>
          ) : (
            latestEvent && (
              <span>
                <strong>{latestEvent.label}:</strong> {latestEvent.output}
              </span>
            )
          )}
        </div>
      )}
    </section>
  )
}
