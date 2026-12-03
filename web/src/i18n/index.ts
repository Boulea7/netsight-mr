import { createContext, useContext } from 'react'

export type Locale = 'zh-CN' | 'en-US'

export const LOCALE_STORAGE_KEY = 'netsight_locale'

export const ZH_CN = {
  // Brand & Navigation
  appTitle: 'NetSight MR 智视扫描',
  navPrimaryLabel: '空间主导航',
  navStage: '义眼',
  navStageFull: '空间义眼舞台',
  navSignals: '日志',
  navSignalsFull: '信号执行日志',
  navBridge: '联机',
  navBridgeFull: '联机引导与中枢',
  themeCyber: '岐路司',
  themeCtos: 'ctOS',
  themeSwitchToCtos: '切换至 ctOS 极简白玻璃主题',
  themeSwitchToCyber: '切换至岐路司光学暗色主题',
  sfxOn: '音效开',
  sfxMuted: '静音',
  sfxToggleEnable: '开启空间点击与锁定音效（悬停保持静音）',
  sfxToggleMute: '关闭空间提示音效',
  localeToggleLabel: '切换界面语言（简体中文 / English）',
  localeToggleShort: '中/EN',

  // Connection & Status Bar
  statusBarLabel: 'NetSight 空间状态栏',
  linkLive: '桥接实时在线',
  linkReconnecting: '断线重连中 ({sec}s)',
  linkConnecting: '正在连接桥接',
  linkProbing: '正在探测伴侣桥',
  linkUnpaired: '未配对 · 待引导',
  opticsLabel: '义眼',
  phaseScanning: '扫描中',
  phaseAcquiring: '凝视锁定',
  phaseLocked: '已锁定',
  phaseDeckOpen: '破译面板',
  metricCpu: 'CPU',
  metricMem: '内存',
  metricRam: 'RAM',
  metricUnavailable: '—',
  themeCyberFull: '岐路司光学',
  themeCtosFull: 'ctOS 极简',
  webspatialXr: 'WEBSPATIAL XR',
  unlockBtn: '解除锁定',

  // Spatial Stage & Empty/Unpaired Onboarding Card
  stageScanningHint: '凝视或点按空间设备节点即可展开实时画面与信号破译面板',
  stageQuickScan: '雷达扫描',
  stageScanningBusy: '扫描中…',
  stageQuickWizard: '联机向导',
  stageDeviceCount: '{count} 台真实设备',
  stageOpenDeck: '展开信号面板',
  stageNodeLocked: '已锁定',
  stageNodeLockPct: '锁定 {pct}%',
  stageNodeAnchored: '已钉入空间',
  stageUnpairedEyebrow: 'KIROSHI OPTICS · 零伪造实机联机',
  stageUnpairedTitle: '连接 Mac 伴侣桥，开启真实局域网空间扫描',
  stageUnpairedDesc:
    '已完全移除演示与假数据模式。NetSight MR 将直接探测本机 netdeck-bridge 并扫描局域网真实设备、协议中枢与实时视频流。',
  stageBridgeDetected: '检测到本机伴侣桥 · {service} v{version}（{hostname}）',
  stageBridgeOffline: '未在 {url} 检测到运行中的 netdeck-bridge',
  stageBridgeOfflineHint: '请在 Mac 上启动 netdeck-bridge 后点击重试，或在联机向导中填写局域网桥接地址。',
  stageZeroDevicesTitle: '伴侣桥已连接，尚未发现可交互设备',
  stageZeroDevicesDesc:
    '立即执行局域网实时雷达扫描，或在阶段 2 接入 Home Assistant、Matter、米家、ONVIF 摄像头与智能电视。',
  stageAutoPairCta: '一键配对 Mac 伴侣桥',
  stageOpenWizardCta: '打开四阶段联机向导',
  stageOpenHubsCta: '接入协议中枢 (阶段 2)',
  stageScanNowCta: '立即扫描局域网',
  stageRetryProbeCta: '重新探测 127.0.0.1:9477',
  stageCountsSummary: '实测 {total} 台 · 实时就绪 {live} · 待配对 {pairing}',

  // Device Status & Onboarding Status
  statusOnline: '在线',
  statusOffline: '离线',
  statusDimmed: '已调暗',
  statusIsolated: '已隔离',
  statusAlert: '告警',
  statusPairingRequired: '待配对',
  statusConfigured: '已配置',
  badgeLiveReady: '实时就绪',
  badgePairingRequired: '待配对',
  badgeConfigured: '已配置',

  // Device Kinds
  kindWorkstation: '工作站',
  kindMedia: '媒体终端',
  kindTv: '智能电视',
  kindSpeaker: '音箱',
  kindSmartNode: '智能节点',
  kindCamera: '监控镜头',
  kindHub: '协议中枢',
  kindCompute: '算力主机',

  // Live Device Feed & Kiroshi Optical Diagnostic Card
  feedAriaLabel: '{name} 的实时画面与诊断',
  feedSourceMjpeg: '实时 MJPEG 流',
  feedSourceHls: '实时视频流',
  feedSourceWhep: '实时 WHEP 低延迟流',
  feedSourceDiagnostic: '岐路司光学诊断',
  feedNoStreamTitle: '暂无实时视频流',
  feedBridgeUnpairedTitle: '伴侣桥尚未配对',
  feedStreamErrorTitle: '视频流连接中断',
  feedNoStreamDesc: '该设备当前未提供实时画面通道，以下为实测协议与网络诊断信息。',
  feedBridgeUnpairedDesc: '完成 Mac 伴侣桥配对后即可拉取真实监控与屏幕画面流。',
  feedStreamErrorDesc: '视频流返回异常，请检查设备供电、RTSP/ONVIF 凭据或重新拉流。',
  feedDiagProtocol: '协议',
  feedDiagIp: '地址',
  feedDiagStatus: '接入状态',
  feedDiagVendor: '厂商 / 型号',
  feedDiagHint: '配对提示',
  feedOpenHubsBtn: '前往协议中枢配置',
  feedRetryStreamBtn: '重试视频流',
  feedGazeDropBtn: '投送至 GazeDrop XR',
  feedLatency: '延迟 {ms}ms',
  feedSignal: '信号 {dbm} dBm',
  feedPort: '端口 {port}',
  feedSwitchSource: '切换流源',
  feedLiveBadge: '实时',

  // Signal Action Deck & Hold-to-Breach (1.5s)
  deckEyebrow: '信号破译面板 · 目标已锁定',
  deckAriaLabel: '{name} 的信号破译面板',
  deckClose: '收起',
  deckCloseAria: '关闭信号面板',
  ramBudgetLabel: '接入仓 RAM 预算',
  ramRechargeUnit: '+{rate} RAM/秒',
  ramNeed: '需要 {cost} RAM',
  ramCostPreview: '消耗 -{cost} RAM',
  ramReady: '就绪',
  tier1Badge: '一级 · 侦察',
  tier2Badge: '二级 · 控制',
  tier3Badge: '三级 · 高危破译锁',
  tierHoldHint: '长按 {sec} 秒确认破译',
  tierRestoreHint: '长按 {sec} 秒恢复链路',
  actionExec: '执行',
  actionLowRam: 'RAM 不足',
  actionBusy: '执行中…',
  actionBreaching: '破译安全门控中… {pct}%',
  actionRestoreNode: '恢复节点链路',
  actionEmptyTitle: '该设备暂无可执行动作',
  actionEmptyDesc: '设备处于待配对或仅发现状态，请先在阶段 2 协议中枢绑定真实凭据。',
  actionOpenHubsBtn: '配置该设备协议中枢',

  // Bezier Tether
  tetherTx: '注入 // {action}',
  tetherLink: '链路 {ms}ms · {dbm}dBm',

  // Signal Log View
  logEyebrow: '实时遥测与信号审计记录',
  logTitle: '信号执行日志',
  logReturnStage: '返回空间舞台',
  logHostCpuGpu: '宿主机 CPU / GPU',
  logHostMemory: '宿主机内存与热控',
  logCyberdeckRam: '接入仓 RAM 状态',
  logHostAwaiting: '等待伴侣桥实时遥测帧…',
  logHostThermal: '温度 {temp} · {state}',
  logHostThermalNa: '温度传感器不可用',
  logActiveNodes: '{count} 台已发现节点',
  logEmpty: '尚未下发任何真实信号指令。请在空间舞台锁定设备后执行侦察、控制或高危破译动作。',
  logLockBtn: '锁定目标',

  // 4-Stage Guided Onboarding Wizard (BridgeConnectView)
  wizardEyebrow: 'NETSIGHT v2 四阶段实机联机向导 · _netsight._tcp',
  wizardTitle: '岐路司联机与协议中枢',
  wizardReturnStage: '返回空间舞台',
  stage0Tab: '阶段 0 · 局域网雷达',
  stage1Tab: '阶段 1 · 伴侣桥配对',
  stage2Tab: '阶段 2 · 协议中枢',
  stage3Tab: '阶段 3 · 空间锚点',

  // Stage 0: Live LAN Radar
  stage0Title: '阶段 0 · 局域网实时雷达（0–3 秒）',
  stage0Subtitle: '实时探测本机与局域网 mDNS / 端口设备，区分「实时就绪」「待配对」与「已配置」。',
  stage0ScanBtn: '刷新局域网扫描',
  stage0ScanningBtn: '雷达扫描中…',
  stage0Total: '发现总数',
  stage0NeedPairTitle: '请先在阶段 1 完成伴侣桥配对以解锁完整局域网雷达',
  stage0NeedPairDesc: '健康检查接口显示当前伴侣桥已发现 {total} 台设备（实时就绪 {live} / 待配对 {pairing}）。',
  stage0GoStage1: '前往阶段 1 配对',
  stage0EmptyTitle: '本次扫描暂未发现局域网设备',
  stage0EmptyDesc: '点击上方刷新雷达，或前往阶段 2 手动添加 Home Assistant / ONVIF / 智能电视 / 算力主机。',
  stage0LastScan: '最近扫描：{time} · 耗时 {ms}ms',
  stage0ActionLock: '舞台锁定',
  stage0ActionConfigure: '去配置',
  stage0ActionPin: '钉入空间',

  // Stage 1: Mac Companion Bridge Pair
  stage1Title: '阶段 1 · Mac 伴侣桥一键配对',
  stage1Subtitle: '本机回环支持一键自动配对，局域网支持 6 位动态配对码；会话令牌持久化并支持断线指数退避重连（1s→15s）。',
  stage1UrlLabel: '伴侣桥服务地址',
  stage1ProbeBtn: '探测健康状态',
  stage1AutoPairTitle: '检测到本机回环伴侣桥，支持一键自动配对',
  stage1AutoPairBtn: '一键自动配对 (Loopback)',
  stage1AutoPairUnavailable: '当前伴侣桥未启用一键回环配对（或处于局域网远端模式），请使用下方 6 位动态配对码。',
  stage1CodeLabel: '6 位局域网动态配对码',
  stage1CodePlaceholder: '输入伴侣桥终端显示的 6 位配对码',
  stage1PairBtn: '配对并连接',
  stage1DisconnectBtn: '断开并清除本地会话',
  stage1WsStatus: 'WebSocket 遥测链路',
  stage1HealthInfo: '{service} v{version} · {hostname} · 模式: {mode}',
  stage1SessionSaved: '会话已加密保存至本机浏览器存储，刷新页面自动恢复连接。',
  stage1StatusIdle: '已自动探测 127.0.0.1:9477，点击一键配对或输入局域网 6 位配对码。',
  stage1StatusProbedAuto: '已连接至 {service} v{version}，可直接点击「一键自动配对」。',
  stage1StatusProbedLan: '已连接至 {service} v{version}，请输入终端显示的 6 位配对码。',
  stage1StatusLinked: '已建立实时 WebSocket 遥测连接（live 模式）。',
  stage1StatusReconnecting: 'WebSocket 已断开，正在按指数退避自动重连（第 {attempt} 次，{sec}s 后）…',
  stage1StatusSessionExpired: '本地保存的会话已失效，请重新一键配对或输入 6 位配对码。',
  stage1StatusDisconnected: '已断开伴侣桥并清除本地会话令牌。',

  // Stage 2: Protocol Hubs
  stage2Title: '阶段 2 · 多协议中枢接入',
  stage2Subtitle: '真实凭据仅发送给本机伴侣桥并以 0600 权限本地保存，接口绝不回传明文密钥。',
  stage2LockedNotice: '请先在阶段 1 配对伴侣桥后再配置协议中枢。',
  stage2RefreshHubs: '刷新中枢状态',
  stage2Configured: '已接入',
  stage2Connected: '已连通',
  stage2NotConfigured: '未接入',
  stage2SaveBtn: '保存并接入',
  stage2AddBtn: '添加设备',
  stage2RemoveBtn: '移除',
  stage2SavedOk: '已成功更新 {hub} 配置',
  stage2RemovedOk: '已移除 {hub} 配置',
  hubHaTitle: 'Home Assistant 中枢',
  hubHaEntities: '{count} 个实体',
  hubHaUrl: 'HA 服务地址',
  hubHaToken: '长期访问令牌 (LLAT)',
  hubMatterTitle: 'Matter 控制器服务',
  hubMatterNodes: '{count} 个节点',
  hubMatterWsUrl: 'Matter WebSocket 地址',
  hubMiioTitle: '米家 / miIO 局域网设备',
  hubMiioName: '设备名称',
  hubMiioIp: '局域网 IP',
  hubMiioToken: '32 位十六进制 Token',
  hubMiioModel: '设备型号（可选）',
  hubOnvifTitle: 'ONVIF / RTSP 实时监控',
  hubOnvifName: '摄像头名称',
  hubOnvifHost: '主机 / IP',
  hubOnvifPort: '端口（可选）',
  hubOnvifUser: '用户名（可选）',
  hubOnvifPass: '密码（可选）',
  hubOnvifRtsp: 'RTSP 流地址（可选）',
  hubTvTitle: '智能电视（webOS / Tizen / Cast / AirPlay）',
  hubTvName: '电视名称',
  hubTvProtocol: '协议类型',
  hubTvHost: '主机 / IP',
  hubTvPort: '端口（可选）',
  hubComputeTitle: '算力与工作站（SSH / ADB / WoL）',
  hubComputeName: '主机名称',
  hubComputeProtocol: '接入协议',
  hubComputeHost: '主机 / IP',
  hubComputeUser: 'SSH 用户名（可选）',
  hubComputeMac: 'MAC 地址（WoL 可选）',

  // Stage 3: Pin to Reality Spatial Anchors
  stage3Title: '阶段 3 · 钉入现实空间锚点',
  stage3Subtitle: '将真实设备绑定至物理空间 3D 坐标与视口锚点，刷新或重启后依然保持在现实对应位置。',
  stage3LockedNotice: '请先在阶段 1 配对伴侣桥后再管理空间锚点。',
  stage3SelectDevice: '选择要钉入空间的设备',
  stage3NoDevices: '暂无可绑定设备，请先在阶段 0 扫描或阶段 2 添加设备。',
  stage3RoomId: '空间区域 / 房间标识',
  stage3Label: '空间悬浮标签',
  stage3TapPadHint: '点按下方空间平面设置该设备在舞台中的锚点坐标（X: {x}%, Y: {y}%）',
  stage3CoordsLabel: '3D 世界坐标 (米)',
  stage3PinBtn: '钉入现实空间',
  stage3UnpinBtn: '解除锚点',
  stage3PinnedListTitle: '已绑定空间锚点（{count}）',
  stage3PinnedEmpty: '尚未绑定任何空间锚点。选中设备后点击「钉入现实空间」即可持久化保存。',
  stage3PinnedOk: '已将 {name} 钉入空间坐标',
  stage3UnpinnedOk: '已解除 {id} 的空间锚点',
  stage3WorldX: '空间坐标 X',
  stage3WorldY: '空间坐标 Y',
  stage3WorldZ: '空间坐标 Z',

  // Localized Error Fallbacks
  errBridgeUnreachable: '伴侣桥未连通，请确认 netdeck-bridge 已在宿主机启动',
  errActionFailed: '指令执行失败，请检查伴侣桥与设备状态',
  errAutoPairFailed: '本机自动配对失败，请改用 6 位局域网配对码',
  errPairFailed: '配对失败，请检查 6 位配对码是否有效',
  errScanFailed: '局域网雷达扫描失败，请稍后重试',
  errHubOpFailed: '协议中枢操作失败，请检查参数与连接',
  errAnchorSaveFailed: '空间锚点保存失败，请检查伴侣桥连接',
  errAnchorDeleteFailed: '空间锚点解除失败，请稍后重试',
} as const

export type TranslationKey = keyof typeof ZH_CN

export const EN_US: Record<TranslationKey, string> = {
  // Brand & Navigation
  appTitle: 'NetSight MR · Spatial Optics',
  navPrimaryLabel: 'Primary spatial navigation',
  navStage: 'Optics',
  navStageFull: 'Spatial Optics Stage',
  navSignals: 'Signals',
  navSignalsFull: 'Signal Execution Log',
  navBridge: 'Wizard',
  navBridgeFull: 'Onboarding Wizard & Hubs',
  themeCyber: 'Kiroshi',
  themeCtos: 'ctOS',
  themeSwitchToCtos: 'Switch to ctOS Minimal light glass theme',
  themeSwitchToCyber: 'Switch to Kiroshi Cyber-Optics dark theme',
  sfxOn: 'SFX On',
  sfxMuted: 'Muted',
  sfxToggleEnable: 'Enable opt-in spatial lock audio cues (silent on hover)',
  sfxToggleMute: 'Mute spatial audio cues',
  localeToggleLabel: 'Toggle UI language (Simplified Chinese / English)',
  localeToggleShort: '中/EN',

  // Connection & Status Bar
  statusBarLabel: 'NetSight spatial status bar',
  linkLive: 'BRIDGE LIVE',
  linkReconnecting: 'RECONNECTING ({sec}s)',
  linkConnecting: 'LINKING BRIDGE',
  linkProbing: 'PROBING BRIDGE',
  linkUnpaired: 'UNPAIRED · SETUP',
  opticsLabel: 'OPTICS',
  phaseScanning: 'SCANNING',
  phaseAcquiring: 'ACQUIRING',
  phaseLocked: 'LOCKED',
  phaseDeckOpen: 'BREACH DECK',
  metricCpu: 'CPU',
  metricMem: 'MEM',
  metricRam: 'RAM',
  metricUnavailable: '—',
  themeCyberFull: 'KIROSHI OPTICS',
  themeCtosFull: 'ctOS MINIMAL',
  webspatialXr: 'WEBSPATIAL XR',
  unlockBtn: 'Unlock',

  // Spatial Stage & Empty/Unpaired Onboarding Card
  stageScanningHint: 'Gaze-dwell or tap any live spatial node to open live video and Signal Breach Deck',
  stageQuickScan: 'LAN Radar',
  stageScanningBusy: 'Scanning…',
  stageQuickWizard: 'Setup Wizard',
  stageDeviceCount: '{count} live nodes',
  stageOpenDeck: 'Open Signal Deck',
  stageNodeLocked: 'LOCKED',
  stageNodeLockPct: 'LOCK {pct}%',
  stageNodeAnchored: 'PINNED',
  stageUnpairedEyebrow: 'KIROSHI OPTICS · LIVE HARDWARE ONLY',
  stageUnpairedTitle: 'Pair Your Mac Companion Bridge to Scan Real LAN Devices',
  stageUnpairedDesc:
    'Zero demo or fabricated devices. NetSight MR probes your local netdeck-bridge and discovers real LAN hardware, protocol hubs, and live video feeds.',
  stageBridgeDetected: 'Local Companion Bridge detected · {service} v{version} ({hostname})',
  stageBridgeOffline: 'No running netdeck-bridge detected at {url}',
  stageBridgeOfflineHint: 'Start netdeck-bridge on your Mac and retry, or open the Setup Wizard to enter a LAN bridge URL.',
  stageZeroDevicesTitle: 'Bridge Linked — No Devices Discovered Yet',
  stageZeroDevicesDesc:
    'Run a live LAN Radar scan or configure Home Assistant, Matter, Mi Home, ONVIF cameras, and Smart TVs in Stage 2.',
  stageAutoPairCta: '1-Tap Auto-Pair Mac Bridge',
  stageOpenWizardCta: 'Open 4-Stage Setup Wizard',
  stageOpenHubsCta: 'Configure Protocol Hubs (Stage 2)',
  stageScanNowCta: 'Scan LAN Radar Now',
  stageRetryProbeCta: 'Retry Probe 127.0.0.1:9477',
  stageCountsSummary: '{total} detected · {live} live ready · {pairing} pairing required',

  // Device Status & Onboarding Status
  statusOnline: 'ONLINE',
  statusOffline: 'OFFLINE',
  statusDimmed: 'DIMMED',
  statusIsolated: 'ISOLATED',
  statusAlert: 'ALERT',
  statusPairingRequired: 'PAIR REQ',
  statusConfigured: 'CONFIGURED',
  badgeLiveReady: 'LIVE READY',
  badgePairingRequired: 'PAIRING REQUIRED',
  badgeConfigured: 'CONFIGURED',

  // Device Kinds
  kindWorkstation: 'Workstation',
  kindMedia: 'Media',
  kindTv: 'Smart TV',
  kindSpeaker: 'Speaker',
  kindSmartNode: 'Smart Node',
  kindCamera: 'Camera',
  kindHub: 'Hub',
  kindCompute: 'Compute',

  // Live Device Feed & Kiroshi Optical Diagnostic Card
  feedAriaLabel: 'Live video feed and optical diagnostics for {name}',
  feedSourceMjpeg: 'LIVE MJPEG STREAM',
  feedSourceHls: 'LIVE VIDEO STREAM',
  feedSourceWhep: 'LIVE WHEP STREAM',
  feedSourceDiagnostic: 'KIROSHI OPTICAL DIAGNOSTIC',
  feedNoStreamTitle: 'No Active Video Stream',
  feedBridgeUnpairedTitle: 'Companion Bridge Unpaired',
  feedStreamErrorTitle: 'Live Stream Interrupted',
  feedNoStreamDesc: 'This hardware node does not expose an active video channel. Showing real protocol and network telemetry.',
  feedBridgeUnpairedDesc: 'Complete Mac Companion Bridge pairing to unlock live camera and screen streams.',
  feedStreamErrorDesc: 'Video transport returned an error. Check device power, RTSP/ONVIF credentials, or retry stream.',
  feedDiagProtocol: 'Protocol',
  feedDiagIp: 'Address',
  feedDiagStatus: 'Onboarding',
  feedDiagVendor: 'Vendor / Model',
  feedDiagHint: 'Pairing Hint',
  feedOpenHubsBtn: 'Open Protocol Hubs',
  feedRetryStreamBtn: 'Retry Stream',
  feedGazeDropBtn: 'Beam to GazeDrop XR',
  feedLatency: 'RTT {ms}ms',
  feedSignal: 'RSSI {dbm} dBm',
  feedPort: 'Port {port}',
  feedSwitchSource: 'Switch Source',
  feedLiveBadge: 'LIVE',

  // Signal Action Deck & Hold-to-Breach (1.5s)
  deckEyebrow: 'SIGNAL ACTION DECK · TARGET LOCKED',
  deckAriaLabel: 'Signal Action Deck for {name}',
  deckClose: 'ESC',
  deckCloseAria: 'Close Signal Deck',
  ramBudgetLabel: 'CYBERDECK RAM BUDGET',
  ramRechargeUnit: '+{rate} RAM/s',
  ramNeed: 'NEED {cost} RAM',
  ramCostPreview: 'COST -{cost} RAM',
  ramReady: 'READY',
  tier1Badge: 'TIER 1 · RECON',
  tier2Badge: 'TIER 2 · CONTROL',
  tier3Badge: 'TIER 3 · BREACH GUARD',
  tierHoldHint: 'HOLD {sec}s TO BREACH',
  tierRestoreHint: 'HOLD {sec}s TO RESTORE',
  actionExec: 'EXEC',
  actionLowRam: 'LOW RAM',
  actionBusy: 'SENDING…',
  actionBreaching: 'Breaching safety gate… {pct}%',
  actionRestoreNode: 'Restore Node',
  actionEmptyTitle: 'No Executable Actions Available',
  actionEmptyDesc: 'This node requires protocol pairing before commands can execute. Configure credentials in Stage 2.',
  actionOpenHubsBtn: 'Configure Protocol Hub',

  // Bezier Tether
  tetherTx: 'TX // {action}',
  tetherLink: 'LINK {ms}ms · {dbm}dBm',

  // Signal Log View
  logEyebrow: 'LIVE TELEMETRY & SIGNAL ARCHIVE',
  logTitle: 'Signal Execution Log',
  logReturnStage: 'Return to Stage',
  logHostCpuGpu: 'HOST CPU / GPU',
  logHostMemory: 'HOST MEMORY & THERMALS',
  logCyberdeckRam: 'CYBERDECK RAM',
  logHostAwaiting: 'Awaiting live host telemetry from bridge…',
  logHostThermal: 'Thermal {temp} · {state}',
  logHostThermalNa: 'Thermal telemetry unavailable',
  logActiveNodes: '{count} discovered nodes',
  logEmpty: 'No Signal Actions dispatched yet. Lock onto any live spatial node on the Stage to execute Recon, Control, or Breach actions.',
  logLockBtn: 'Lock',

  // 4-Stage Guided Onboarding Wizard
  wizardEyebrow: 'NETSIGHT v2 GUIDED ONBOARDING WIZARD · _netsight._tcp',
  wizardTitle: 'Kiroshi Bridge & Protocol Hubs',
  wizardReturnStage: 'Return to Stage',
  stage0Tab: 'Stage 0 · LAN Radar',
  stage1Tab: 'Stage 1 · Bridge Pair',
  stage2Tab: 'Stage 2 · Protocol Hubs',
  stage3Tab: 'Stage 3 · Pin Reality',

  // Stage 0: Live LAN Radar
  stage0Title: 'Stage 0 · Live LAN Radar (0–3s)',
  stage0Subtitle: 'Real mDNS & port discovery reporting honest LIVE_READY, PAIRING_REQUIRED, and CONFIGURED status.',
  stage0ScanBtn: 'Refresh LAN Scan',
  stage0ScanningBtn: 'Scanning LAN…',
  stage0Total: 'Total Found',
  stage0NeedPairTitle: 'Pair Companion Bridge in Stage 1 to unlock full LAN Radar',
  stage0NeedPairDesc: 'Bridge health reports {total} discovered devices ({live} live ready, {pairing} pairing required).',
  stage0GoStage1: 'Continue to Stage 1 Pair',
  stage0EmptyTitle: 'No LAN Devices Discovered Yet',
  stage0EmptyDesc: 'Trigger a LAN scan above, or add Home Assistant, ONVIF cameras, Smart TVs, or Compute hosts in Stage 2.',
  stage0LastScan: 'Last scan: {time} · {ms}ms',
  stage0ActionLock: 'Lock on Stage',
  stage0ActionConfigure: 'Configure Hub',
  stage0ActionPin: 'Pin Anchor',

  // Stage 1: Mac Companion Bridge Pair
  stage1Title: 'Stage 1 · Mac Companion Bridge Pair',
  stage1Subtitle: '1-Tap Loopback Auto-Pair on this Mac or 6-digit ephemeral LAN claim code. Sessions persist locally with exponential-backoff WS reconnect (1s→15s).',
  stage1UrlLabel: 'Bridge Endpoint URL',
  stage1ProbeBtn: 'Probe Health',
  stage1AutoPairTitle: 'Local loopback bridge detected — 1-Tap Auto-Pair available',
  stage1AutoPairBtn: '1-Tap Auto-Pair (Loopback)',
  stage1AutoPairUnavailable: 'Loopback auto-pair is unavailable on this bridge (or remote LAN mode) — enter the 6-digit pairing code below.',
  stage1CodeLabel: '6-Digit LAN Pairing Code',
  stage1CodePlaceholder: 'Enter 6-digit bridge code',
  stage1PairBtn: 'Pair & Link',
  stage1DisconnectBtn: 'Disconnect & Forget Session',
  stage1WsStatus: 'WebSocket Telemetry Link',
  stage1HealthInfo: '{service} v{version} · {hostname} · mode: {mode}',
  stage1SessionSaved: 'Session token persisted locally — reloads reconnect automatically.',
  stage1StatusIdle: 'Auto-probing 127.0.0.1:9477. Use 1-Tap Auto-Pair or enter a 6-digit LAN pairing code.',
  stage1StatusProbedAuto: 'Reached {service} v{version} — 1-Tap Loopback Auto-Pair is ready.',
  stage1StatusProbedLan: 'Reached {service} v{version} — enter your 6-digit pairing code.',
  stage1StatusLinked: 'Connected to live netdeck-bridge WebSocket telemetry.',
  stage1StatusReconnecting: 'WebSocket closed — auto-reconnecting (attempt #{attempt} in {sec}s)…',
  stage1StatusSessionExpired: 'Stored session expired or revoked — please pair again.',
  stage1StatusDisconnected: 'Disconnected from bridge and cleared local session.',

  // Stage 2: Protocol Hubs
  stage2Title: 'Stage 2 · Protocol Hub Cards',
  stage2Subtitle: 'Credentials are sent directly to your local bridge and persisted chmod 0600 — secrets are never returned by GET.',
  stage2LockedNotice: 'Pair your Companion Bridge in Stage 1 before configuring Protocol Hubs.',
  stage2RefreshHubs: 'Refresh Hubs',
  stage2Configured: 'Configured',
  stage2Connected: 'Connected',
  stage2NotConfigured: 'Not Configured',
  stage2SaveBtn: 'Save & Connect',
  stage2AddBtn: 'Add Target',
  stage2RemoveBtn: 'Remove',
  stage2SavedOk: 'Saved {hub} configuration',
  stage2RemovedOk: 'Removed {hub} entry',
  hubHaTitle: 'Home Assistant Hub',
  hubHaEntities: '{count} entities',
  hubHaUrl: 'Home Assistant URL',
  hubHaToken: 'Long-Lived Access Token',
  hubMatterTitle: 'Matter Server',
  hubMatterNodes: '{count} nodes',
  hubMatterWsUrl: 'Matter WebSocket URL',
  hubMiioTitle: 'Mi Home / miIO LAN Device',
  hubMiioName: 'Device Name',
  hubMiioIp: 'LAN IP Address',
  hubMiioToken: '32-Hex Device Token',
  hubMiioModel: 'Model (optional)',
  hubOnvifTitle: 'ONVIF / RTSP Camera',
  hubOnvifName: 'Camera Name',
  hubOnvifHost: 'Host / IP',
  hubOnvifPort: 'Port (optional)',
  hubOnvifUser: 'Username (optional)',
  hubOnvifPass: 'Password (optional)',
  hubOnvifRtsp: 'RTSP URL (optional)',
  hubTvTitle: 'Smart TV (webOS / Tizen / Cast / AirPlay)',
  hubTvName: 'TV Name',
  hubTvProtocol: 'Protocol',
  hubTvHost: 'Host / IP',
  hubTvPort: 'Port (optional)',
  hubComputeTitle: 'Compute Host (SSH / ADB / WoL)',
  hubComputeName: 'Host Name',
  hubComputeProtocol: 'Protocol',
  hubComputeHost: 'Host / IP',
  hubComputeUser: 'SSH User (optional)',
  hubComputeMac: 'MAC Address (WoL optional)',

  // Stage 3: Pin to Reality Spatial Anchors
  stage3Title: 'Stage 3 · Pin to Reality Spatial Anchors',
  stage3Subtitle: 'Bind live physical devices to persistent 3D world & stage coordinates so Kiroshi tags stay pinned in place.',
  stage3LockedNotice: 'Pair your Companion Bridge in Stage 1 before managing spatial anchors.',
  stage3SelectDevice: 'Select Device to Pin',
  stage3NoDevices: 'No devices available yet — run Stage 0 LAN Radar or add hubs in Stage 2.',
  stage3RoomId: 'Room / Zone ID',
  stage3Label: 'Floating Tag Label',
  stage3TapPadHint: 'Click the spatial plane below to place the anchor (X: {x}%, Y: {y}%)',
  stage3CoordsLabel: '3D World Coordinates (m)',
  stage3PinBtn: 'Pin to Reality',
  stage3UnpinBtn: 'Unpin',
  stage3PinnedListTitle: 'Pinned Spatial Anchors ({count})',
  stage3PinnedEmpty: 'No spatial anchors pinned yet. Choose a device and click Pin to Reality.',
  stage3PinnedOk: 'Pinned {name} to spatial reality',
  stage3UnpinnedOk: 'Removed spatial anchor for {id}',
  stage3WorldX: 'World X',
  stage3WorldY: 'World Y',
  stage3WorldZ: 'World Z',

  // Localized Error Fallbacks
  errBridgeUnreachable: 'Bridge endpoint unreachable',
  errActionFailed: 'Action execution failed',
  errAutoPairFailed: 'Auto-pair failed',
  errPairFailed: 'Pairing failed',
  errScanFailed: 'LAN discovery scan failed',
  errHubOpFailed: 'Hub operation failed',
  errAnchorSaveFailed: 'Anchor save failed',
  errAnchorDeleteFailed: 'Anchor removal failed',
}

const DICTIONARIES: Record<Locale, Record<TranslationKey, string>> = {
  'zh-CN': ZH_CN,
  'en-US': EN_US,
}

export function detectDefaultLocale(): Locale {
  try {
    const saved = globalThis.localStorage?.getItem(LOCALE_STORAGE_KEY)
    if (saved === 'zh-CN' || saved === 'en-US') {
      return saved
    }
  } catch {
    // Ignore storage unavailability
  }
  const navLang = typeof navigator !== 'undefined' ? navigator.language || '' : ''
  if (navLang.toLowerCase().startsWith('zh')) {
    return 'zh-CN'
  }
  // Default to Simplified Chinese for first-launch PICO Space Pro UX
  return 'zh-CN'
}

export function saveLocale(locale: Locale): void {
  try {
    globalThis.localStorage?.setItem(LOCALE_STORAGE_KEY, locale)
  } catch {
    // Ignore storage unavailability
  }
}

export function translate(
  locale: Locale,
  key: TranslationKey,
  params?: Record<string, string | number>,
): string {
  const dict = DICTIONARIES[locale] ?? ZH_CN
  let text = dict[key] ?? ZH_CN[key] ?? key
  if (params) {
    for (const [k, v] of Object.entries(params)) {
      text = text.replaceAll(`{${k}}`, String(v))
    }
  }
  return text
}

/**
 * Formats network/runtime errors cleanly for the active locale so raw English browser
 * fetch errors (e.g. "TypeError: Failed to fetch") never leak onto Simplified Chinese UI.
 */
export function formatLocalizedError(
  locale: Locale,
  err: unknown,
  fallbackKey: TranslationKey,
): string {
  const raw = err instanceof Error ? err.message.trim() : ''
  if (locale === 'zh-CN') {
    const hasCjk = /[\u4e00-\u9fff]/.test(raw)
    if (hasCjk) return raw
    const httpMatch = raw.match(/\b(4\d\d|5\d\d)\b/)
    const base = translate(locale, fallbackKey)
    return httpMatch ? `${base} (HTTP ${httpMatch[1]})` : base
  }
  return raw || translate(locale, fallbackKey)
}

export interface I18nContextValue {
  locale: Locale
  setLocale: (locale: Locale) => void
  toggleLocale: () => void
  t: (key: TranslationKey, params?: Record<string, string | number>) => string
}

export const I18nContext = createContext<I18nContextValue>({
  locale: 'zh-CN',
  setLocale: () => {},
  toggleLocale: () => {},
  t: (key, params) => translate('zh-CN', key, params),
})

export function useI18n(): I18nContextValue {
  return useContext(I18nContext)
}
