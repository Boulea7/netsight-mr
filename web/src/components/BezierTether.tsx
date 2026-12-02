import type { AcquisitionPhase, AestheticTheme, DeviceNode } from '../protocol/types'

export interface TetherAnchorPoints {
  origin: { x: number; y: number }
  feedTarget: { x: number; y: number } | null
  deckTarget: { x: number; y: number } | null
  width: number
  height: number
}

interface BezierTetherProps {
  points: TetherAnchorPoints | null
  device: DeviceNode | null
  phase: AcquisitionPhase
  theme: AestheticTheme
  pulseActionId: string | null
}

function buildCubicPath(
  from: { x: number; y: number },
  to: { x: number; y: number },
  archBias: number,
): { d: string; mid: { x: number; y: number } } {
  const dx = to.x - from.x
  const dy = to.y - from.y
  const c1x = from.x + dx * 0.42
  const c1y = from.y + dy * 0.08 + archBias
  const c2x = from.x + dx * 0.62
  const c2y = to.y - dy * 0.12 - archBias * 0.45

  // Point along cubic Bezier at t = 0.62 (clean open corridor near deck entry)
  const t = 0.62
  const mt = 1 - t
  const midX =
    mt * mt * mt * from.x +
    3 * mt * mt * t * c1x +
    3 * mt * t * t * c2x +
    t * t * t * to.x
  const midY =
    mt * mt * mt * from.y +
    3 * mt * mt * t * c1y +
    3 * mt * t * t * c2y +
    t * t * t * to.y

  return {
    d: `M ${from.x.toFixed(1)} ${from.y.toFixed(1)} C ${c1x.toFixed(1)} ${c1y.toFixed(1)}, ${c2x.toFixed(1)} ${c2y.toFixed(1)}, ${to.x.toFixed(1)} ${to.y.toFixed(1)}`,
    mid: { x: midX, y: midY },
  }
}

export function BezierTether({ points, device, phase, theme, pulseActionId }: BezierTetherProps) {
  const isActive = Boolean(points && device && (phase === 'LOCKED' || phase === 'DECK_OPEN'))
  if (!isActive || !points || !device) {
    return null
  }

  const primaryColor = theme === 'cyber-optics' ? '#36e5ff' : '#008cc8'
  const accentColor =
    device.status === 'isolated'
      ? '#ff4b6e'
      : theme === 'cyber-optics'
        ? '#ffae2b'
        : '#0ca678'

  const feedCurve = points.feedTarget ? buildCubicPath(points.origin, points.feedTarget, -26) : null
  const deckCurve = points.deckTarget ? buildCubicPath(points.origin, points.deckTarget, 22) : null

  return (
    <svg
      className={`bezier-tether-layer ${pulseActionId ? 'is-pulsing' : ''}`}
      data-testid="bezier-tether"
      data-tether-active="true"
      width={points.width}
      height={points.height}
      viewBox={`0 0 ${Math.max(1, points.width)} ${Math.max(1, points.height)}`}
      aria-hidden="true"
    >
      <defs>
        <filter id="netsight-tether-glow" x="-25%" y="-25%" width="150%" height="150%">
          <feGaussianBlur stdDeviation="4.5" result="blur" />
          <feMerge>
            <feMergeNode in="blur" />
            <feMergeNode in="SourceGraphic" />
          </feMerge>
        </filter>
        <linearGradient id="netsight-feed-grad" x1="0%" y1="0%" x2="100%" y2="0%">
          <stop offset="0%" stopColor={accentColor} stopOpacity="0.95" />
          <stop offset="100%" stopColor={primaryColor} stopOpacity="0.95" />
        </linearGradient>
        <linearGradient id="netsight-deck-grad" x1="0%" y1="0%" x2="100%" y2="0%">
          <stop offset="0%" stopColor={primaryColor} stopOpacity="0.95" />
          <stop offset="100%" stopColor={accentColor} stopOpacity="0.95" />
        </linearGradient>
      </defs>

      {/* Branch A: Locked Device -> Floating Live Screen Feed */}
      {feedCurve && points.feedTarget && (
        <g className="tether-branch">
          <path
            d={feedCurve.d}
            fill="none"
            stroke={primaryColor}
            strokeWidth={pulseActionId ? 8 : 5.5}
            strokeOpacity="0.24"
            filter="url(#netsight-tether-glow)"
          />
          <path
            data-testid="tether-path-feed"
            d={feedCurve.d}
            fill="none"
            stroke="url(#netsight-feed-grad)"
            strokeWidth="2.2"
            strokeLinecap="round"
          />
          <path
            className="tether-signal-packets"
            d={feedCurve.d}
            fill="none"
            stroke={theme === 'cyber-optics' ? '#e8fbff' : '#00b4ff'}
            strokeWidth="2.8"
            strokeDasharray="10 28"
            strokeLinecap="round"
          />
          <circle cx={points.feedTarget.x} cy={points.feedTarget.y} r="5" fill={primaryColor} />
          <circle
            cx={points.feedTarget.x}
            cy={points.feedTarget.y}
            r="9.5"
            fill="none"
            stroke={primaryColor}
            strokeWidth="1.3"
            strokeOpacity="0.55"
          />
        </g>
      )}

      {/* Branch B: Locked Device -> Tiered Signal Action Deck */}
      {deckCurve && points.deckTarget && (
        <g className="tether-branch">
          <path
            d={deckCurve.d}
            fill="none"
            stroke={accentColor}
            strokeWidth={pulseActionId ? 9 : 6}
            strokeOpacity="0.22"
            filter="url(#netsight-tether-glow)"
          />
          <path
            data-testid="tether-path-deck"
            d={deckCurve.d}
            fill="none"
            stroke="url(#netsight-deck-grad)"
            strokeWidth="2.4"
            strokeLinecap="round"
          />
          <path
            className="tether-signal-packets is-fast"
            d={deckCurve.d}
            fill="none"
            stroke={accentColor}
            strokeWidth="3.2"
            strokeDasharray="14 34"
            strokeLinecap="round"
          />
          <circle cx={points.deckTarget.x} cy={points.deckTarget.y} r="5.2" fill={accentColor} />
          <circle
            cx={points.deckTarget.x}
            cy={points.deckTarget.y}
            r="10"
            fill="none"
            stroke={accentColor}
            strokeWidth="1.4"
            strokeOpacity="0.55"
          />

          {/* Mid-span telemetry callout */}
          <g transform={`translate(${deckCurve.mid.x.toFixed(1)}, ${(deckCurve.mid.y - 12).toFixed(1)})`}>
            <rect
              x="-66"
              y="-12"
              width="132"
              height="24"
              rx="12"
              fill={theme === 'cyber-optics' ? 'rgba(9, 16, 26, 0.86)' : 'rgba(240, 247, 253, 0.9)'}
              stroke={accentColor}
              strokeOpacity="0.55"
              strokeWidth="1"
            />
            <text
              x="0"
              y="4"
              textAnchor="middle"
              fontSize="11"
              fontWeight="600"
              fontFamily="var(--font-mono)"
              fill={theme === 'cyber-optics' ? '#e6f7ff' : '#0f2236'}
            >
              {pulseActionId
                ? `TX // ${pulseActionId.toUpperCase()}`
                : `LINK ${device.latency_ms.toFixed(1)}ms · ${device.signal_strength}dBm`}
            </text>
          </g>
        </g>
      )}

      {/* Origin lock socket ring on the physical device */}
      <g>
        <circle
          cx={points.origin.x}
          cy={points.origin.y}
          r="11"
          fill="none"
          stroke={accentColor}
          strokeWidth="1.5"
          strokeDasharray="5 4"
        />
        <circle cx={points.origin.x} cy={points.origin.y} r="5.5" fill={accentColor} />
      </g>
    </svg>
  )
}
