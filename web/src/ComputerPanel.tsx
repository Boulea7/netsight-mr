import { useEffect, useRef, useState, useSyncExternalStore, type FormEvent } from 'react'
import {
  computerOrigin, DEFAULT_BRIDGE_URL, forgetHostSession, HostHttpError,
  pairComputer, readComputer, rememberHostSession, restoreHostSession,
  type ComputerReadings, type HostSession,
} from './bridge/host'

const strings = {
  zh: {
    home: '我的电脑', link: '连接电脑', options: '连接设置', local: '连接此电脑', codeMode: '使用配对码',
    localHint: '在电脑上打开 NetSight 伴侣，然后通过已有的 USB 或无线通道连接。',
    manualHint: '输入电脑上 NetSight 伴侣的 HTTPS 地址，以及它显示的六位配对码。',
    address: '伴侣地址', code: '六位配对码', pair: '配对并连接', useLocal: '使用已连接的电脑', waiting: '正在连接…',
    reading: '正在读取电脑状态…', live: '已连接', offline: '连接中断', updated: '上次更新',
    retry: '重试', network: '无法连接。请确认伴侣正在运行，并检查连接通道。',
    expired: '配对已失效，请重新连接这台电脑。', invalidCode: '请查看电脑上的最新配对码并重试。',
    limit: '尝试次数较多，请稍后使用新的配对码重试。', invalid: '请输入有效的 HTTPS 地址，或使用本机通道。',
    reduced: '减少透明度', follows: '已跟随设备设置', stale: '以下为上次读取的状态。', metrics: '系统状态', cpu: '处理器', ram: '内存', gpu: '图形处理器',
    unavailable: '暂无读数', used: '已用', of: '共', done: '完成', change: '更换电脑',
    forget: '解除配对', confirm: '要移除这台电脑的配对吗？', cancel: '取消',
  },
  en: {
    home: 'My computer', link: 'Connect a computer', options: 'Connection settings', local: 'Connect this computer', codeMode: 'Use a pairing code',
    localHint: 'Open the NetSight companion on your computer, then use its existing USB or wireless connection.',
    manualHint: 'Enter the HTTPS address and six-digit code shown by the NetSight companion on your computer.',
    address: 'Companion address', code: 'Six-digit code', pair: 'Pair and connect', useLocal: 'Use the connected computer', waiting: 'Connecting…',
    reading: 'Reading computer status…', live: 'Connected', offline: 'Connection lost', updated: 'Last updated',
    retry: 'Retry', network: 'Cannot connect. Check that the companion is running and the connection is available.',
    expired: 'Your pairing has expired. Connect this computer again.', invalidCode: 'Check the current pairing code on your computer and try again.',
    limit: 'Too many attempts. Wait a moment and try again with a fresh code.', invalid: 'Enter an HTTPS address, or use the local tunnel.',
    reduced: 'Reduce transparency', follows: 'Following device settings', stale: 'Showing the last available readings.', metrics: 'System status', cpu: 'Processor', ram: 'Memory', gpu: 'Graphics',
    unavailable: 'Unavailable', used: 'Used', of: 'of', done: 'Done', change: 'Change computer',
    forget: 'Unpair', confirm: 'Remove the pairing for this computer?', cancel: 'Cancel',
  },
}
type Language = keyof typeof strings
type Message = keyof typeof strings.zh
type Page = 'home' | 'settings' | 'pair'
interface Sample { data: ComputerReadings; time: Date }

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
  return ({ darwin: 'macOS', windows: 'Windows', linux: 'Linux' } as Record<string, string>)[os.toLowerCase()] ?? os
}

export function ComputerPanel() {
  const [language, setLanguage] = useState<Language>(savedLanguage)
  const t = strings[language]
  const [reduceTransparency, setReduceTransparency] = useState(() => {
    try { return localStorage.getItem('netsight_solid_controls') === '1' } catch { return false }
  })
  const systemSolid = useSyncExternalStore(subscribeDisplayPreference, systemNeedsSolid, () => true)
  const solid = reduceTransparency || systemSolid
  const [session, setSession] = useState<HostSession | null>(restoreHostSession)
  const [page, setPage] = useState<Page>('home')
  const canUseLocal = ['localhost', '127.0.0.1', '[::1]'].includes(window.location.hostname)
  const [manual, setManual] = useState(!canUseLocal)
  const [address, setAddress] = useState(() => session?.baseUrl ?? '')
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState<Message | null>(null)
  const [confirm, setConfirm] = useState(false)
  const [sample, setSample] = useState<Sample | null>(null)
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
    document.title = 'NetSight · ' + (visible === 'home' ? t.home : visible === 'pair' ? t.link : t.options)
    try { localStorage.setItem('netsight_locale', language === 'zh' ? 'zh-CN' : 'en-US') } catch { /* optional */ }
  }, [language, visible, t])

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
        setSample({ data: result.host, time: new Date() })
        setOffline(false)
        timer = setTimeout(() => void update(paired), 5_000)
      } catch (error) {
        if (controller.signal.aborted) return
        if (error instanceof HostHttpError && (error.status === 401 || error.status === 403)) {
          forgetHostSession(paired)
          setAddress(paired.baseUrl)
          setManual(!canUseLocal || paired.baseUrl !== DEFAULT_BRIDGE_URL)
          setSample(null)
          setSession(null)
          setPage('pair')
          setFormError('expired')
          return
        }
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
      const paired = await pairComputer(origin, manual ? code : null, controller.signal)
      if (controller.signal.aborted) return
      rememberHostSession(paired)
      setCode('')
      setSample(null)
      setOffline(false)
      setSession(paired)
      setAddress(paired.baseUrl)
      setPage('home')
    } catch (error) {
      if (controller.signal.aborted) return
      if (error instanceof HostHttpError && error.status === 429) setFormError('limit')
      else if (manual && error instanceof HostHttpError && [401, 403].includes(error.status)) setFormError('invalidCode')
      else setFormError('network')
    } finally {
      pairRequest.current = null
      if (!controller.signal.aborted) setBusy(false)
    }
  }

  const number = new Intl.NumberFormat(language, { maximumFractionDigits: 1 })
  const fmtPercent = new Intl.NumberFormat(language, { style: 'percent' })
  const button = (label: string, action: () => void, primary = false) =>
    <button type="button" className={primary ? 'primary' : 'secondary'} onClick={action}>{label}</button>

  return (
    <main className="computer-window" data-surface={solid ? 'solid' : 'glass'}>
      <header enable-xr={!solid}>
        <span className="mark"><img src="/favicon.svg" width="33" height="33" alt="" /><span>NetSight</span></span>
        <nav aria-label={t.options}>
          {visible !== 'settings' && <button type="button" className="settings-button" disabled={busy} onClick={() => { setCode(''); setPage('settings') }}>
            <img src="/lucide/settings-2.svg" alt="" width="18" height="18" />{t.options}
          </button>}
          {button(language === 'zh' ? 'English' : '简体中文', () => setLanguage(language === 'zh' ? 'en' : 'zh'))}
        </nav>
      </header>
      <div className="panel-content">
        {visible === 'pair' && (
          <section aria-label={t.link}>
            <DeviceIdentity title={t.link} subtitle={manual ? t.manualHint : t.localHint} />
            <form onSubmit={connect}>
              {manual && <div className="fields">
                <label>{t.address}<input name="address" inputMode="url" autoCapitalize="none" spellCheck={false}
                  value={address} disabled={busy} onChange={e => { setAddress(e.target.value); setFormError(null) }} /></label>
                <label>{t.code}<input name="code" inputMode="numeric" type="password" maxLength={6} autoComplete="one-time-code"
                  value={code} disabled={busy} onChange={e => { setCode(e.target.value.replace(/\D/g, '')); setFormError(null) }} /></label>
              </div>}
              {formError && <p role="alert" className="error">{t[formError]}</p>}
              <div className="actions">
                <button className="primary" disabled={busy || (manual && (!address.trim() || code.length !== 6))}>
                  {busy ? t.waiting : manual ? t.pair : t.local}
                </button>
                {canUseLocal && <button type="button" onClick={changeMode} disabled={busy}>{manual ? t.useLocal : t.codeMode}</button>}
              </div>
              {session && <button type="button" onClick={() => { setCode(''); setPage('settings') }} disabled={busy}>{t.cancel}</button>}
            </form>
          </section>
        )}
        {visible === 'home' && (
          <section aria-label={t.home}>
            <DeviceIdentity title={sample?.data.name || t.home} model={sample?.data.model}
              subtitle={sample ? [sample.data.model, systemName(sample.data.system)].filter(Boolean).join(' · ') : ''} />
            <div className="status-line">
              <span role="status"><i className={sample && !offline ? 'online' : ''} />{offline ? t.offline : sample ? t.live : t.reading}</span>
              {sample && <time dateTime={sample.time.toISOString()}>{t.updated} {sample.time.toLocaleTimeString(language)}</time>}
            </div>
            {offline && <div className="notice">
              <p role="alert">{t.network} {sample && t.stale}</p>
              {button(t.retry, () => setRefresh(x => x + 1), true)}
            </div>}
            {sample && <section aria-labelledby="sys-title">
              <h2 id="sys-title">{t.metrics}</h2>
              <dl className="metrics">
                {(['cpu', 'ram', 'gpu'] as const).map(metric => {
                  const value = metric === 'ram' ? sample.data.memory : sample.data[metric]
                  const detail = metric === 'ram' && sample.data.usedGB !== null && sample.data.totalGB !== null && sample.data.totalGB > 0
                    ? [t.used, number.format(sample.data.usedGB), 'GB', t.of, number.format(sample.data.totalGB), 'GB'].join(' ') : null
                  return <div key={metric} className="metric">
                    <dt><img src={'/lucide/' + ({ cpu: 'cpu', ram: 'memory-stick', gpu: 'gpu' }[metric]) + '.svg'} alt="" />{t[metric]}</dt>
                    <dd className={value === null ? 'missing' : ''}>{value !== null ? fmtPercent.format(value / 100) : t.unavailable}</dd>
                    {value !== null && <progress value={value} max={100} aria-label={t[metric]} />}
                    {detail && <small>{detail}</small>}
                  </div>
                })}
              </dl>
            </section>}
          </section>
        )}
        {visible === 'settings' && <section>
          <h1>{t.options}</h1>
          {session && <p className="intro">{new URL(session.baseUrl).host}</p>}
          <button type="button" className="transparency-preference" role="switch" aria-checked={solid}
            disabled={systemSolid} aria-label={t.reduced} onClick={() => {
              const next = !reduceTransparency
              setReduceTransparency(next)
              try { localStorage.setItem('netsight_solid_controls', next ? '1' : '0') } catch { /* optional */ }
            }}>
            <span>{t.reduced}{systemSolid && <small>{t.follows}</small>}</span><i aria-hidden="true" />
          </button>
          {confirm && session ? <>
            <p>{t.confirm}</p>
            <div className="actions">
              {button(t.forget, () => {
                forgetHostSession(session); setSession(null); setSample(null); setFormError(null)
                setConfirm(false); setAddress(''); setManual(!canUseLocal); setPage('pair')
              }, true)}
              {button(t.cancel, () => setConfirm(false))}
            </div>
          </> : <div className="actions">
            {button(t.done, () => setPage('home'), true)}
            {session && button(t.change, () => { setAddress(session.baseUrl); setCode(''); setManual(true); setFormError(null); setPage('pair') })}
            {session && button(t.forget, () => setConfirm(true))}
          </div>}
        </section>}
      </div>
    </main>
  )
}
