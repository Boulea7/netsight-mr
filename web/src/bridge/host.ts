import {
  clearStoredBridgeSession, DEFAULT_BRIDGE_URL, loadStoredBridgeSession,
  STORAGE_BRIDGE_URL_KEY,
} from './client'

export { DEFAULT_BRIDGE_URL }
export interface HostSession { baseUrl: string; token: string }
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

export type HostSample = { time: Date; data: ComputerReadings } | { time: Date; data: null }

export function withHostSample(history: HostSample[], next: HostSample): HostSample[] {
  if (next.data === null && history[0]?.data === null) return history
  return [next, ...history.slice(0, 11)]
}

export class HostHttpError extends Error {
  constructor(readonly status: number) { super('Companion returned HTTP ' + status) }
}

export function computerOrigin(input: string): string | null {
  try {
    const url = new URL(input.includes('://') ? input.trim() : 'https://' + input.trim())
    if (url.username || url.password || url.pathname !== '/' || url.search || url.hash) return null
    const local = ['127.0.0.1', '[::1]', 'localhost'].includes(url.hostname)
    if (url.protocol !== 'https:' && !(url.protocol === 'http:' && local)) return null
    return url.origin
  } catch { return null }
}

const hostSessionKey = 'netsight_host_session_v1'

export function restoreHostSession(): HostSession | null {
  try {
    const json = localStorage.getItem(hostSessionKey)
    const value = json ? JSON.parse(json) : loadStoredBridgeSession()
    // The old storage format used two keys. Never send an orphaned token to an assumed host.
    if (!json && !localStorage.getItem(STORAGE_BRIDGE_URL_KEY)) return null
    if (!value || typeof value.baseUrl !== 'string' || typeof value.token !== 'string') return null
    const baseUrl = computerOrigin(value.baseUrl)
    return baseUrl && value.token.trim() ? { baseUrl, token: value.token.trim() } : null
  } catch { return null }
}

export function rememberHostSession(session: HostSession): void {
  try {
    localStorage.setItem(hostSessionKey, JSON.stringify(session))
    clearStoredBridgeSession()
  } catch { /* A private browsing session can keep the pairing in memory. */ }
}

export function forgetHostSession(session: HostSession): void {
  try {
    // Other tabs may have paired another computer while this request was in flight.
    const stored = restoreHostSession()
    if (stored && (stored.baseUrl !== session.baseUrl || stored.token !== session.token)) return
    localStorage.removeItem(hostSessionKey)
    clearStoredBridgeSession()
  } catch { /* The local UI can disconnect even when storage is unavailable. */ }
}

async function readJSON(origin: string, path: string, init: RequestInit, signal?: AbortSignal): Promise<unknown> {
  const controller = new AbortController()
  const abort = () => controller.abort()
  if (signal?.aborted) controller.abort()
  signal?.addEventListener('abort', abort, { once: true })
  const timeout = setTimeout(abort, 7_000)
  try {
    const response = await fetch(origin + path, {
      ...init, signal: controller.signal, credentials: 'omit', cache: 'no-store', redirect: 'error',
    })
    if (!response.ok) throw new HostHttpError(response.status)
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
  return { baseUrl: origin, token: result.token }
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
