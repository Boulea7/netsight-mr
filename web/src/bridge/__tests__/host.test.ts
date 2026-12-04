import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  classifyScopes, computerOrigin, forgetHostSession, HostHttpError, HostScopeMismatchError,
  maskHostAddress, pairComputer, probeCompanion, readComputer, rememberHostSession,
  restoreHostSession, revokeHostSession, sessionScopeVerdict,
} from '../host'
import { saveStoredBridgeSession, STORAGE_BRIDGE_TOKEN_KEY } from '../client'

const origin = 'https://my-computer.example'
const session = { baseUrl: origin, token: 'fixture-session' }
const json = (value: unknown, status = 200) =>
  new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } })

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  vi.unstubAllGlobals()
})
afterEach(() => { vi.unstubAllGlobals() })

describe('scope validation (T03 / B2 contract)', () => {
  it('classifies pairing scopes into host-read, legacy-wide and incompatible', () => {
    expect(classifyScopes(['host:read']).verdict).toBe('host-read')
    expect(classifyScopes(['host:read', 'telemetry:read']).verdict).toBe('host-read')
    expect(classifyScopes(['telemetry:read', 'stream:read']).verdict).toBe('legacy-wide')
    expect(classifyScopes([]).verdict).toBe('incompatible')
    expect(classifyScopes(['actions:execute']).verdict).toBe('incompatible')
    // A response without a scopes field comes from a pre-scope companion: legacy wide token.
    expect(classifyScopes(undefined).verdict).toBe('legacy-wide')
    expect(classifyScopes(null).verdict).toBe('legacy-wide')
    expect(sessionScopeVerdict({ ...session, scopes: ['host:read'] })).toBe('host-read')
    expect(sessionScopeVerdict(session)).toBe('legacy-wide')
  })

  it('accepts a host:read pairing response and keeps the scopes', async () => {
    const fetchMock = vi.fn(async () => json({ token: 'new-token', scopes: ['host:read'], session_id: 'sess_1' }))
    vi.stubGlobal('fetch', fetchMock)
    await expect(pairComputer(origin, '123456')).resolves.toEqual({
      baseUrl: origin, token: 'new-token', scopes: ['host:read'],
    })
  })

  it('treats a pairing response without scopes as a legacy session', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ token: 'old-token' })))
    const paired = await pairComputer(origin, '123456')
    expect(paired).toEqual({ baseUrl: origin, token: 'old-token' })
    expect(paired.scopes).toBeUndefined()
  })

  it('accepts the old broad scope set as legacy-wide because the bridge allows host reads', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({
      token: 'wide-token', scopes: ['telemetry:read', 'stream:read', 'actions:execute', 'config:write'],
    })))
    const paired = await pairComputer(origin, '123456')
    expect(paired.scopes).toContain('telemetry:read')
    expect(sessionScopeVerdict(paired)).toBe('legacy-wide')
  })

  it('rejects a pairing response whose scopes cannot read the host panel', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ token: 'nope', scopes: ['actions:execute'] })))
    await expect(pairComputer(origin, '123456')).rejects.toBeInstanceOf(HostScopeMismatchError)
  })

  it('parses the machine-readable error code from a 403 body', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({
      ok: false, error: 'insufficient_scope', message: 'session lacks required scope: host:read',
      required_scope: 'host:read', session_scopes: ['telemetry:read'],
    }, 403)))
    await expect(readComputer(session, false)).rejects.toMatchObject({
      status: 403, code: 'insufficient_scope',
    })
    await expect(readComputer(session, false)).rejects.toBeInstanceOf(HostHttpError)
  })
})

describe('session storage hardening (T03)', () => {
  it('round-trips a scoped session through sessionStorage and keeps it out of localStorage', () => {
    const scoped = { ...session, scopes: ['host:read'] }
    rememberHostSession(scoped)
    expect(restoreHostSession()).toEqual(scoped)
    expect(localStorage.getItem('netsight_host_session_v2')).toBeNull()
    expect(sessionStorage.getItem('netsight_host_session_v2')).toContain('host:read')
  })

  it('migrates the legacy two-key localStorage session on restore', () => {
    saveStoredBridgeSession(origin, session.token)
    expect(restoreHostSession()).toEqual(session)
    // Migration writes the hardened copy to sessionStorage.
    expect(sessionStorage.getItem('netsight_host_session_v2')).toContain('fixture-session')
  })

  it('drops a migrated session whose stored scopes are incompatible', () => {
    sessionStorage.setItem('netsight_host_session_v2', JSON.stringify({
      baseUrl: origin, token: 'bad-scope', scopes: ['actions:execute'],
    }))
    expect(restoreHostSession()).toBeNull()
  })

  it('forget removes the hardened session and the legacy token', () => {
    rememberHostSession(session)
    saveStoredBridgeSession(origin, session.token)
    forgetHostSession(session)
    expect(restoreHostSession()).toBeNull()
    expect(localStorage.getItem(STORAGE_BRIDGE_TOKEN_KEY)).toBeNull()
  })
})

describe('revoke and health probe (T03/T05 seams)', () => {
  it('revoke posts the Bearer token to /api/v1/pair/revoke and never throws', async () => {
    const fetchMock = vi.fn(async () => json({ ok: true, revoked: true, session_id: 'sess_1' }))
    vi.stubGlobal('fetch', fetchMock)
    await expect(revokeHostSession(session)).resolves.toBeUndefined()
    expect(fetchMock).toHaveBeenCalledWith(
      origin + '/api/v1/pair/revoke',
      expect.objectContaining({
        method: 'POST',
        headers: expect.objectContaining({ Authorization: 'Bearer fixture-session' }),
      }),
    )
  })

  it('swallows revoke failures so local unpairing always proceeds', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ ok: false, error: 'unauthorized' }, 401)))
    await expect(revokeHostSession(session)).resolves.toBeUndefined()
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('offline') }))
    await expect(revokeHostSession(session)).resolves.toBeUndefined()
  })

  it('probeCompanion reports reachable for any HTTP response and false for network failure', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => json({ status: 'ok' })))
    await expect(probeCompanion(origin, 50)).resolves.toBe(true)
    vi.stubGlobal('fetch', vi.fn(async () => json({}, 503)))
    await expect(probeCompanion(origin, 50)).resolves.toBe(true)
    vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('connection refused') }))
    await expect(probeCompanion('127.0.0.1:9477', 50)).resolves.toBe(false)
  })

  it('applies the T05 scheme table: bare loopback -> http, bare remote -> https, explicit schemes kept', () => {
    expect(computerOrigin(origin)).toBe(origin)
    expect(computerOrigin('https://my-computer.example')).toBe(origin)
    // Bare loopback hosts and ports get plain http (the reverse-tunnel path).
    expect(computerOrigin('127.0.0.1:9477')).toBe('http://127.0.0.1:9477')
    expect(computerOrigin('127.0.0.1')).toBe('http://127.0.0.1')
    expect(computerOrigin('localhost:9477')).toBe('http://localhost:9477')
    expect(computerOrigin('localhost')).toBe('http://localhost')
    expect(computerOrigin('[::1]:9477')).toBe('http://[::1]:9477')
    expect(computerOrigin('http://127.0.0.1:9477')).toBe('http://127.0.0.1:9477')
    // Bare remote hosts default to https and preserve ports.
    expect(computerOrigin('companion-lan.local')).toBe('https://companion-lan.local')
    expect(computerOrigin('pc.example:9477')).toBe('https://pc.example:9477')
    expect(computerOrigin('https://pc.example:8443')).toBe('https://pc.example:8443')
    // Explicit plaintext to a non-loopback origin stays rejected (secure default).
    expect(computerOrigin('http://my-computer.example')).toBeNull()
    // Paths, queries and credentials are never accepted as an origin.
    expect(computerOrigin(origin + '/other')).toBeNull()
    expect(computerOrigin(origin + '?token=x')).toBeNull()
    expect(computerOrigin('https://user@my-computer.example')).toBeNull()
  })
})

describe('settings address masking (T24 / DoD14)', () => {
  it('shows loopback addresses verbatim including the port', () => {
    expect(maskHostAddress('http://127.0.0.1:9477')).toBe('127.0.0.1:9477')
    expect(maskHostAddress('http://localhost:9477')).toBe('localhost:9477')
    expect(maskHostAddress('http://[::1]:9477')).toBe('[::1]:9477')
  })

  it('masks remote host labels but keeps the TLD and explicit port', () => {
    expect(maskHostAddress('https://my-computer.example')).toBe('m•••.example')
    expect(maskHostAddress('https://pc.example:9477')).toBe('p•••.example:9477')
    expect(maskHostAddress('https://companion-lan.local')).toBe('c•••.local')
  })

  it('returns a neutral mask for unparseable values', () => {
    expect(maskHostAddress('not a url')).toBe('•••')
  })
})
