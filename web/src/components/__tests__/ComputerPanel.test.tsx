import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ComputerPanel, strings } from '../../ComputerPanel'
import panelCss from '../../styles/computer.css?raw'
import {
  computerOrigin, DEFAULT_BRIDGE_URL, HostHttpError, pairComputer,
  parseComputerReadings, readComputer, restoreHostSession, withHostSample, type HostSample,
} from '../../bridge/host'
import { saveStoredBridgeSession, STORAGE_BRIDGE_TOKEN_KEY } from '../../bridge/client'

const origin = 'https://my-computer.example'
const session = { baseUrl: origin, token: 'fixture-session' }
const payload = { host: { hostname: 'Fixture computer', cpu_percent: 0, ram_percent: 64 } }
const json = (value: unknown, status = 200) =>
  new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } })

beforeEach(() => {
  localStorage.clear()
  sessionStorage.clear()
  Object.defineProperty(document, 'hidden', { configurable: true, value: false })
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

describe('paired computer', () => {
  it('shows the measured tenths on the status and history screens', async () => {
    saveStoredBridgeSession(origin, session.token)
    vi.stubGlobal('fetch', vi.fn(async () => json({ host: {
      hostname: 'Public sample', os: 'windows/amd64', cpu_percent: 0.4, ram_percent: 59.4, ram_used_gb: 18.9, ram_total_gb: 31.8,
    } })))
    render(<ComputerPanel />)
    await screen.findByRole('heading', { name: 'Public sample' })
    expect(screen.getByText('Windows · x64')).toBeVisible()
    expect(screen.getByText('0.4%')).toBeVisible()
    expect(screen.getByText('59.4%')).toBeVisible()
    expect(screen.getByText(/18\.9 GiB/)).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: '最近采样' }))
    expect(screen.getByRole('table')).toHaveTextContent('0.4%59.4%暂无读数')
  })

  it.each([200, 401])('ignores an old HTTP %i arriving after a resumed read', async status => {
    saveStoredBridgeSession(origin, session.token)
    let finish!: (response: Response) => void
    const fetcher = vi.fn()
      .mockImplementationOnce(() => new Promise<Response>(resolve => { finish = resolve }))
      .mockResolvedValueOnce(json(payload))
    vi.stubGlobal('fetch', fetcher)
    render(<ComputerPanel />)
    for (const hidden of [true, false]) {
      Object.defineProperty(document, 'hidden', { configurable: true, value: hidden })
      fireEvent(document, new Event('visibilitychange'))
    }
    await screen.findByRole('heading', { name: 'Fixture computer' })
    await act(async () => finish(json({ host: { hostname: 'Older record', cpu_percent: 98 } }, status)))
    expect(screen.getByRole('heading', { name: 'Fixture computer' })).toBeVisible()
    expect(restoreHostSession()).toEqual(session)
    fireEvent.click(screen.getByRole('button', { name: '最近采样' }))
    expect(screen.getAllByRole('row')).toHaveLength(2)
    expect(screen.getByRole('table')).not.toHaveTextContent('98%')
  })

  it('first launch makes no network request; manual pairing validates the address before sending a code', async () => {
    const fetcher = vi.fn()
    vi.stubGlobal('fetch', fetcher)
    render(<ComputerPanel />)
    expect(screen.getByRole('heading', { name: '连接电脑' })).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: '使用配对码' }))
    fireEvent.change(screen.getByLabelText('伴侣地址'), { target: { value: 'http://untrusted.example' } })
    fireEvent.change(screen.getByLabelText('六位配对码'), { target: { value: '123456' } })
    fireEvent.click(screen.getByRole('button', { name: '配对并连接' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('HTTPS')
    expect(fetcher).not.toHaveBeenCalled()
  })

  it('restores the v0.2 saved origin, reads a real zero, and treats absent GPU as unavailable', async () => {
    saveStoredBridgeSession(origin, session.token)
    const fetcher = vi.fn(async (url: string) =>
      url.endsWith('/host') ? json({}, 404) : json(payload))
    vi.stubGlobal('fetch', fetcher)
    render(<ComputerPanel />)
    expect(await screen.findByRole('heading', { name: 'Fixture computer' })).toBeVisible()
    expect(screen.getByText('0%')).toBeVisible()
    expect(screen.getByText('暂无读数')).toBeVisible()
    expect(fetcher.mock.calls.map(([url]) => url)).toEqual([origin + '/api/v1/host', origin + '/api/v1/devices'])
    fireEvent.click(screen.getByRole('button', { name: '最近采样' }))
    expect(screen.getByRole('table', { name: '最近采样' })).toHaveTextContent('0%64%暂无读数')
    expect(fetcher).toHaveBeenCalledTimes(2)
    fireEvent.click(screen.getByRole('button', { name: '返回系统状态' }))
    fireEvent.click(screen.getByRole('button', { name: '设置' }))
    fireEvent.click(screen.getByRole('button', { name: '更换电脑' }))
    expect(screen.getByLabelText('伴侣地址')).toHaveValue(origin)
    fireEvent.click(screen.getByRole('button', { name: '取消' }))
    fireEvent.click(screen.getByRole('button', { name: '完成' }))
    expect(screen.getByRole('heading', { name: 'Fixture computer' })).toBeVisible()
  })

  it('keeps saved pairing on network failure, reconnects, and clears a session only after authorization rejection', async () => {
    saveStoredBridgeSession(origin, session.token)
    const fetcher = vi.fn().mockRejectedValueOnce(new TypeError('offline')).mockResolvedValueOnce(json(payload))
    vi.stubGlobal('fetch', fetcher)
    const ui = render(<ComputerPanel />)
    expect(await screen.findByRole('button', { name: '重试' })).toBeVisible()
    expect(restoreHostSession()).toEqual(session)
    fireEvent.click(screen.getByRole('button', { name: '重试' }))
    expect(await screen.findByRole('heading', { name: 'Fixture computer' })).toBeVisible()
    ui.unmount()
    fetcher.mockResolvedValueOnce(json({}, 401))
    render(<ComputerPanel />)
    await waitFor(() => expect(screen.getByRole('alert')).toHaveTextContent('配对已失效'))
    expect(restoreHostSession()).toBeNull()
    expect(screen.getByLabelText('伴侣地址')).toHaveValue(origin)
    expect(fetcher.mock.calls.map(([url]) => url)).toEqual(Array(3).fill(origin + '/api/v1/host'))
  })

  it('uses only the supplied origin and authenticated, nonredirecting requests; never downgrades on a denied grant', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(json({ token: 'fixture-session' })).mockResolvedValueOnce(json({}, 403))
    vi.stubGlobal('fetch', fetcher)
    expect(await pairComputer(origin, '123456')).toEqual(session)
    const [pairUrl, pair] = fetcher.mock.calls[0]
    expect(pairUrl).toBe(origin + '/api/v1/pair/claim')
    expect(JSON.parse(pair.body)).toMatchObject({ host_only: true, code: '123456' })
    await expect(readComputer(session, false)).rejects.toEqual(new HostHttpError(403))
    const [readUrl, options] = fetcher.mock.calls[1]
    expect(readUrl).toBe(origin + '/api/v1/host')
    expect(options).toMatchObject({ redirect: 'error', credentials: 'omit', headers: { Authorization: 'Bearer fixture-session' } })
    await expect(pairComputer(origin, null)).rejects.toThrow()
    expect(fetcher).toHaveBeenCalledTimes(2)
  })

  it('starts a fresh endpoint selection on re-pairing even when the companion address is unchanged', async () => {
    saveStoredBridgeSession(origin, session.token)
    const fetcher = vi.fn()
      .mockResolvedValueOnce(json({}, 404))
      .mockResolvedValueOnce(json(payload))
      .mockResolvedValueOnce(json({ status: 'ok' }))
      .mockResolvedValueOnce(json({ token: 'second-fixture-session' }))
      .mockResolvedValueOnce(json(payload))
    vi.stubGlobal('fetch', fetcher)
    render(<ComputerPanel />)
    await screen.findByRole('heading', { name: 'Fixture computer' })
    fireEvent.click(screen.getByRole('button', { name: '设置' }))
    fireEvent.click(screen.getByRole('button', { name: '更换电脑' }))
    fireEvent.change(screen.getByLabelText('六位配对码'), { target: { value: '123456' } })
    fireEvent.click(screen.getByRole('button', { name: '配对并连接' }))
    await screen.findByRole('heading', { name: 'Fixture computer' })
    expect(fetcher.mock.calls.map(([url]) => new URL(url).pathname))
      .toEqual(['/api/v1/host', '/api/v1/devices', '/api/v1/health', '/api/v1/pair/claim', '/api/v1/host'])
    expect(fetcher.mock.calls[4][1].headers.Authorization).toBe('Bearer second-fixture-session')
  })

  it('recovers when a previously available legacy route is restricted, and preserves a genuine v0.2 denial', async () => {
    const fetcher = vi.fn().mockResolvedValueOnce(json({}, 403)).mockResolvedValueOnce(json(payload))
      .mockResolvedValueOnce(json({}, 403)).mockResolvedValueOnce(json({}, 404))
    vi.stubGlobal('fetch', fetcher)
    expect((await readComputer(session, true)).legacy).toBe(false)
    await expect(readComputer(session, true)).rejects.toEqual(new HostHttpError(403))
    expect(fetcher.mock.calls.map(([url]) => new URL(url).pathname))
      .toEqual(['/api/v1/devices', '/api/v1/host', '/api/v1/devices', '/api/v1/host'])
  })

  it('treats the Liquid glass switch as checked when glass is on and persists the solid choice', async () => {
    const initial = render(<ComputerPanel />)
    fireEvent.click(screen.getByRole('button', { name: '设置' }))
    const toggle = screen.getByRole('switch', { name: '液态玻璃' })
    expect(toggle).toHaveAttribute('aria-checked', 'true')
    expect(screen.getByRole('main')).toHaveAttribute('data-surface', 'glass')
    fireEvent.click(toggle)
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    expect(screen.getByRole('main')).toHaveAttribute('data-surface', 'solid')
    fireEvent.click(screen.getByRole('button', { name: '完成' }))
    expect(screen.getByRole('heading', { name: '连接电脑' })).toBeVisible()
    initial.unmount()
    render(<ComputerPanel />)
    expect(screen.getByRole('main')).toHaveAttribute('data-surface', 'solid')
    fireEvent.click(screen.getByRole('button', { name: '设置' }))
    expect(screen.getByRole('switch', { name: '液态玻璃' })).toHaveAttribute('aria-checked', 'false')
  })

  it('forces the glass switch off and disables it when the system requests solid surfaces', () => {
    const originalMatchMedia = window.matchMedia
    Object.defineProperty(window, 'matchMedia', {
      configurable: true,
      writable: true,
      value: vi.fn(() => ({
        matches: true, media: '(prefers-reduced-transparency: reduce)',
        addEventListener: vi.fn(), removeEventListener: vi.fn(),
        addListener: vi.fn(), removeListener: vi.fn(),
      })),
    })
    render(<ComputerPanel />)
    fireEvent.click(screen.getByRole('button', { name: '设置' }))
    const toggle = screen.getByRole('switch', { name: /液态玻璃/ })
    expect(toggle).toBeDisabled()
    expect(toggle).toHaveAttribute('aria-checked', 'false')
    expect(screen.getByText('已跟随设备设置')).toBeVisible()
    Object.defineProperty(window, 'matchMedia', { configurable: true, writable: true, value: originalMatchMedia })
  })

  it('rejects ambiguous addresses and incomplete storage, and distinguishes zero from unsupported sensors', () => {
    localStorage.setItem(STORAGE_BRIDGE_TOKEN_KEY, 'orphan-fixture')
    expect(restoreHostSession()).toBeNull()
    expect(computerOrigin(DEFAULT_BRIDGE_URL)).toBe(DEFAULT_BRIDGE_URL)
    expect(computerOrigin('my-computer.example')).toBe(origin)
    for (const value of ['http://my-computer.example', origin + '/other', origin + '?token=x', 'https://user@my-computer.example']) {
      expect(computerOrigin(value)).toBeNull()
    }
    expect(parseComputerReadings({ host: { cpu_percent: 0, gpu_available: false, gpu_percent: 90 } }))
      .toMatchObject({ cpu: 0, memory: null, gpu: null })
    expect(() => parseComputerReadings({ devices: [] })).toThrow()
  })

  it('bounds recent records, coalesces an outage and retains the next measured zero', () => {
    const data = parseComputerReadings(payload)
    let history: HostSample[] = []
    for (let i = 0; i < 15; i++) history = withHostSample(history, { id: i, time: new Date(i), data })
    expect(history.map(entry => entry.time.getTime())).toEqual(Array.from({ length: 12 }, (_, i) => 14 - i))
    const missed = withHostSample(history, { id: 16, time: new Date(16), data: null })
    expect(withHostSample(missed, { id: 17, time: new Date(17), data: null })).toBe(missed)
    const restored = withHostSample(missed, { id: 18, time: new Date(18), data })
    expect(restored.slice(0, 3).map(entry => entry.data?.cpu)).toEqual([0, undefined, 0])
    expect(parseComputerReadings({ host: { os: 'windows/amd64', cpu_percent: 0, ram_percent: 0, ram_total_gb: 0 } }).cpu).toBeNull()
    expect(parseComputerReadings({ host: { os: 'windows/amd64', cpu_percent: 0, ram_percent: 27, ram_total_gb: 12 } }).cpu).toBe(0)
    expect(parseComputerReadings({ host: { os: 'windows/amd64', cpu_available: true, cpu_percent: 0, ram_available: false, ram_percent: 0, ram_total_gb: 0 } }))
      .toMatchObject({ cpu: 0, memory: null, totalGB: null })
  })

  it('keeps the session and readings on a 403 insufficient_scope and routes repair to pairing', async () => {
    saveStoredBridgeSession(origin, session.token)
    const fetcher = vi.fn(async () => json({
      ok: false, error: 'insufficient_scope', required_scope: 'host:read', session_scopes: ['telemetry:read'],
    }, 403))
    vi.stubGlobal('fetch', fetcher)
    render(<ComputerPanel />)
    await screen.findByRole('alert')
    expect(screen.getByText('版本或权限不匹配')).toBeVisible()
    expect(screen.getByText(/没有授予读取电脑指标所需的权限/)).toBeVisible()
    // B1/B2: a scope mismatch must not clear the session or jump to the pairing page.
    expect(restoreHostSession()).toEqual(session)
    expect(screen.getByRole('heading', { name: '我的电脑' })).toBeVisible()
    expect(screen.queryByRole('heading', { name: '连接电脑' })).not.toBeInTheDocument()
    expect(fetcher).toHaveBeenCalledTimes(1)
    fireEvent.click(screen.getByRole('button', { name: '重新配对' }))
    expect(await screen.findByLabelText('伴侣地址')).toHaveValue(origin)
    expect(screen.queryByText('版本或权限不匹配')).not.toBeInTheDocument()
  })

  it('calls the revoke route best-effort when unpairing and clears the local session', async () => {
    saveStoredBridgeSession(origin, session.token)
    const fetcher = vi.fn(async (url: string) =>
      String(url).endsWith('/api/v1/pair/revoke') ? json({ ok: true, revoked: true }) : json(payload))
    vi.stubGlobal('fetch', fetcher)
    render(<ComputerPanel />)
    await screen.findByRole('heading', { name: 'Fixture computer' })
    fireEvent.click(screen.getByRole('button', { name: '设置' }))
    fireEvent.click(screen.getByRole('button', { name: '解除配对' }))
    fireEvent.click(screen.getByRole('button', { name: '解除配对' }))
    await waitFor(() => expect(restoreHostSession()).toBeNull())
    await waitFor(() => expect(fetcher).toHaveBeenCalledWith(
      origin + '/api/v1/pair/revoke',
      expect.objectContaining({ method: 'POST', headers: expect.objectContaining({ Authorization: 'Bearer fixture-session' }) }),
    ))
    expect(screen.getByRole('heading', { name: '连接电脑' })).toBeVisible()
  })

  describe('Escape back navigation (T04 Web counterpart of BackHandler)', () => {
    it('goes from History back to Home on Escape', async () => {
      saveStoredBridgeSession(origin, session.token)
      vi.stubGlobal('fetch', vi.fn(async () => json(payload)))
      render(<ComputerPanel />)
      await screen.findByRole('heading', { name: 'Fixture computer' })
      fireEvent.click(screen.getByRole('button', { name: '最近采样' }))
      expect(screen.getByRole('table')).toBeVisible()
      fireEvent.keyDown(window, { key: 'Escape' })
      expect(await screen.findByRole('heading', { name: 'Fixture computer' })).toBeVisible()
      expect(screen.queryByRole('table')).not.toBeInTheDocument()
    })

    it('returns Settings to Home when opened from Home', async () => {
      saveStoredBridgeSession(origin, session.token)
      vi.stubGlobal('fetch', vi.fn(async () => json(payload)))
      render(<ComputerPanel />)
      await screen.findByRole('heading', { name: 'Fixture computer' })
      fireEvent.click(screen.getByRole('button', { name: '设置' }))
      expect(screen.getByRole('heading', { name: '设置' })).toBeVisible()
      fireEvent.keyDown(window, { key: 'Escape' })
      expect(await screen.findByRole('heading', { name: 'Fixture computer' })).toBeVisible()
    })

    it('returns Settings to the root Pair screen when opened while unpaired and stays there on a second Escape', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      expect(screen.getByRole('heading', { name: '连接电脑' })).toBeVisible()
      fireEvent.click(screen.getByRole('button', { name: '设置' }))
      expect(screen.getByRole('heading', { name: '设置' })).toBeVisible()
      fireEvent.keyDown(window, { key: 'Escape' })
      expect(screen.getByRole('heading', { name: '连接电脑' })).toBeVisible()
      fireEvent.keyDown(window, { key: 'Escape' })
      expect(screen.getByRole('heading', { name: '连接电脑' })).toBeVisible()
    })

    it('returns the change-computer Pair screen to Settings on Escape', async () => {
      saveStoredBridgeSession(origin, session.token)
      vi.stubGlobal('fetch', vi.fn(async () => json(payload)))
      render(<ComputerPanel />)
      await screen.findByRole('heading', { name: 'Fixture computer' })
      fireEvent.click(screen.getByRole('button', { name: '设置' }))
      fireEvent.click(screen.getByRole('button', { name: '更换电脑' }))
      expect(await screen.findByLabelText('伴侣地址')).toHaveValue(origin)
      fireEvent.keyDown(window, { key: 'Escape' })
      expect(await screen.findByRole('heading', { name: '设置' })).toBeVisible()
    })

    it('does not navigate on Escape while focus is in a text field', () => {
      render(<ComputerPanel />)
      fireEvent.click(screen.getByRole('button', { name: '使用配对码' }))
      const codeInput = screen.getByLabelText('六位配对码')
      fireEvent.change(codeInput, { target: { value: '123' } })
      fireEvent.keyDown(codeInput, { key: 'Escape' })
      expect(screen.getByLabelText('六位配对码')).toBeInTheDocument()
      expect(screen.getByRole('heading', { name: '连接电脑' })).toBeVisible()
    })
  })

  describe('first-run connection link (T05)', () => {
    it('shows the channel-missing card with three copyable tunnel paths and copies a command', async () => {
      const writeText = vi.fn().mockResolvedValue(undefined)
      Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
      vi.stubGlobal('fetch', vi.fn(async () => { throw new TypeError('connection refused') }))
      render(<ComputerPanel />)
      // In the jsdom localhost origin the primary CTA is the local channel auto-pair.
      fireEvent.click(screen.getByRole('button', { name: '连接此电脑' }))
      expect(await screen.findByRole('alert')).toHaveTextContent('未检测到头显到电脑的通道')
      expect(screen.getByText('spacepro netdeck tunnel --port 9477')).toBeVisible()
      expect(screen.getByText('adb reverse tcp:9477 tcp:9477')).toBeVisible()
      expect(screen.getByText('ssh -N -R 9477:127.0.0.1:9477 spacepro')).toBeVisible()
      const copyButtons = screen.getAllByRole('button', { name: '复制' })
      expect(copyButtons).toHaveLength(3)
      fireEvent.click(copyButtons[0])
      await waitFor(() => expect(writeText).toHaveBeenCalledWith('spacepro netdeck tunnel --port 9477'))
      expect(await screen.findByRole('button', { name: '已复制' })).toBeVisible()
    })

    it('shows the three-step empty-state guide and toggles the how-to-connect commands', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      expect(screen.getByText('在电脑上打开 NetSight 伴侣，确认它正在运行。')).toBeVisible()
      expect(screen.getByText('用 USB、无线隧道或同一局域网把电脑与头显连起来。')).toBeVisible()
      expect(screen.getByText('在本页选择本机通道，或输入伴侣显示的六位配对码。')).toBeVisible()
      fireEvent.click(screen.getByRole('button', { name: '如何连接' }))
      expect(screen.getByText('adb reverse tcp:9477 tcp:9477')).toBeVisible()
      expect(screen.getAllByRole('button', { name: '复制' })).toHaveLength(3)
    })

    it('renames the unpaired settings entry to the neutral Settings label', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      expect(screen.getByRole('button', { name: '设置' })).toBeVisible()
      fireEvent.click(screen.getByRole('button', { name: '设置' }))
      expect(screen.getByRole('heading', { name: '设置' })).toBeVisible()
    })
  })

  describe('panel hardening (T22)', () => {
    it('keeps the zh and en string key sets identical', () => {
      expect(Object.keys(strings.zh).sort()).toEqual(Object.keys(strings.en).sort())
    })

    it('uses localized CPU/GPU table headers and stable sample row keys', async () => {
      saveStoredBridgeSession(origin, session.token)
      vi.stubGlobal('fetch', vi.fn(async () => json(payload)))
      render(<ComputerPanel />)
      await screen.findByRole('heading', { name: 'Fixture computer' })
      fireEvent.click(screen.getByRole('button', { name: '最近采样' }))
      expect(screen.getByRole('columnheader', { name: '处理器' })).toBeInTheDocument()
      expect(screen.getByRole('columnheader', { name: '内存' })).toBeInTheDocument()
      expect(screen.getByRole('columnheader', { name: '图形处理器' })).toBeInTheDocument()
      // The payload yields one data row plus the header row.
      expect(screen.getAllByRole('row')).toHaveLength(2)
    })

    it('labels the glass switch with aria-labelledby rather than an overriding aria-label', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      fireEvent.click(screen.getByRole('button', { name: '设置' }))
      const toggle = screen.getByRole('switch', { name: /液态玻璃/ })
      expect(toggle).toHaveAttribute('aria-labelledby', 'panel-solid-label')
      expect(toggle).not.toHaveAttribute('aria-label')
    })

    it('sets 60px hit targets and input borders in the panel stylesheet', () => {
      const css = panelCss
      expect(css).toMatch(/button\s*\{[^}]*min-block-size:\s*60px/)
      expect(css).toMatch(/input\s*\{[^}]*min-height:\s*60px/)
      expect(css).toMatch(/input\s*\{[^}]*border:\s*1px solid #c6cec8/)
      expect(css).toMatch(/forced-colors[\s\S]*\.panel-progress\s*\{[^}]*outline:\s*1px solid CanvasText/)
    })
  })

  describe('typography and unified gauges (T23)', () => {
    it('uses real progress elements in history and removes the old fake mini bars', async () => {
      saveStoredBridgeSession(origin, session.token)
      vi.stubGlobal('fetch', vi.fn(async () => json(payload)))
      const { container } = render(<ComputerPanel />)
      await screen.findByRole('heading', { name: 'Fixture computer' })
      fireEvent.click(screen.getByRole('button', { name: '最近采样' }))
      await screen.findByRole('table')
      const bars = screen.getAllByRole('progressbar')
      // payload has cpu 0 and ram 64 measured; gpu is unavailable.
      expect(bars).toHaveLength(2)
      expect((bars[0] as HTMLProgressElement).value).toBe(0)
      expect((bars[1] as HTMLProgressElement).value).toBe(64)
      expect(container.querySelector('.sample-history i')).toBeNull()
      expect(container.querySelectorAll('progress.panel-progress.history-bar')).toHaveLength(2)
    })

    it('defines aligned tokens, balanced narrow titles, thin scrollbars and a 360px header breakpoint', () => {
      const css = panelCss
      expect(css).toContain('--panel-value-size: 32px')
      expect(css).toContain('--panel-row-height: 46px')
      expect(css).toMatch(/h1\s*\{[^}]*text-wrap:\s*balance/)
      expect(css).toMatch(/@media \(max-width: 580px\)[\s\S]*h1\s*\{[^}]*font-size:\s*clamp\(24px/)
      expect(css).toContain('@media (max-width: 360px)')
      expect(css).toMatch(/html\s*\{[^}]*scrollbar-width:\s*thin/)
      // Sticky header no longer leaves the 8px top gap where content shows through.
      expect(css).toMatch(/header\s*\{[^}]*top:\s*0/)
      // The segmented mask on home gauges is gone; both gauges share the continuous track.
      expect(css).not.toContain('repeating-linear-gradient')
    })
  })

  describe('connection/settings IA and alert card (T24)', () => {
    it('renders the disconnect alert card with a concrete next step and the retry inside the card', async () => {
      saveStoredBridgeSession(origin, session.token)
      vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')))
      render(<ComputerPanel />)
      const card = await screen.findByRole('alert')
      expect(card).toHaveTextContent('连接中断')
      expect(card).toHaveTextContent('请在电脑上打开 NetSight 伴侣，并检查头显到电脑的通道')
      expect(within(card).getByRole('button', { name: '重试' })).toBeInTheDocument()
      expect(card.querySelector('.alert-icon')).not.toBeNull()
    })

    it('masks the remote companion address in Settings while preserving the port', async () => {
      const portSession = { baseUrl: 'https://pc.example:9477', token: 'port-fixture' }
      saveStoredBridgeSession(portSession.baseUrl, portSession.token)
      vi.stubGlobal('fetch', vi.fn(async () => json(payload)))
      render(<ComputerPanel />)
      await screen.findByRole('heading', { name: 'Fixture computer' })
      fireEvent.click(screen.getByRole('button', { name: '设置' }))
      const masked = screen.getByText('p•••.example:9477')
      expect(masked).toHaveClass('address-masked')
      expect(screen.queryByText('pc.example:9477')).toBeNull()
    })

    it('shows a Globe icon with a short EN label and toggles the whole panel to English', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      const languageButton = screen.getByRole('button', { name: 'English' })
      expect(languageButton.querySelector('.panel-icon')).not.toBeNull()
      expect(languageButton).toHaveTextContent('EN')
      fireEvent.click(languageButton)
      expect(screen.getByRole('heading', { name: 'Connect a computer' })).toBeVisible()
      expect(screen.getByRole('button', { name: '简体中文' })).toHaveTextContent('中')
      expect(screen.getByRole('navigation', { name: 'Panel actions' })).toBeInTheDocument()
    })

    it('gives the pairing-code secondary a chevron', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      const codeButton = screen.getByRole('button', { name: '使用配对码' })
      expect(codeButton.querySelector('.chevron-icon')).not.toBeNull()
      expect(codeButton).toHaveAttribute('aria-expanded', 'false')
      fireEvent.click(codeButton)
      expect(codeButton).toHaveAttribute('aria-expanded', 'true')
    })

    it('groups unpair in a downgraded danger zone separate from Done/Change', async () => {
      saveStoredBridgeSession(origin, session.token)
      vi.stubGlobal('fetch', vi.fn(async () => json(payload)))
      render(<ComputerPanel />)
      await screen.findByRole('heading', { name: 'Fixture computer' })
      fireEvent.click(screen.getByRole('button', { name: '设置' }))
      const unpair = screen.getByRole('button', { name: '解除配对' })
      expect(unpair).toHaveClass('danger')
      expect(unpair.closest('.danger-zone')).not.toBeNull()
      expect(screen.getByRole('button', { name: '完成' }).closest('.danger-zone')).toBeNull()
      fireEvent.click(unpair)
      const confirmUnpair = screen.getByRole('button', { name: '解除配对' })
      expect(confirmUnpair.closest('.confirm-actions')).not.toBeNull()
      expect(screen.getByRole('button', { name: '取消' })).toBeInTheDocument()
    })
  })

  describe('T31 i18n key alignment and inline validation', () => {
    it('keeps every zh/en value non-empty with matching placeholder tokens', () => {
      const keys = Object.keys(strings.zh) as (keyof typeof strings.zh)[]
      expect(keys.sort()).toEqual(Object.keys(strings.en).sort())
      const tokens = (value: string) =>
        Array.from(value.matchAll(/\{(\w+)\}/g), match => match[1]).sort()
      for (const key of keys) {
        const zh = strings.zh[key]
        const en = strings.en[key]
        expect(zh.trim().length).toBeGreaterThan(0)
        expect(en.trim().length).toBeGreaterThan(0)
        expect(tokens(zh)).toEqual(tokens(en))
      }
    })

    it('shows address/code format hints with live aria-invalid state and a CTA reason', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      fireEvent.click(screen.getByRole('button', { name: '使用配对码' }))
      const address = screen.getByLabelText('伴侣地址')
      const code = screen.getByLabelText('六位配对码')
      const cta = screen.getByRole('button', { name: '配对并连接' })
      expect(cta).toBeDisabled()
      expect(cta).toHaveAttribute('aria-describedby', 'pair-cta-hint')
      expect(screen.getByText(/127\.0\.0\.1:9477/)).toBeVisible()
      expect(screen.getByText(/6 位数字配对码/)).toBeVisible()
      expect(screen.getByText(/填写有效的伴侣地址/)).toBeVisible()

      fireEvent.change(address, { target: { value: 'http://untrusted.example' } })
      expect(address).toHaveAttribute('aria-invalid', 'true')
      expect(screen.getByText(/地址格式不正确/)).toBeVisible()

      fireEvent.change(code, { target: { value: '123' } })
      expect(code).toHaveAttribute('aria-invalid', 'true')
      expect(screen.getByText(/还需输入 3 位/)).toBeVisible()
      expect(cta).toBeDisabled()

      fireEvent.change(address, { target: { value: 'pc.example:9477' } })
      fireEvent.change(code, { target: { value: '123456' } })
      expect(address).toHaveAttribute('aria-invalid', 'false')
      expect(code).toHaveAttribute('aria-invalid', 'false')
      expect(cta).toBeEnabled()
      expect(cta).not.toHaveAttribute('aria-describedby')
      expect(screen.queryByText(/地址格式不正确/)).not.toBeInTheDocument()
      expect(screen.queryByText(/还需输入/)).not.toBeInTheDocument()
      expect(screen.queryByText(/填写有效的伴侣地址/)).not.toBeInTheDocument()
    })

    it('localizes the validation hints in English and ships English typography hooks', () => {
      vi.stubGlobal('fetch', vi.fn())
      render(<ComputerPanel />)
      fireEvent.click(screen.getByRole('button', { name: 'English' }))
      fireEvent.click(screen.getByRole('button', { name: 'Use a pairing code' }))
      expect(screen.getByText(/Enter the six-digit code shown in/i)).toBeVisible()
      expect(screen.getByText(/Enter a valid companion address/)).toBeVisible()
      const address = screen.getByLabelText('Companion address')
      const code = screen.getByLabelText('Six-digit code')
      fireEvent.change(address, { target: { value: 'http://untrusted.example' } })
      expect(screen.getByText(/Invalid address/)).toBeVisible()
      expect(address).toHaveAttribute('aria-invalid', 'true')
      fireEvent.change(code, { target: { value: '12' } })
      expect(screen.getByText(/4 more to enter/)).toBeVisible()
      expect(code).toHaveAttribute('aria-invalid', 'true')
      const css = panelCss
      expect(css).toContain('.field-hint')
      expect(css).toMatch(/input\[aria-invalid="true"\]\s*\{[^}]*border-color/)
      expect(css).toMatch(/html:lang\(en\)[\s\S]*hyphens:\s*auto/)
      expect(css).toMatch(/@media \(max-width: 360px\)[\s\S]*html:lang\(en\) button\.primary/)
    })
  })
})
