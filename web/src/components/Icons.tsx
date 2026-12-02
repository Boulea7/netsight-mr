import type { DeviceKind } from '../protocol/types'

interface IconProps {
  size?: number
  className?: string
}

export function DeviceKindIcon({ kind, size = 22, className }: { kind: DeviceKind } & IconProps) {
  switch (kind) {
    case 'workstation':
      return (
        <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
          <rect x="2.5" y="4" width="19" height="12.5" rx="2.2" stroke="currentColor" strokeWidth="1.75" />
          <path d="M8.5 20h7M12 16.5V20" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
          <path d="M6.5 9.5l2.2 1.8-2.2 1.8M11 13h4.5" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      )
    case 'media':
      return (
        <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
          <rect x="3" y="5" width="18" height="14" rx="2.5" stroke="currentColor" strokeWidth="1.75" />
          <path d="M7.5 14.5v-5M10.5 15.5v-7M13.5 13.5v-3M16.5 15v-6" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
        </svg>
      )
    case 'smart_node':
      return (
        <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
          <path d="M12 3.5a5.5 5.5 0 0 0-3.3 9.9c.7.5 1.1 1.3 1.1 2.1v.5h4.4v-.5c0-.8.4-1.6 1.1-2.1A5.5 5.5 0 0 0 12 3.5Z" stroke="currentColor" strokeWidth="1.75" strokeLinejoin="round" />
          <path d="M9.8 19h4.4M10.6 21.2h2.8" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
        </svg>
      )
    case 'camera':
      return (
        <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
          <rect x="2.5" y="6.5" width="14" height="11" rx="2.2" stroke="currentColor" strokeWidth="1.75" />
          <path d="M16.5 10l5-2.5v9l-5-2.5" stroke="currentColor" strokeWidth="1.75" strokeLinejoin="round" />
          <circle cx="9.5" cy="12" r="2.4" stroke="currentColor" strokeWidth="1.6" />
        </svg>
      )
  }
}

export function ReticleIcon({ size = 22, className }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
      <path d="M4 8V5a1 1 0 0 1 1-1h3M16 4h3a1 1 0 0 1 1 1v3M20 16v3a1 1 0 0 1-1 1h-3M8 20H5a1 1 0 0 1-1-1v-3" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
      <circle cx="12" cy="12" r="3" stroke="currentColor" strokeWidth="1.7" />
      <circle cx="12" cy="12" r="0.9" fill="currentColor" />
    </svg>
  )
}

export function SignalsIcon({ size = 22, className }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
      <path d="M3.5 12h4l2.2-6 4.1 12 2.5-6h4.2" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}

export function BridgeIcon({ size = 22, className }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
      <circle cx="6" cy="12" r="2.75" stroke="currentColor" strokeWidth="1.75" />
      <circle cx="18" cy="6.5" r="2.75" stroke="currentColor" strokeWidth="1.75" />
      <circle cx="18" cy="17.5" r="2.75" stroke="currentColor" strokeWidth="1.75" />
      <path d="M8.5 10.9l6.8-3.2M8.5 13.1l6.8 3.2" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
    </svg>
  )
}

export function ThemeIcon({ size = 20, className }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
      <circle cx="12" cy="12" r="8.5" stroke="currentColor" strokeWidth="1.75" />
      <path d="M12 3.5a8.5 8.5 0 0 1 0 17V3.5Z" fill="currentColor" fillOpacity="0.85" />
    </svg>
  )
}

export function AudioIcon({ enabled, size = 20, className }: { enabled: boolean } & IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
      <path d="M4.5 9.5h3.5l4.8-3.8v12.6L8 14.5H4.5v-5Z" stroke="currentColor" strokeWidth="1.75" strokeLinejoin="round" />
      {enabled ? (
        <>
          <path d="M16.2 9.2a4.3 4.3 0 0 1 0 5.6" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
          <path d="M18.9 6.8a7.8 7.8 0 0 1 0 10.4" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
        </>
      ) : (
        <path d="M16 9.5l5 5M21 9.5l-5 5" stroke="currentColor" strokeWidth="1.75" strokeLinecap="round" />
      )}
    </svg>
  )
}

export function ShieldWarnIcon({ size = 18, className }: IconProps) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" className={className} aria-hidden="true">
      <path d="M12 3l7.5 3.2v5.3c0 4.6-3.1 8.4-7.5 9.5-4.4-1.1-7.5-4.9-7.5-9.5V6.2L12 3Z" stroke="currentColor" strokeWidth="1.75" strokeLinejoin="round" />
      <path d="M12 8.2v4.6M12 16.2h.01" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" />
    </svg>
  )
}
