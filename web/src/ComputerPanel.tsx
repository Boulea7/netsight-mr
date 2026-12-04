import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from 'react'
import {
  computerOrigin, DEFAULT_BRIDGE_URL, forgetHostSession, HostHttpError, HostScopeMismatchError,
  makeHostSample, maskHostAddress, pairComputer, probeCompanion, readComputer, rememberHostSession,
  restoreHostSession, revokeHostSession, withHostSample, type HostSample, type HostSession,
} from './bridge/host'

export const strings = {
  zh: {
    history: '最近采样', historyScope: '保留本次连接最近 12 次记录，最新的在上方。', backLive: '返回系统状态', received: '读取时间', missed: '未收到采样',
    home: '我的电脑', link: '连接电脑', options: '连接设置', settings: '设置', navLabel: '面板操作', local: '连接此电脑', codeMode: '使用配对码',
    localHint: '在电脑上打开 NetSight 伴侣，然后通过已有的 USB 或无线通道连接。',
    manualHint: '输入电脑上 NetSight 伴侣的 HTTPS 地址，以及它显示的六位配对码。',
    address: '伴侣地址', code: '六位配对码', pair: '配对并连接', useLocal: '使用已连接的电脑', waiting: '正在连接…',
    reading: '正在读取电脑状态…', live: '已连接', offline: '连接中断', updated: '上次更新',
    retry: '重试', network: '无法连接。请确认伴侣正在运行，并检查连接通道。',
    expired: '配对已失效，请重新连接这台电脑。', invalidCode: '请查看电脑上的最新配对码并重试。',
    limit: '尝试次数较多，请稍后使用新的配对码重试。', invalid: '请输入有效的 HTTPS 地址，或使用本机通道。',
    reduced: '减少透明度', glass: '液态玻璃', follows: '已跟随设备设置', stale: '以下为上次读取的状态。', metrics: '系统状态', cpu: '处理器', ram: '内存', gpu: '图形处理器',
    unavailable: '暂无读数', used: '已用', of: '共', done: '完成', change: '更换电脑',
    forget: '解除配对', confirm: '要移除这台电脑的配对吗？', cancel: '取消',
    scopeTitle: '版本或权限不匹配',
    scopeBody: '这台电脑上的 NetSight 伴侣没有授予读取电脑指标所需的权限。会话已保留；请在电脑上更新 NetSight 伴侣后重新配对。',
    scopeForm: '伴侣权限不匹配，请更新电脑上的 NetSight 伴侣后重试。', repair: '重新配对',
    howToConnect: '如何连接', channelMissing: '未检测到头显到电脑的通道',
    channelHint: '请先在电脑上启动 NetSight 伴侣（默认端口 9477），再用下面任一种方式打通头显到电脑的通道，然后回到本页连接 127.0.0.1:9477。',
    copy: '复制', copied: '已复制',
    step1: '在电脑上打开 NetSight 伴侣，确认它正在运行。',
    step2: '用 USB、无线隧道或同一局域网把电脑与头显连起来。',
    step3: '在本页选择本机通道，或输入伴侣显示的六位配对码。',
    commandTunnel: '隧道工具', commandAdb: 'ADB 反向', commandSsh: 'SSH 反向',
    languageSwitch: 'English',
    offlineNext: '请在电脑上打开 NetSight 伴侣，并检查头显到电脑的通道（隧道或局域网）。',
    addressMasked: '伴侣地址已隐藏',
    addressHint: '可填主机名或完整地址，例如 127.0.0.1:9477、pc.example:9477；远程主机默认使用 HTTPS。',
    addressInvalid: '地址格式不正确：请输入主机名或完整地址（如 127.0.0.1:9477 或 https://pc.example:9477），不要带路径。',
    codeHint: '输入电脑上 NetSight 伴侣界面显示的 6 位数字配对码。',
    codeIncomplete: '配对码为 6 位数字，还需输入 {n} 位。',
    ctaNeedFields: '填写有效的伴侣地址和 6 位配对码后，即可配对。',
  },
  en: {
    history: 'Recent samples', historyScope: 'The latest 12 records from this connection, newest first.', backLive: 'Back to status', received: 'Time', missed: 'No sample received',
    home: 'My computer', link: 'Connect a computer', options: 'Connection settings', settings: 'Settings', navLabel: 'Panel actions', local: 'Connect this computer', codeMode: 'Use a pairing code',
    localHint: 'Open the NetSight companion on your computer, then use its existing USB or wireless connection.',
    manualHint: 'Enter the HTTPS address and six-digit code shown by the NetSight companion on your computer.',
    address: 'Companion address', code: 'Six-digit code', pair: 'Pair and connect', useLocal: 'Use the connected computer', waiting: 'Connecting…',
    reading: 'Reading computer status…', live: 'Connected', offline: 'Connection lost', updated: 'Last updated',
    retry: 'Retry', network: 'Cannot connect. Check that the companion is running and the connection is available.',
    expired: 'Your pairing has expired. Connect this computer again.', invalidCode: 'Check the current pairing code on your computer and try again.',
    limit: 'Too many attempts. Wait a moment and try again with a fresh code.', invalid: 'Enter an HTTPS address, or use the local tunnel.',
    reduced: 'Reduce transparency', glass: 'Liquid glass', follows: 'Following device settings', stale: 'Showing the last available readings.', metrics: 'System status', cpu: 'Processor', ram: 'Memory', gpu: 'Graphics',
    unavailable: 'No data', used: 'Used', of: 'of', done: 'Done', change: 'Change computer',
    forget: 'Unpair', confirm: 'Remove the pairing for this computer?', cancel: 'Cancel',
    scopeTitle: 'Version or permission mismatch',
    scopeBody: 'The NetSight companion on this computer did not grant the scope needed to read host metrics. Your session is kept. Update the NetSight companion on the computer, then pair again.',
    scopeForm: 'Companion scope mismatch. Update the NetSight companion on the computer and try again.', repair: 'Pair again',
    howToConnect: 'How to connect', channelMissing: 'No headset-to-computer channel detected',
    channelHint: 'Start the NetSight companion on the computer first (default port 9477), open a channel from the headset to the computer with one of the options below, then connect to 127.0.0.1:9477 on this page.',
    copy: 'Copy', copied: 'Copied',
    step1: 'Open the NetSight companion on the computer and make sure it is running.',
    step2: 'Connect the computer and headset over USB, a wireless tunnel, or the same LAN.',
    step3: 'Choose the local channel on this page, or enter the six-digit code shown by the companion.',
    commandTunnel: 'Tunnel tool', commandAdb: 'ADB reverse', commandSsh: 'SSH reverse',
    languageSwitch: '简体中文',
    offlineNext: 'Open the NetSight companion on the computer and check the headset-to-computer channel (tunnel or LAN).',
    addressMasked: 'Companion address hidden',
    addressHint: 'Use a host name or full address, e.g. 127.0.0.1:9477 or pc.example:9477. Remote hosts use HTTPS by default.',
    addressInvalid: 'Invalid address: enter a host name or full address such as 127.0.0.1:9477 or https://pc.example:9477, without a path.',
    codeHint: 'Enter the six-digit code shown in the NetSight companion on your computer.',
    codeIncomplete: 'The code is six digits; {n} more to enter.',
    ctaNeedFields: 'Enter a valid companion address and the six-digit code to enable pairing.',
  },
}
type Language = keyof typeof strings
type Message = keyof typeof strings.zh
type Page = 'home' | 'settings' | 'pair' | 'history'

const solidQuery = '(prefers-reduced-transparency: reduce), (prefers-contrast: more), (forced-colors: active), (prefers-reduced-data: reduce)'
function subscribeDisplayPreference(onChange: () => void) {
  const query = window.matchMedia?.(solidQuery)
  query?.addEventListener?.('change', onChange)
  return () => query?.removeEventListener?.('change', onChange)
}
function systemNeedsSolid(): boolean {
  const device = navigator as Navigator & { deviceMemory?: number; connection?: { saveData?: boolean } }
  return !!window.matchMedia?.(solidQuery).matches || (device.deviceMemory ?? 8) <= 2 ||
    (device.hardwareConcurrency || 8) <= 2 || !!device.connection?.saveData
}

function savedLanguage(): Language {
  try { return localStorage.getItem('netsight_locale') === 'en-US' ? 'en' : 'zh' }
  catch { return 'zh' }
}

function DeviceIdentity({ title, model = '', subtitle }: { title: string; model?: string; subtitle: string }) {
  const icon = /macbook|notebook|laptop|thinkpad/i.test(model) ? 'laptop' :
    /tower|workstation/i.test(model) ? 'pc-case' : 'monitor'
  return <div className="device-identity">
    <div className="device-tile" aria-hidden="true"><img src={'/lucide/' + icon + '.svg'} alt="" /></div>
    <div><h1>{title}</h1>{subtitle && <p>{subtitle}</p>}</div>
  </div>
}

function systemName(os: string): string {
  const [system, arch] = os.toLowerCase().split('/')
  const name = ({ darwin: 'macOS', windows: 'Windows', linux: 'Linux' } as Record<string, string>)[system]
  if (!name) return os
  const architecture = ({ amd64: 'x64', arm64: 'ARM64', '386': 'x86' } as Record<string, string>)[arch] ?? arch
  return architecture ? name + ' · ' + architecture : name
}

const percentOptions: Intl.NumberFormatOptions = { style: 'percent', maximumFractionDigits: 1 }

function SampleHistory({ history, language, onBack }: { history: HostSample[]; language: Language; onBack: () => void }) {
  const t = strings[language]
  const title = useRef<HTMLHeadingElement>(null)
  useEffect(() => { title.current?.focus({ preventScroll: true }) }, [])
  const fmtPercent = new Intl.NumberFormat(language, percentOptions)
  const clock = new Intl.DateTimeFormat(language, { hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' })
  return <section aria-labelledby="sample-title">
    <div className="section-heading"><h1 id="sample-title" ref={title} tabIndex={-1}>{t.history}</h1><button type="button" onClick={onBack}>{t.backLive}</button></div>
    <p className="history-note">{t.historyScope}</p>
    <table className="sample-history" aria-labelledby="sample-title">
      <thead><tr>{[t.received, t.cpu, t.ram, t.gpu].map(label => <th scope="col" key={label}>{label}</th>)}</tr></thead>
      <tbody>{history.map(entry => <tr key={entry.id}>
        <th scope="row"><time dateTime={entry.time.toISOString()}>{clock.format(entry.time)}</time></th>
        {entry.data === null ? <td colSpan={3} className="sample-missed">{t.missed}</td> :
          [entry.data.cpu, entry.data.memory, entry.data.gpu].map((value, column) =>
            <td key={column}>{value === null ? <small>{t.unavailable}</small> : <>
              {fmtPercent.format(value / 100)}
              <progress className="panel-progress history-bar" value={value} max={100}
                aria-label={[t.cpu, t.ram, t.gpu][column]} />
            </>}</td>)}
      </tr>)}</tbody>
    </table>
  </section>
}

// T05 first-run channel guidance. The commands must stay in sync with
// docs/PROTOCOL.md and README tunnel sections (owned by E/T26).
const TUNNEL_COMMANDS: { labelKey: Message; command: string }[] = [
  { labelKey: 'commandTunnel', command: 'spacepro netdeck tunnel --port 9477' },
  { labelKey: 'commandAdb', command: 'adb reverse tcp:9477 tcp:9477' },
  { labelKey: 'commandSsh', command: 'ssh -N -R 9477:127.0.0.1:9477 spacepro' },
]

/** Fills {name} placeholders in localized strings; the T31 parity test asserts zh/en placeholder sets match. */
function formatTemplate(template: string, vars: Record<string, string | number>): string {
  return template.replace(/\{(\w+)\}/g, (match, name: string) =>
    Object.prototype.hasOwnProperty.call(vars, name) ? String(vars[name]) : match)
}

async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch { /* fall back to the legacy selection path */ }
  try {
    const area = document.createElement('textarea')
    area.value = text
    area.setAttribute('readonly', '')
    area.style.position = 'fixed'
    area.style.opacity = '0'
    document.body.appendChild(area)
    area.select()
    const ok = document.execCommand('copy')
    area.remove()
    return ok
  } catch { return false }
}

function CopyCommand({ label, command, copyLabel, copiedLabel }: {
  label: string; command: string; copyLabel: string; copiedLabel: string
}) {
  const [copied, setCopied] = useState(false)
  const resetTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
  useEffect(() => () => { if (resetTimer.current) clearTimeout(resetTimer.current) }, [])
  return <div className="command-row">
    <span className="command-label">{label}</span>
    <code>{command}</code>
    <button type="button" className="copy-button" title={command} onClick={async () => {
      if (await copyText(command)) {
        setCopied(true)
        if (resetTimer.current) clearTimeout(resetTimer.current)
        resetTimer.current = setTimeout(() => setCopied(false), 1600)
      }
    }}>{copied ? copiedLabel : copyLabel}</button>
  </div>
}

function ConnectionHelp({ language }: { language: Language }) {
  const t = strings[language]
  return <div className="connection-help">
    <p className="help-intro">{t.channelHint}</p>
    <div className="command-list">
      {TUNNEL_COMMANDS.map(item => (
        <CopyCommand key={item.command} label={t[item.labelKey]} command={item.command}
          copyLabel={t.copy} copiedLabel={t.copied} />
      ))}
    </div>
  </div>
}

// Panel-specific inline icons (C zone); the shared legacy Icons.tsx is D zone.
function GlobeIcon() {
  return <svg className="panel-icon" width="18" height="18" viewBox="0 0 24 24" fill="none"
    stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
    <circle cx="12" cy="12" r="9" />
    <path d="M3 12h18" />
    <path d="M12 3c2.6 2.6 3.9 5.7 3.9 9s-1.3 6.4-3.9 9c-2.6-2.6-3.9-5.7-3.9-9S9.4 5.6 12 3z" />
  </svg>
}

function ChevronIcon({ up = false }: { up?: boolean }) {
  return <svg className={'chevron-icon' + (up ? ' is-up' : '')} width="16" height="16" viewBox="0 0 24 24"
    fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="M6 9l6 6 6-6" />
  </svg>
}

function AlertIcon() {
  return <svg className="alert-icon" width="22" height="22" viewBox="0 0 24 24" fill="none"
    stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="M12 3.5 22 20H2L12 3.5z" />
    <path d="M12 10v4.5" />
    <circle cx="12" cy="17.2" r="1.15" fill="currentColor" stroke="none" />
  </svg>
}

export function ComputerPanel() {
  const [language, setLanguage] = useState<Language>(savedLanguage)
  const t = strings[language]
  const [reduceTransparency, setReduceTransparency] = useState(() => {
    try { return localStorage.getItem('netsight_solid_controls') === '1' } catch { return false }
  })
  const systemSolid = useSyncExternalStore(subscribeDisplayPreference, systemNeedsSolid, () => true)
  const solid = reduceTransparency || systemSolid
  // T24: the switch is labelled Liquid glass and checked means glass is on;
  // the user's solid preference or a system forced-solid mode turns it off.
  const glassChecked = !systemSolid && !reduceTransparency
  const [session, setSession] = useState<HostSession | null>(restoreHostSession)
  const [page, setPage] = useState<Page>('home')
  const canUseLocal = ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname)
  const [manual, setManual] = useState(!canUseLocal)
  const [address, setAddress] = useState(() => session?.baseUrl ?? '')
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState<Message | null>(null)
  const [confirm, setConfirm] = useState(false)
  const [scopeMismatch, setScopeMismatch] = useState(false)
  // T04 back navigation: remember where Settings/Pair were opened from so Escape
  // mirrors the headset system-back hierarchy (History→Home, Settings→source,
  // session Pair→Settings; root Pair/Home have no web back destination).
  const [settingsReturn, setSettingsReturn] = useState<Page>('home')
  const [pairReturn, setPairReturn] = useState<Page>('settings')
  const [showHelp, setShowHelp] = useState(false)
  const [channelMissing, setChannelMissing] = useState(false)
  const [history, setHistory] = useState<HostSample[]>([])
  const sample = history.find(entry => entry.data !== null)
  const [offline, setOffline] = useState(false)
  const [refresh, setRefresh] = useState(0)
  const pairRequest = useRef<AbortController | null>(null)
  const visible = session || page === 'settings' ? page : 'pair'
  const [polling, setPolling] = useState(!document.hidden)

  useEffect(() => {
    const update = () => setPolling(!document.hidden)
    document.addEventListener('visibilitychange', update)
    return () => {
      document.removeEventListener('visibilitychange', update)
      pairRequest.current?.abort()
    }
  }, [])

  useEffect(() => {
    document.documentElement.lang = language === 'zh' ? 'zh-CN' : 'en'
    document.title = 'NetSight · ' + (visible === 'home' ? t.home : visible === 'pair' ? t.link : visible === 'history' ? t.history : t.settings)
    try { localStorage.setItem('netsight_locale', language === 'zh' ? 'zh-CN' : 'en-US') } catch { /* optional */ }
  }, [language, visible, t])

  // T04: Web counterpart of the Android Compose BackHandler. Escape walks the
  // same page/session hierarchy as the headset Y/B/system back gesture.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      const target = event.target as HTMLElement | null
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) return
      if (visible === 'history') setPage('home')
      else if (visible === 'settings') setPage(settingsReturn)
      else if (visible === 'pair' && session) setPage(pairReturn)
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [visible, session, settingsReturn, pairReturn])

  useEffect(() => {
    if (!session || !polling) return
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    let legacy = false
    async function update(paired: HostSession) {
      try {
        const result = await readComputer(paired, legacy, controller.signal)
        if (controller.signal.aborted) return
        legacy = result.legacy
        setHistory(current => withHostSample(current, makeHostSample(result.host)))
        setOffline(false)
        setScopeMismatch(false)
        timer = setTimeout(() => void update(paired), 5_000)
      } catch (error) {
        if (controller.signal.aborted) return
        if (error instanceof HostHttpError && error.status === 401) {
          forgetHostSession(paired)
          setAddress(paired.baseUrl)
          setManual(!canUseLocal || paired.baseUrl !== DEFAULT_BRIDGE_URL)
          setHistory([])
          setScopeMismatch(false)
          setSession(null)
          setPage('pair')
          setFormError('expired')
          return
        }
        if (error instanceof HostHttpError && error.status === 403) {
          // B1/B2 contract: 403 insufficient_scope is a version/permission mismatch,
          // not an expired pairing. Keep the session and the last readings on screen.
          setScopeMismatch(true)
          setOffline(false)
          return
        }
        setHistory(current => withHostSample(current, makeHostSample(null)))
        setOffline(true)
        timer = setTimeout(() => void update(paired), 10_000)
      }
    }
    void update(session)
    return () => { controller.abort(); clearTimeout(timer) }
  }, [session, polling, refresh, canUseLocal])

  function changeMode() {
    setManual(!manual)
    setCode('')
    setFormError(null)
  }

  function forgetCurrentPairing() {
    if (!session) return
    void revokeHostSession(session)
    forgetHostSession(session)
    setSession(null)
    setHistory([])
    setFormError(null)
    setScopeMismatch(false)
    setConfirm(false)
    setAddress('')
    setManual(!canUseLocal)
    setPage('pair')
  }

  function repairScopeMismatch() {
    if (!session) return
    setScopeMismatch(false)
    setAddress(session.baseUrl)
    setManual(true)
    setFormError(null)
    setPage('pair')
  }

  async function connect(event: FormEvent) {
    event.preventDefault()
    if (pairRequest.current) return
    const origin = manual ? computerOrigin(address) : DEFAULT_BRIDGE_URL
    if (!origin) { setFormError('invalid'); return }
    const controller = new AbortController()
    pairRequest.current = controller
    setBusy(true)
    setFormError(null)
    try {
      // T05: probe the channel before the pairing CTA (1.8s cap). A missing
      // channel gets the dedicated tunnel guidance instead of a generic error.
      const reachable = await probeCompanion(origin, 1_800, controller.signal)
      if (controller.signal.aborted) return
      if (!reachable) {
        setChannelMissing(true)
        setShowHelp(true)
        return
      }
      setChannelMissing(false)
      const paired = await pairComputer(origin, manual ? code : null, controller.signal)
      if (controller.signal.aborted) return
      rememberHostSession(paired)
      setCode('')
      setHistory([])
      setOffline(false)
      setScopeMismatch(false)
      setSession(paired)
      setAddress(paired.baseUrl)
      setPage('home')
    } catch (error) {
      if (controller.signal.aborted) return
      if (error instanceof HostScopeMismatchError) setFormError('scopeForm')
      else if (error instanceof HostHttpError && error.status === 429) setFormError('limit')
      else if (manual && error instanceof HostHttpError && [401, 403].includes(error.status)) setFormError('invalidCode')
      else setFormError('network')
    } finally {
      pairRequest.current = null
      if (!controller.signal.aborted) setBusy(false)
    }
  }

  const number = new Intl.NumberFormat(language, { maximumFractionDigits: 1 })
  const fmtPercent = new Intl.NumberFormat(language, percentOptions)
  // T31: inline format validation for the manual pairing form. The primary CTA
  // stays disabled until both fields are well-formed; field hints explain the
  // required format and mirror the computerOrigin scheme table in bridge/host.ts.
  const addressTrimmed = address.trim()
  const addressInvalid = addressTrimmed !== '' && computerOrigin(address) === null
  const codeLength = code.length
  const codeShort = codeLength > 0 && codeLength < 6
  const ctaBlocked = manual && (!addressTrimmed || codeLength !== 6)
  const button = (label: string, action: () => void, primary = false) =>
    <button type="button" className={primary ? 'primary' : 'secondary'} onClick={action}>{label}</button>

  return (
    <main className="computer-window" data-surface={solid ? 'solid' : 'glass'}>
      <header enable-xr={!solid}>
        <span className="mark"><img src="/icons/app-192.png" width="33" height="33" alt="" /><span>NetSight</span></span>
        <nav aria-label={t.navLabel}>
          {visible !== 'settings' && <button type="button" className="settings-button" disabled={busy} onClick={() => {
            setCode('')
            setSettingsReturn(visible === 'history' ? 'history' : visible === 'pair' ? 'pair' : 'home')
            setPage('settings')
          }}>
            <img src="/lucide/settings-2.svg" alt="" width="18" height="18" /><span className="nav-label">{t.settings}</span>
          </button>}
          <button type="button" className="language-button" onClick={() => setLanguage(language === 'zh' ? 'en' : 'zh')}
            aria-label={t.languageSwitch}>
            <GlobeIcon /><span className="nav-label">{language === 'zh' ? 'EN' : '中'}</span>
          </button>
        </nav>
      </header>
      <div className="panel-content">
        {visible === 'pair' && (
          <section aria-label={t.link}>
            <DeviceIdentity title={t.link} subtitle={manual ? t.manualHint : t.localHint} />
            <form onSubmit={connect}>
              {manual && <div className="fields">
                <label htmlFor="panel-address">{t.address}<input id="panel-address" name="address" inputMode="url" autoCapitalize="none" spellCheck={false}
                  value={address} disabled={busy} aria-invalid={addressInvalid} aria-describedby="panel-address-hint"
                  onChange={e => { setAddress(e.target.value); setFormError(null) }} /></label>
                <p className={'field-hint' + (addressInvalid ? ' is-error' : '')} id="panel-address-hint" aria-live="polite">
                  {addressInvalid ? t.addressInvalid : t.addressHint}
                </p>
                <label htmlFor="panel-code">{t.code}<input id="panel-code" name="code" inputMode="numeric" type="password" maxLength={6} autoComplete="one-time-code"
                  value={code} disabled={busy} aria-invalid={codeShort} aria-describedby="panel-code-hint"
                  onChange={e => { setCode(e.target.value.replace(/\D/g, '')); setFormError(null) }} /></label>
                <p className={'field-hint' + (codeShort ? ' is-error' : '')} id="panel-code-hint" aria-live="polite">
                  {codeShort ? formatTemplate(t.codeIncomplete, { n: 6 - codeLength }) : t.codeHint}
                  <span className="field-count" aria-hidden="true">{codeLength}/6</span>
                </p>
              </div>}
              {formError && <p role="alert" className="error">{t[formError]}</p>}
              <div className="actions">
                <button className="primary" disabled={busy || ctaBlocked}
                  aria-describedby={ctaBlocked ? 'pair-cta-hint' : undefined}>
                  {busy ? t.waiting : manual ? t.pair : t.local}
                </button>
                {canUseLocal && <button type="button" className="chevron-button" onClick={changeMode} disabled={busy}
                  aria-expanded={manual}>
                  <ChevronIcon up={manual} />{manual ? t.useLocal : t.codeMode}
                </button>}
                {manual && !busy && ctaBlocked && (
                  <p className="cta-hint" id="pair-cta-hint">{t.ctaNeedFields}</p>
                )}
              </div>
              {session && <button type="button" onClick={() => { setCode(''); setPage('settings') }} disabled={busy}>{t.cancel}</button>}
            </form>
            {!session && <ol className="connect-steps">
              <li>{t.step1}</li>
              <li>{t.step2}</li>
              <li>{t.step3}</li>
            </ol>}
            {channelMissing && <div className="channel-card" role="alert">
              <p className="channel-title">{t.channelMissing}</p>
              <ConnectionHelp language={language} />
            </div>}
            {!channelMissing && <button type="button" className="help-toggle" aria-expanded={showHelp}
              onClick={() => setShowHelp(value => !value)}>{t.howToConnect}</button>}
            {showHelp && !channelMissing && <ConnectionHelp language={language} />}
          </section>
        )}
        {visible === 'home' && (
          <section aria-label={t.home}>
            <DeviceIdentity title={sample?.data.name || t.home} model={sample?.data.model}
              subtitle={sample ? [sample.data.model, systemName(sample.data.system)].filter(Boolean).join(' · ') : ''} />
            <div className="status-line">
              <span role="status"><i className={sample && !offline ? 'online' : ''} /><span className="status-text">{offline ? t.offline : sample ? t.live : t.reading}</span></span>
              {sample && <time dateTime={sample.time.toISOString()}>{t.updated} {sample.time.toLocaleTimeString(language)}</time>}
            </div>
            {offline && <div className="alert-card" role="alert">
              <AlertIcon />
              <div className="alert-card-body">
                <p className="alert-card-title">{t.offline}</p>
                <p className="alert-card-text">{t.network} {sample && t.stale} {t.offlineNext}</p>
                <div className="alert-card-actions">{button(t.retry, () => setRefresh(x => x + 1), true)}</div>
              </div>
            </div>}
            {scopeMismatch && session && <div className="scope-card" role="alert">
              <div className="scope-card-body">
                <p className="scope-card-title">{t.scopeTitle}</p>
                <p>{t.scopeBody}</p>
                <div className="actions">
                  {button(t.repair, repairScopeMismatch, true)}
                  {button(t.forget, forgetCurrentPairing)}
                </div>
              </div>
            </div>}
            {sample && <section aria-labelledby="sys-title">
              <div className="section-heading"><h2 id="sys-title">{t.metrics}</h2>{button(t.history, () => setPage('history'))}</div>
              <dl className="metrics">
                {(['cpu', 'ram', 'gpu'] as const).map(metric => {
                  const value = metric === 'ram' ? sample.data.memory : sample.data[metric]
                  const detail = metric === 'ram' && sample.data.usedGB !== null && sample.data.totalGB !== null && sample.data.totalGB > 0
                    ? [t.used, number.format(sample.data.usedGB), 'GiB', t.of, number.format(sample.data.totalGB), 'GiB'].join(' ') : null
                  return <div key={metric} className="metric">
                    <dt><img src={'/lucide/' + ({ cpu: 'cpu', ram: 'memory-stick', gpu: 'gpu' }[metric]) + '.svg'} alt="" />{t[metric]}</dt>
                    <dd className={value === null ? 'missing' : ''}>{value !== null ? fmtPercent.format(value / 100) : t.unavailable}</dd>
                    {value !== null && <progress className="panel-progress" value={value} max={100} aria-label={t[metric]} />}
                    {detail && <small>{detail}</small>}
                  </div>
                })}
              </dl>
            </section>}
            {!sample && history.length > 0 && button(t.history, () => setPage('history'))}
          </section>
        )}
        {visible === 'history' && <SampleHistory history={history} language={language} onBack={() => setPage('home')} />}
        {visible === 'settings' && <section>
          <h1>{t.settings}</h1>
          {session && <p className="intro address-masked" title={t.addressMasked}>{maskHostAddress(session.baseUrl)}</p>}
          <button type="button" className="transparency-preference" role="switch" aria-checked={glassChecked}
            disabled={systemSolid} aria-labelledby="panel-solid-label" onClick={() => {
              const next = !reduceTransparency
              setReduceTransparency(next)
              try { localStorage.setItem('netsight_solid_controls', next ? '1' : '0') } catch { /* optional */ }
            }}>
            <span id="panel-solid-label">{t.glass}{systemSolid && <small>{t.follows}</small>}</span><i aria-hidden="true" />
          </button>
          {confirm && session ? <>
            <p className="confirm-text">{t.confirm}</p>
            <div className="danger-zone confirm-actions">
              <button type="button" className="danger" onClick={forgetCurrentPairing}>{t.forget}</button>
              {button(t.cancel, () => setConfirm(false))}
            </div>
          </> : <div className="settings-groups">
            <div className="actions">
              {button(t.done, () => setPage(settingsReturn), true)}
              {session && button(t.change, () => {
                setAddress(session.baseUrl); setCode(''); setManual(true); setFormError(null)
                setPairReturn('settings'); setPage('pair')
              })}
            </div>
            {session && <div className="danger-zone">
              <button type="button" className="danger" onClick={() => setConfirm(true)}>{t.forget}</button>
            </div>}
          </div>}
        </section>}
      </div>
    </main>
  )
}
