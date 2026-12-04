import {
  clearStoredBridgeSession, DEFAULT_BRIDGE_URL, loadStoredBridgeSession,
  STORAGE_BRIDGE_URL_KEY,
} from './client'

export { DEFAULT_BRIDGE_URL }
export interface HostSession { baseUrl: string; token: string; scopes?: string[] }
export interface ComputerReadings {
  name: string
  model: string
  system: string
  cpu: number | null
  memory: number | null
  gpu: number | null
  usedGB: number | null
  totalGB: number | null
}

export type HostSample = { id: number; time: Date; data: ComputerReadings } | { id: number; time: Date; data: null }

let sampleSequence = 0

/** Builds a uniquely identified sample so table rows keep stable keys across prepends. */
export function makeHostSample(data: ComputerReadings | null): HostSample {
  sampleSequence += 1
  return { id: sampleSequence, time: new Date(), data }
}

export function withHostSample(history: HostSample[], next: HostSample): HostSample[] {
  if (next.data === null && history[0]?.data === null) return history
  return [next, ...history.slice(0, 11)]
}

/** HTTP error carrying the bridge machine-readable error code (e.g. insufficient_scope). */
export class HostHttpError extends Error {
  constructor(readonly status: number, readonly code?: string, message?: string) {
    super(message ?? 'Companion returned HTTP ' + status)
    this.name = 'HostHttpError'
  }
}

/** The pairing response explicitly granted scopes that cannot read the host panel. */
export class HostScopeMismatchError extends Error {
  constructor(readonly scopes: string[]) {
    super('Pairing response does not include host:read')
    this.name = 'HostScopeMismatchError'
  }
}

export const HOST_READ_SCOPE = 'host:read'
/** Old companions granted the broad default set; the bridge honours host reads for telemetry:read too. */
export const LEGACY_HOST_SCOPE = 'telemetry:read'

export type ScopeVerdict = 'host-read' | 'legacy-wide' | 'incompatible'

/**
 * Validates the scopes returned by a pairing response.
 * A missing scopes field means a pre-scope companion: treat it as a legacy wide token.
 */
export function classifyScopes(scopes: unknown): { verdict: ScopeVerdict; scopes?: string[] } {
  if (!Array.isArray(scopes)) return { verdict: 'legacy-wide' }
  const list = scopes.filter((scope): scope is string => typeof scope === 'string')
  if (list.includes(HOST_READ_SCOPE)) return { verdict: 'host-read', scopes: list }
  if (list.includes(LEGACY_HOST_SCOPE)) return { verdict: 'legacy-wide', scopes: list }
  return { verdict: 'incompatible', scopes: list }
}

export function sessionScopeVerdict(session: HostSession): ScopeVerdict {
  return classifyScopes(session.scopes).verdict
}

function bareAuthorityHost(input: string): string {
  const authority = input.split(/[/?#]/)[0]
  if (authority.startsWith('[')) {
    const end = authority.indexOf(']')
    return end > 0 ? authority.slice(1, end) : authority
  }
  return authority.split(':')[0]
}

function isLoopbackHostname(hostname: string): boolean {
  const host = hostname.toLowerCase()
  return host === 'localhost' || host === '::1' || host === '127.0.0.1' || host.startsWith('127.')
}

export function computerOrigin(input: string): string | null {
  try {
    const trimmed = input.trim()
    // T05 scheme table: a bare loopback address gets http (the adb/ssh reverse
    // tunnel path); every other bare host gets https. Explicit schemes are kept,
    // but plaintext http is only accepted for loopback origins.
    const withScheme = trimmed.includes('://')
      ? trimmed
      : (isLoopbackHostname(bareAuthorityHost(trimmed)) ? 'http://' + trimmed : 'https://' + trimmed)
    const url = new URL(withScheme)
    if (url.username || url.password || url.pathname !== '/' || url.search || url.hash) return null
    const local = isLoopbackHostname(url.hostname.replace(/^\[|\]$/g, '')) ||
      ['127.0.0.1', '[::1]', 'localhost'].includes(url.hostname)
    if (url.protocol !== 'https:' && !(url.protocol === 'http:' && local)) return null
    return url.origin
  } catch { return null }
}

/**
 * Masks a companion address for the Settings screen (DoD14): loopback origins
 * are shown verbatim (they identify no machine), while remote host labels are
 * masked but the TLD and explicit port are kept so multiple computers stay
 * distinguishable.
 */
export function maskHostAddress(baseUrl: string): string {
  try {
    const url = new URL(baseUrl)
    const bareHost = url.hostname.replace(/^\[|\]$/g, '')
    if (isLoopbackHostname(bareHost)) return url.host
    const maskedLabels = url.hostname.split('.').map((label, index, labels) => {
      // Keep the TLD visible so hosts remain distinguishable; mask every other
      // label by its first character plus bullets.
      if (index === labels.length - 1 && labels.length > 1) return label
      return label[0] + '•••'
    })
    const host = maskedLabels.join('.')
    return url.port ? `${host}:${url.port}` : host
  } catch {
    return '•••'
  }
}

const hostSessionKey = 'netsight_host_session_v2'
const legacyHostSessionKey = 'netsight_host_session_v1'
// Memory fallback for environments where sessionStorage is blocked (private mode, some WebViews).
const memorySessionStore = new Map<string, string>()

function readSessionRaw(): string | null {
  try {
    const area = globalThis.sessionStorage
    if (area && typeof area.getItem === 'function') {
      const value = area.getItem(hostSessionKey)
      if (value != null) return value
    }
  } catch { /* fall through to the in-memory copy */ }
  return memorySessionStore.get(hostSessionKey) ?? null
}

function writeSessionRaw(value: string): void {
  let persisted = false
  try {
    const area = globalThis.sessionStorage
    if (area && typeof area.setItem === 'function') {
      area.setItem(hostSessionKey, value)
      persisted = true
    }
  } catch { /* storage unavailable; keep the session in memory for this tab */ }
  if (!persisted) memorySessionStore.set(hostSessionKey, value)
}

function removeSessionRaw(): void {
  try { globalThis.sessionStorage?.removeItem(hostSessionKey) } catch { /* ignore */ }
  memorySessionStore.delete(hostSessionKey)
}

function parseStoredSession(json: string): HostSession | null {
  try {
    const value = JSON.parse(json) as unknown
    if (!record(value) || typeof value.baseUrl !== 'string' || typeof value.token !== 'string') return null
    const baseUrl = computerOrigin(value.baseUrl)
    if (!baseUrl || !value.token.trim()) return null
    // Re-validate scopes on migration: a session that can never read the host panel is dropped.
    const scopeInfo = classifyScopes(value.scopes)
    if (scopeInfo.verdict === 'incompatible') return null
    const session: HostSession = { baseUrl, token: value.token.trim() }
    if (scopeInfo.scopes) session.scopes = scopeInfo.scopes
    return session
  } catch { return null }
}

export function restoreHostSession(): HostSession | null {
  try {
    const current = readSessionRaw()
    if (current) return parseStoredSession(current)
    // Migrate the previous localStorage panel format once.
    const previous = localStorage.getItem(legacyHostSessionKey)
    if (previous) {
      const migrated = parseStoredSession(previous)
      if (migrated) {
        writeSessionRaw(JSON.stringify(migrated))
        return migrated
      }
    }
    // The oldest storage format used two keys. Never send an orphaned token to an assumed host.
    if (!localStorage.getItem(STORAGE_BRIDGE_URL_KEY)) return null
    const legacy = loadStoredBridgeSession()
    if (typeof legacy.baseUrl !== 'string' || typeof legacy.token !== 'string' || !legacy.token.trim()) return null
    const baseUrl = computerOrigin(legacy.baseUrl)
    if (!baseUrl) return null
    const migrated: HostSession = { baseUrl, token: legacy.token.trim() }
    writeSessionRaw(JSON.stringify(migrated))
    return migrated
  } catch { return null }
}

export function rememberHostSession(session: HostSession): void {
  writeSessionRaw(JSON.stringify(session))
  try { localStorage.removeItem(legacyHostSessionKey) } catch { /* optional */ }
  clearStoredBridgeSession()
}

export function forgetHostSession(session: HostSession): void {
  try {
    // Other tabs may have paired another computer while this request was in flight.
    const stored = restoreHostSession()
    if (stored && (stored.baseUrl !== session.baseUrl || stored.token !== session.token)) return
    removeSessionRaw()
    try { localStorage.removeItem(legacyHostSessionKey) } catch { /* optional */ }
    clearStoredBridgeSession()
  } catch { /* The local UI can disconnect even when storage is unavailable. */ }
}

/**
 * Best-effort server-side revocation (T01 `POST /api/v1/pair/revoke`).
 * The local unpair flow must clear its own state even when this call fails.
 */
export async function revokeHostSession(session: HostSession, signal?: AbortSignal): Promise<void> {
  const origin = computerOrigin(session.baseUrl)
  if (!origin || !session.token) return
  try {
    await readJSON(origin, '/api/v1/pair/revoke', {
      method: 'POST',
      headers: { Authorization: 'Bearer ' + session.token, 'Content-Type': 'application/json' },
      body: '{}',
    }, signal, 4_000)
  } catch {
    // Revocation is best-effort; the token expires server-side at its session TTL regardless.
  }
}

/**
 * Probes the companion health endpoint before the main pairing CTA (T05).
 * Any HTTP response means the headset-to-computer channel reaches the bridge;
 * a network failure or timeout means the channel is missing.
 */
export async function probeCompanion(baseUrl: string, timeoutMs = 2_000, signal?: AbortSignal): Promise<boolean> {
  const origin = computerOrigin(baseUrl)
  if (!origin) return false
  const controller = new AbortController()
  const abort = () => controller.abort()
  if (signal?.aborted) controller.abort()
  signal?.addEventListener('abort', abort, { once: true })
  const timeout = setTimeout(abort, timeoutMs)
  try {
    const response = await fetch(origin + '/api/v1/health', {
      signal: controller.signal, credentials: 'omit', cache: 'no-store', redirect: 'error',
    })
    return response.status > 0
  } catch {
    return false
  } finally {
    clearTimeout(timeout)
    signal?.removeEventListener('abort', abort)
  }
}

async function readJSON(origin: string, path: string, init: RequestInit, signal?: AbortSignal, timeoutMs = 7_000): Promise<unknown> {
  const controller = new AbortController()
  const abort = () => controller.abort()
  if (signal?.aborted) controller.abort()
  signal?.addEventListener('abort', abort, { once: true })
  const timeout = setTimeout(abort, timeoutMs)
  try {
    const response = await fetch(origin + path, {
      ...init, signal: controller.signal, credentials: 'omit', cache: 'no-store', redirect: 'error',
    })
    if (!response.ok) {
      let code: string | undefined
      let detailMessage: string | undefined
      try {
        const body = await response.json() as unknown
        if (record(body)) {
          if (typeof body.error === 'string') code = body.error
          if (typeof body.message === 'string') detailMessage = body.message
        }
      } catch { /* Error responses may use a non-JSON body. */ }
      throw new HostHttpError(response.status, code, detailMessage)
    }
    return await response.json()
  } finally {
    clearTimeout(timeout)
    signal?.removeEventListener('abort', abort)
  }
}

function record(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export async function pairComputer(baseUrl: string, code: string | null, signal?: AbortSignal): Promise<HostSession> {
  const origin = computerOrigin(baseUrl)
  if (!origin || (code === null && origin !== DEFAULT_BRIDGE_URL)) throw new TypeError('Invalid companion address')
  if (code !== null && !/^[0-9]{6}$/.test(code)) throw new TypeError('Invalid pairing code')
  const result = await readJSON(origin, code === null ? '/api/v1/pair/auto' : '/api/v1/pair/claim', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ client_name: 'NetSight WebSpatial', platform: 'webspatial', code: code ?? undefined, host_only: true }),
  }, signal)
  if (!record(result) || typeof result.token !== 'string' || !result.token.trim()) throw new TypeError('Invalid pairing response')
  const scopeInfo = classifyScopes(result.scopes)
  if (scopeInfo.verdict === 'incompatible') throw new HostScopeMismatchError(scopeInfo.scopes ?? [])
  const session: HostSession = { baseUrl: origin, token: result.token.trim() }
  if (scopeInfo.scopes) session.scopes = scopeInfo.scopes
  return session
}

const measured = (value: unknown): number | null =>
  typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null
const percent = (value: unknown): number | null => {
  const number = measured(value)
  return number !== null && number <= 100 ? number : null
}

export function parseComputerReadings(value: unknown): ComputerReadings {
  if (!record(value) || !record(value.host)) throw new TypeError('Missing host readings')
  const host = value.host
  // The released companion returned an all-zero memory total on unsupported Windows hosts.
  const missingWindowsSensors = typeof host.os === 'string' && host.os.split('/')[0].toLowerCase() === 'windows' &&
    host.cpu_percent === 0 && host.ram_percent === 0 && host.ram_total_gb === 0
  const hasCpu = typeof host.cpu_available === 'boolean' ? host.cpu_available : !missingWindowsSensors
  const hasMemory = typeof host.ram_available === 'boolean' ? host.ram_available : !missingWindowsSensors
  return {
    name: typeof host.hostname === 'string' ? host.hostname : '',
    model: typeof host.model === 'string' ? host.model : '',
    system: typeof host.os === 'string' ? host.os : '',
    cpu: hasCpu ? percent(host.cpu_percent) : null, memory: hasMemory ? percent(host.ram_percent) : null,
    gpu: host.gpu_available === false ? null : percent(host.gpu_percent),
    usedGB: hasMemory ? measured(host.ram_used_gb) : null, totalGB: hasMemory ? measured(host.ram_total_gb) : null,
  }
}

export async function readComputer(session: HostSession, legacy: boolean, signal?: AbortSignal) {
  const origin = computerOrigin(session.baseUrl)
  if (!origin || !session.token) throw new TypeError('Invalid pairing')
  const read = (path: string) => readJSON(origin, path, { headers: { Authorization: 'Bearer ' + session.token } }, signal)
  async function readHostIfAvailable(): Promise<ComputerReadings | null> {
    try {
      return parseComputerReadings(await read('/api/v1/host'))
    } catch (error) {
      if (!(error instanceof HostHttpError) || error.status !== 404) throw error
      return null
    }
  }
  if (!legacy) {
    const host = await readHostIfAvailable()
    if (host) return { host, legacy: false }
  }
  try {
    // The v0.2 companion embeds its own host readings in this authenticated response.
    return { host: parseComputerReadings(await read('/api/v1/devices')), legacy: true }
  } catch (error) {
    if (!legacy || !(error instanceof HostHttpError) || (error.status !== 403 && error.status !== 404)) throw error
    const host = await readHostIfAvailable()
    if (!host) throw error
    return { host, legacy: false }
  }
}
