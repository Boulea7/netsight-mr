package dev.netsight.mr.ui.i18n

import dev.netsight.mr.model.AppLanguage
import dev.netsight.mr.model.BridgeLinkState
import dev.netsight.mr.model.OnboardingStage
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.model.OpticsState
import dev.netsight.mr.model.ProtocolHubKind
import java.util.Locale

data class NetSightCopy(
    val lang: AppLanguage,
    val appTitle: String,
    val navOptics: String,
    val navWizard: String,
    val navAnchors: String,
    val statusLiveReady: String,
    val statusPairingRequired: String,
    val statusConfigured: String,
    val bridgeRadarStandby: String,
    val bridgeProbing: String,
    val bridgePairingRequired: String,
    val bridgeConnecting: String,
    val bridgeLiveConnected: String,
    val bridgeReconnecting: String,
    val bridgeUnreachable: String,
    val wizardTitle: String,
    val wizardSubtitle: String,
    val stage0Label: String,
    val stage0Title: String,
    val stage0Desc: String,
    val stage1Label: String,
    val stage1Title: String,
    val stage1Desc: String,
    val stage2Label: String,
    val stage2Title: String,
    val stage2Desc: String,
    val stage3Label: String,
    val stage3Title: String,
    val stage3Desc: String,
    val rescanLan: String,
    val scanningLan: String,
    val oneTapAutoPair: String,
    val probeBridge: String,
    val pairAndConnect: String,
    val bridgeUrlLabel: String,
    val pairCodeLabel: String,
    val pairCodeHint: String,
    val loopbackDetectedBadge: String,
    val tokenPersistedHint: String,
    val disconnectAndForget: String,
    val noBridgesFoundYet: String,
    val noLanDevicesYet: String,
    val noLanDevicesHint: String,
    val radarBannerScanning: String,
    val radarBannerPaired: String,
    val deckStandbyTitle: String,
    val deckStandbyBody: String,
    val deckOpenWizardCta: String,
    val ramBudgetTitle: String,
    val tier3SectionTitle: String,
    val holdToBreachTitle: String,
    val holdToBreachInstruction: String,
    val holdToBreachButtonIdle: String,
    val holdToBreachButtonCharging: String,
    val holdToBreachCancel: String,
    val pinAnchor: String,
    val unbindAnchor: String,
    val popOutVideo: String,
    val closeWindow: String,
    val beamToGazeDrop: String,
    val configureProtocolCta: String,
    val videoWindowTitle: String,
    val videoBackendRtsp: String,
    val videoBackendHls: String,
    val videoBackendMjpeg: String,
    val videoDiagnosticTitle: String,
    val videoDiagnosticNoStream: String,
    val videoDiagnosticPairingRequired: String,
    val videoDiagnosticGuide: String,
    val fullSpaceStage: String,
    val exitStage: String,
    val stageHeaderTitle: String,
    val stagePinInstruction: String,
    val anchorsTitle: String,
    val anchorsEmpty: String,
    val anchorPinnedLabel: String,
    val anchorUnpinnedLabel: String,
    val dwellFast: String,
    val dwellAuthentic: String,
    val themeCyber: String,
    val themeCtos: String,
    val sfxOn: String,
    val sfxMuted: String,
    val streamWindowOpen: String,
    val streamWindowClose: String,
    val submitHub: String,
    val hubPairedBadge: String,
    val hubReadyBadge: String,
    val hubPairRequiredBridgeNote: String,
    val hostTelemetryWaiting: String,
    val stepNext: String,
    val stepBack: String,
    val stepEnterOptics: String,
) {
    fun onboardingStatusLabel(status: OnboardingStatus): String = when (status) {
        OnboardingStatus.LIVE_READY -> statusLiveReady
        OnboardingStatus.PAIRING_REQUIRED -> statusPairingRequired
        OnboardingStatus.CONFIGURED -> statusConfigured
    }

    fun bridgeStateLabel(state: BridgeLinkState): String = when (state) {
        BridgeLinkState.RADAR_STANDBY -> bridgeRadarStandby
        BridgeLinkState.PROBING -> bridgeProbing
        BridgeLinkState.PAIRING_REQUIRED -> bridgePairingRequired
        BridgeLinkState.CONNECTING -> bridgeConnecting
        BridgeLinkState.LIVE_CONNECTED -> bridgeLiveConnected
        BridgeLinkState.RECONNECTING -> bridgeReconnecting
        BridgeLinkState.UNREACHABLE -> bridgeUnreachable
    }

    fun stageLabel(stage: OnboardingStage): String = when (stage) {
        OnboardingStage.STAGE_0_RADAR -> stage0Label
        OnboardingStage.STAGE_1_BRIDGE -> stage1Label
        OnboardingStage.STAGE_2_PROTOCOLS -> stage2Label
        OnboardingStage.STAGE_3_PIN_REALITY -> stage3Label
    }

    fun opticsStateLabel(state: OpticsState): String = when (state) {
        OpticsState.SCANNING -> if (lang == AppLanguage.ZH_CN) "扫描中" else "SCANNING"
        OpticsState.ACQUIRING -> if (lang == AppLanguage.ZH_CN) "凝视锁定中" else "ACQUIRING"
        OpticsState.LOCKED -> if (lang == AppLanguage.ZH_CN) "目标已锁定" else "LOCKED"
        OpticsState.DECK_OPEN -> if (lang == AppLanguage.ZH_CN) "破译就绪" else "BREACH DECK"
        OpticsState.EXECUTING -> if (lang == AppLanguage.ZH_CN) "指令执行中" else "EXECUTING"
        OpticsState.COOLDOWN -> if (lang == AppLanguage.ZH_CN) "冷却中" else "COOLDOWN"
    }

    fun hubTitle(kind: ProtocolHubKind): String = when (kind) {
        ProtocolHubKind.HOME_ASSISTANT -> if (lang == AppLanguage.ZH_CN) "Home Assistant 智能中枢" else "Home Assistant Hub"
        ProtocolHubKind.MATTER -> if (lang == AppLanguage.ZH_CN) "Matter 协议网关 (:5580)" else "Matter Server (:5580)"
        ProtocolHubKind.MI_HOME -> if (lang == AppLanguage.ZH_CN) "米家 / miIO 局域网设备" else "Mi Home / miIO LAN"
        ProtocolHubKind.ONVIF_CAMERA -> if (lang == AppLanguage.ZH_CN) "ONVIF / RTSP 实时监控" else "ONVIF / RTSP Camera"
        ProtocolHubKind.SMART_TV -> if (lang == AppLanguage.ZH_CN) "智能电视与投屏设备" else "Smart TV & Cast"
        ProtocolHubKind.COMPUTE -> if (lang == AppLanguage.ZH_CN) "SSH / ADB / WoL 算力主机" else "SSH / ADB / WoL Host"
    }

    fun hubSubtitle(kind: ProtocolHubKind): String = when (kind) {
        ProtocolHubKind.HOME_ASSISTANT -> if (lang == AppLanguage.ZH_CN) {
            "支持 REST/WS 实时状态订阅、灯光/空调/门锁控制及摄像头 WebRTC/代理流"
        } else {
            "REST + WS state sync, lights/climate/locks, and camera streams"
        }

        ProtocolHubKind.MATTER -> if (lang == AppLanguage.ZH_CN) {
            "直连 python-matter-server 或 matter.js WebSocket 网关"
        } else {
            "Direct WebSocket to python-matter-server or matter.js (:5580)"
        }

        ProtocolHubKind.MI_HOME -> if (lang == AppLanguage.ZH_CN) {
            "本地 UDP 54321 AES-128-CBC 控制或接入 HA 小米米家集成"
        } else {
            "Local miIO UDP 54321 AES-128-CBC or HA Xiaomi integration"
        }

        ProtocolHubKind.ONVIF_CAMERA -> if (lang == AppLanguage.ZH_CN) {
            "WS-Discovery 鉴权、RTSP 高通硬解实时画面与云台控制"
        } else {
            "ONVIF auth, hardware-decoded RTSP live view & PTZ"
        }

        ProtocolHubKind.SMART_TV -> if (lang == AppLanguage.ZH_CN) {
            "支持 LG webOS、Samsung Tizen、Chromecast 与 AirPlay 设备"
        } else {
            "LG webOS, Samsung Tizen, Chromecast & AirPlay targets"
        }

        ProtocolHubKind.COMPUTE -> if (lang == AppLanguage.ZH_CN) {
            "通过本机 SSH Agent、ADB 无线调试或网络唤醒（WoL）执行操作"
        } else {
            "SSH Agent telemetry, wireless ADB & Wake-on-LAN magic packets"
        }
    }
}

object NetSightI18n {
    fun defaultLanguage(): AppLanguage {
        val lang = Locale.getDefault().language.lowercase(Locale.US)
        return if (lang.startsWith("en")) AppLanguage.EN_US else AppLanguage.ZH_CN
    }

    fun copyFor(lang: AppLanguage): NetSightCopy = when (lang) {
        AppLanguage.ZH_CN -> ZH_COPY
        AppLanguage.EN_US -> EN_COPY
    }

    private val ZH_COPY = NetSightCopy(
        lang = AppLanguage.ZH_CN,
        appTitle = "NetSight MR 智视扫描",
        navOptics = "义眼扫描",
        navWizard = "联机引导",
        navAnchors = "空间锚点",
        statusLiveReady = "实时就绪",
        statusPairingRequired = "待配对",
        statusConfigured = "已配置",
        bridgeRadarStandby = "局域网直扫雷达",
        bridgeProbing = "正在探测伴侣桥...",
        bridgePairingRequired = "待配对伴侣桥",
        bridgeConnecting = "正在建立实时通道...",
        bridgeLiveConnected = "伴侣桥实时在线",
        bridgeReconnecting = "断线自动重连中...",
        bridgeUnreachable = "伴侣桥未连接",
        wizardTitle = "岐路司四步真实联机向导",
        wizardSubtitle = "零模拟假设备 · 自动扫描局域网真实硬件并绑定空间锚点",
        stage0Label = "0 · 雷达扫描",
        stage0Title = "阶段 0 · 局域网实时雷达（0–3秒）",
        stage0Desc = "设备端 NsdManager 与 Mac 伴侣桥（127.0.0.1:9477 / _netsight._tcp）同步扫描局域网真实目标。",
        stage1Label = "1 · 伴侣桥配对",
        stage1Title = "阶段 1 · Mac 伴侣桥一键自动配对",
        stage1Desc = "通过无线隧道连接本机 127.0.0.1:9477 时支持一键自动配对；令牌加密保存于设备安全存储，断线自动指数退避重连。",
        stage2Label = "2 · 协议中枢",
        stage2Title = "阶段 2 · 多协议真实设备中枢",
        stage2Desc = "按需接入 Home Assistant、Matter、米家、ONVIF 监控或智能电视，所有密钥仅安全存储于伴侣桥本地。",
        stage3Label = "3 · 钉入现实",
        stage3Title = "阶段 3 · 钉入现实空间（WorldAnchor）",
        stage3Desc = "进入全空间 MR 透视舞台，注视真实摄像头、电视、显示器或灯光，捏合即可永久绑定 3D 岐路司浮动标签。",
        rescanLan = "刷新雷达扫描",
        scanningLan = "雷达扫描中...",
        oneTapAutoPair = "一键自动配对本机伴侣桥",
        probeBridge = "探测健康状态",
        pairAndConnect = "配对并建立长连接",
        bridgeUrlLabel = "伴侣桥地址（无线隧道默认 http://127.0.0.1:9477）",
        pairCodeLabel = "6 位局域网配对码（非回环地址需要）",
        pairCodeHint = "输入伴侣桥终端显示的 6 位数字",
        loopbackDetectedBadge = "已探测到本机伴侣桥 · 支持一键免密配对",
        tokenPersistedHint = "已启用 EncryptedSharedPreferences 加密令牌持久化与自动重连",
        disconnectAndForget = "断开并清除已存令牌",
        noBridgesFoundYet = "正在监听 _netsight._tcp 与 127.0.0.1:9477，请在 Mac 启动 netdeck-bridge。",
        noLanDevicesYet = "当前未发现活跃局域网设备",
        noLanDevicesHint = "请确认 PICO Space Pro 与目标设备在同一局域网，或先配对 Mac 伴侣桥解锁完整扫描能力。",
        radarBannerScanning = "岐路司雷达运行中 · 注视或点选真实局域网目标锁定",
        radarBannerPaired = "伴侣桥实时同步中 · 注视设备展开指令与硬解画面",
        deckStandbyTitle = "快速破译面板待命",
        deckStandbyBody = "注视或点选左侧扫描到的真实设备，即可拉起实时硬解画面与分级控制指令。",
        deckOpenWizardCta = "打开 4 步联机向导",
        ramBudgetTitle = "神经接入 RAM 预算",
        tier3SectionTitle = "高危破译指令（需 1.5 秒长按捏合确认）",
        holdToBreachTitle = "高危操作 · 长按破译安全锁",
        holdToBreachInstruction = "持续捏合双指 / 按住手柄扳机 / 长按下方按钮 1.5 秒完成破译确认，松手立即中止。",
        holdToBreachButtonIdle = "按住 1.5 秒执行破译",
        holdToBreachButtonCharging = "正在破译确认中...",
        holdToBreachCancel = "取消中止",
        pinAnchor = "钉入现实锚点",
        unbindAnchor = "解除锚点",
        popOutVideo = "3D 悬浮监控窗",
        closeWindow = "关闭 [X]",
        beamToGazeDrop = "投送至 GazeDrop XR",
        configureProtocolCta = "去阶段 2 配置协议凭证",
        videoWindowTitle = "岐路司硬件解码悬浮视窗",
        videoBackendRtsp = "MEDIA3 RTSP 硬解",
        videoBackendHls = "MEDIA3 HLS 硬解",
        videoBackendMjpeg = "MJPEG 实时流",
        videoDiagnosticTitle = "岐路司光学诊断 · 无实时视频流",
        videoDiagnosticNoStream = "该目标当前未提供 RTSP / HLS / MJPEG 视频源。",
        videoDiagnosticPairingRequired = "该设备需要完成协议配对或摄像头凭据配置后才可解锁实时监控流。",
        videoDiagnosticGuide = "请前往「联机引导 -> 阶段 2」配置 ONVIF / Home Assistant / Mac 屏幕捕获，绝不展示虚假模拟画面。",
        fullSpaceStage = "全空间 MR 透视",
        exitStage = "退出全空间",
        stageHeaderTitle = "NETSIGHT MR · 岐路司全空间透视舞台",
        stagePinInstruction = "注视真实物理设备，点击下方标签或直接捏合将 3D 锚点永久钉入现实坐标",
        anchorsTitle = "现实空间 WorldAnchor 绑定与多模态追踪",
        anchorsEmpty = "尚未发现可锚定设备，请先在「联机引导」中扫描局域网或配对伴侣桥。",
        anchorPinnedLabel = "已永久绑定空间锚点",
        anchorUnpinnedLabel = "待绑定 · 注视物理设备并捏合即可钉入现实",
        dwellFast = "凝视锁定: 0.42s",
        dwellAuthentic = "凝视锁定: 2.0s",
        themeCyber = "岐路司暗黑",
        themeCtos = "ctOS 极简白",
        sfxOn = "战术音效 开",
        sfxMuted = "静音",
        streamWindowOpen = "开启 3D 视窗",
        streamWindowClose = "关闭 3D 视窗",
        submitHub = "保存并接入",
        hubPairedBadge = "已接入",
        hubReadyBadge = "待配置",
        hubPairRequiredBridgeNote = "请先在阶段 1 完成 Mac 伴侣桥配对，再在此保存多协议设备凭证。",
        hostTelemetryWaiting = "宿主机遥测待连接",
        stepNext = "下一步",
        stepBack = "上一步",
        stepEnterOptics = "进入义眼扫描界面",
    )

    private val EN_COPY = NetSightCopy(
        lang = AppLanguage.EN_US,
        appTitle = "NetSight MR",
        navOptics = "Optics",
        navWizard = "Setup",
        navAnchors = "Anchors",
        statusLiveReady = "LIVE READY",
        statusPairingRequired = "PAIRING REQUIRED",
        statusConfigured = "CONFIGURED",
        bridgeRadarStandby = "LAN Direct Radar",
        bridgeProbing = "Probing Companion Bridge...",
        bridgePairingRequired = "Bridge Pairing Required",
        bridgeConnecting = "Opening Live Channel...",
        bridgeLiveConnected = "Bridge Live",
        bridgeReconnecting = "Auto-Reconnecting...",
        bridgeUnreachable = "Bridge Offline",
        wizardTitle = "Kiroshi 4-Stage Real Onboarding",
        wizardSubtitle = "Zero fake demo devices · Discover real LAN hardware & bind 3D spatial anchors",
        stage0Label = "0 · LAN Radar",
        stage0Title = "Stage 0 · Instant Live LAN Radar (0–3s)",
        stage0Desc = "On-device Android NsdManager + Companion Bridge auto-probe (127.0.0.1:9477 / _netsight._tcp) discover real hardware immediately.",
        stage1Label = "1 · Mac Bridge",
        stage1Title = "Stage 1 · 1-Tap Mac Companion Bridge Pair",
        stage1Desc = "1-tap auto-pair over loopback (127.0.0.1:9477) with EncryptedSharedPreferences token persistence and automatic exponential-backoff WS reconnect.",
        stage2Label = "2 · Protocol Hubs",
        stage2Title = "Stage 2 · Multi-Protocol Hardware Hubs",
        stage2Desc = "Connect real Home Assistant, Matter (:5580), Mi Home, ONVIF RTSP Cameras, and Smart TVs. Credentials stay encrypted on your local bridge.",
        stage3Label = "3 · Pin Reality",
        stage3Title = "Stage 3 · Pin to Reality (WorldAnchors)",
        stage3Desc = "Enter Full Space MR passthrough, gaze at a physical camera, TV, monitor, or light, and pinch to bind a persistent 3D Kiroshi tag.",
        rescanLan = "Rescan LAN",
        scanningLan = "Scanning LAN...",
        oneTapAutoPair = "1-Tap Auto-Pair Local Bridge",
        probeBridge = "Probe Health",
        pairAndConnect = "Pair & Connect",
        bridgeUrlLabel = "Bridge Endpoint URL (default loopback http://127.0.0.1:9477)",
        pairCodeLabel = "6-Digit LAN Pairing Code (required off loopback)",
        pairCodeHint = "Enter 6-digit code printed by netdeck-bridge",
        loopbackDetectedBadge = "Local Companion Bridge Detected · 1-Tap Auto-Pair Ready",
        tokenPersistedHint = "EncryptedSharedPreferences token storage + automatic WS reconnect enabled",
        disconnectAndForget = "Disconnect & Clear Token",
        noBridgesFoundYet = "Listening for _netsight._tcp & 127.0.0.1:9477. Start netdeck-bridge on your Mac.",
        noLanDevicesYet = "No active LAN devices discovered yet",
        noLanDevicesHint = "Ensure Space Pro shares your LAN or pair Mac Companion Bridge for full mDNS/SSDP/ONVIF/ARP discovery.",
        radarBannerScanning = "Kiroshi LAN Radar active · Gaze or select a real device to lock",
        radarBannerPaired = "Bridge telemetry live · Lock any device for hardware video & quickhacks",
        deckStandbyTitle = "KIROSHI DECK STANDBY",
        deckStandbyBody = "Gaze or select any real discovered device to inspect hardware video feeds and tiered quickhacks.",
        deckOpenWizardCta = "Open 4-Stage Setup",
        ramBudgetTitle = "CYBERDECK RAM BUDGET",
        tier3SectionTitle = "CONFIRM-TIER BREACH (1.5s HOLD REQUIRED)",
        holdToBreachTitle = "CONFIRM-TIER BREACH SAFETY GATE",
        holdToBreachInstruction = "Hold pinch / controller trigger / button continuously for 1.5s to breach. Release early to abort safely.",
        holdToBreachButtonIdle = "HOLD 1.5s TO BREACH",
        holdToBreachButtonCharging = "BREACHING...",
        holdToBreachCancel = "ABORT",
        pinAnchor = "PIN TO REALITY",
        unbindAnchor = "UNBIND",
        popOutVideo = "3D VIDEO WINDOW",
        closeWindow = "CLOSE [X]",
        beamToGazeDrop = "BEAM TO GAZEDROP XR",
        configureProtocolCta = "Configure in Stage 2 Hubs",
        videoWindowTitle = "KIROSHI HARDWARE VIDEO WINDOW",
        videoBackendRtsp = "MEDIA3 RTSP HW",
        videoBackendHls = "MEDIA3 HLS HW",
        videoBackendMjpeg = "MJPEG LIVE",
        videoDiagnosticTitle = "KIROSHI DIAGNOSTIC · NO LIVE STREAM",
        videoDiagnosticNoStream = "This target does not expose an active RTSP, HLS, or MJPEG stream yet.",
        videoDiagnosticPairingRequired = "Device requires pairing or camera credentials before live video can decode.",
        videoDiagnosticGuide = "Configure ONVIF, Home Assistant, or Mac Display capture in Setup Stage 2. Zero simulated drawings.",
        fullSpaceStage = "FULL SPACE MR",
        exitStage = "EXIT STAGE",
        stageHeaderTitle = "NETSIGHT MR · FULL SPACE KIROSHI STAGE",
        stagePinInstruction = "Gaze at any physical device and pinch or tap below to bind a persistent 3D WorldAnchor",
        anchorsTitle = "Pin to Reality · WorldAnchors & Sensors",
        anchorsEmpty = "No discovered devices to anchor yet. Run Stage 0 LAN Radar or pair Mac Companion Bridge first.",
        anchorPinnedLabel = "Persistent WorldAnchor bound",
        anchorUnpinnedLabel = "Unbound · Gaze at device & pinch to pin in 3D space",
        dwellFast = "DWELL: 0.42s",
        dwellAuthentic = "DWELL: 2.0s",
        themeCyber = "KIROSHI DARK",
        themeCtos = "ctOS FROST",
        sfxOn = "SFX ON",
        sfxMuted = "MUTED",
        streamWindowOpen = "3D VIDEO WIN",
        streamWindowClose = "CLOSE VIDEO",
        submitHub = "SAVE & CONNECT",
        hubPairedBadge = "CONNECTED",
        hubReadyBadge = "UNCONFIGURED",
        hubPairRequiredBridgeNote = "Complete Stage 1 Mac Companion Bridge pairing first to store protocol credentials.",
        hostTelemetryWaiting = "Host telemetry standby",
        stepNext = "NEXT STAGE",
        stepBack = "PREVIOUS",
        stepEnterOptics = "ENTER KIROSHI OPTICS",
    )
}
