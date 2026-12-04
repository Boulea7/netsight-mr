package dev.netsight.mr.ui

import android.content.Context
import android.content.ContextWrapper
import android.content.res.Configuration
import android.content.res.Resources
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.interaction.collectIsHoveredAsState
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.input.VisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import dev.netsight.mr.R
import dev.netsight.mr.network.ComputerReadings
import dev.netsight.mr.network.ChannelProbeResult
import dev.netsight.mr.network.HostHttpException
import dev.netsight.mr.network.HostMonitor
import dev.netsight.mr.network.NetDeckBridgeClient
import dev.netsight.mr.network.PairScopeRejectedException
import dev.netsight.mr.network.SecureBridgeTokenStore
import dev.netsight.mr.network.computerOrigin
import dev.netsight.mr.network.HostSample
import dev.netsight.mr.network.measuredPercent
import dev.netsight.mr.network.withSample
import java.io.IOException
import java.text.DateFormat
import java.text.NumberFormat
import java.util.Date
import java.util.Locale
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

internal val Ink = PanelTokens.ink
private val Secondary = PanelTokens.secondary
private val Separator = PanelTokens.separator
private val Field = PanelTokens.field
private val Tint = PanelTokens.tint
private val ContentSurface = PanelTokens.surface
private val WindowShape = RoundedCornerShape(28.dp)

private enum class ChannelUiState { Idle, Checking, Ready, Missing }

private fun errorMessage(error: Exception, pairing: Boolean): Int = when {
    error is HostHttpException && error.status == 429 -> R.string.panel_error_limit
    error is HostHttpException && error.status in setOf(401, 403) ->
        if (pairing) R.string.panel_error_code else R.string.panel_error_expired
    error is PairScopeRejectedException -> R.string.panel_error_scope
    error is IOException -> R.string.panel_error_network
    else -> R.string.panel_error_data
}

@Composable
fun ComputerPanel() {
    val context = LocalContext.current.applicationContext
    val store = remember { SecureBridgeTokenStore(context) }
    val monitor = remember { HostMonitor() }
    val preferences = remember { context.getSharedPreferences("computer_panel", Context.MODE_PRIVATE) }
    var reduceTransparency by remember { mutableStateOf(preferences.getBoolean("solid_controls", false)) }
    val systemSolid = deviceNeedsSolidControls()
    val solid = reduceTransparency || systemSolid
    var english by remember { mutableStateOf(preferences.getBoolean("english", false)) }
    val locale = if (english) Locale.ENGLISH else Locale.SIMPLIFIED_CHINESE
    val res = remember(locale, context) {
        val configuration = Configuration(context.resources.configuration).apply { setLocale(locale) }
        context.createConfigurationContext(configuration).resources
    }

    var session by remember { mutableStateOf(store.load()) }
    var page by rememberSaveable { mutableStateOf(PanelPage.Home) }
    // Page from which Settings was opened, so platform back returns to the source screen.
    var settingsReturn by remember { mutableStateOf(PanelPage.Home) }
    var manual by rememberSaveable { mutableStateOf(false) }
    var address by remember { mutableStateOf(session?.baseUrl.orEmpty()) }
    var code by remember { mutableStateOf("") }
    var pairingError by remember { mutableStateOf<Int?>(null) }
    var pairing by remember { mutableStateOf(false) }
    var forgetting by remember { mutableStateOf(false) }
    var forget by remember { mutableStateOf(false) }
    var reload by remember { mutableIntStateOf(0) }
    // True while the "Change computer" form is open over a live session: the old poller pauses so
    // it cannot overwrite the address the user is editing or race the new pairing.
    var changeFormOpen by remember { mutableStateOf(false) }
    // Dedicated 403 insufficient_scope state; the session is retained and the panel stays put.
    var scopeMismatch by remember { mutableStateOf(false) }
    // Generation token for the polling loop: every (re)start takes a new epoch and late continuations
    // from a previous loop cannot apply state after the effect was cancelled or the session changed.
    val pollEpoch = remember { java.util.concurrent.atomic.AtomicLong(0) }
    var history by remember(session) { mutableStateOf(emptyList<HostSample>()) }
    val lastSample = history.firstOrNull { it.readings != null }
    var readError by remember(session) { mutableStateOf<Int?>(null) }
    var lastNetworkCheck by remember { mutableStateOf<CompletedCheck?>(null) }
    var channelState by remember { mutableStateOf(ChannelUiState.Idle) }
    var showHelp by remember { mutableStateOf(false) }
    var ctaProbing by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()

    LaunchedEffect(session, reload) {
        val paired = session ?: return@LaunchedEffect
        val epoch = pollEpoch.incrementAndGet()
        val reader = monitor.reader(paired)
        while (isActive) {
            if (pollEpoch.get() != epoch || session != paired) return@LaunchedEffect
            if (changeFormOpen) {
                delay(250)
                continue
            }
            try {
                val latest = reader.read()
                if (!isActive || pollEpoch.get() != epoch || session != paired) return@LaunchedEffect
                history = history.withSample(HostSample(System.currentTimeMillis(), latest))
                readError = null
                scopeMismatch = false
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (!isActive || pollEpoch.get() != epoch || session != paired) return@LaunchedEffect
                val authKind = classifyAuthError(e)
                if (authKind == PanelAuthKind.SessionExpired) {
                    // Only HTTP 401 invalidates the saved token. A 403 (including insufficient_scope)
                    // is a permission/version mismatch and must keep the pairing intact (review B1).
                    store.clear()
                    address = paired.baseUrl
                    manual = paired.baseUrl != NetDeckBridgeClient.DEFAULT_LOOPBACK_URL
                    changeFormOpen = false
                    scopeMismatch = false
                    session = null
                    pairingError = R.string.panel_error_expired
                    if (page != PanelPage.Network) page = PanelPage.Pair
                    return@LaunchedEffect
                }
                history = history.withSample(HostSample(System.currentTimeMillis(), null))
                if (authKind == PanelAuthKind.ScopeMismatch || authKind == PanelAuthKind.Forbidden) {
                    scopeMismatch = true
                    readError = R.string.panel_error_scope
                } else {
                    scopeMismatch = false
                    readError = errorMessage(e, pairing = false)
                }
            }
            delay(if (readError == null) 5_000 else 10_000)
        }
    }

    fun connect() {
        if (pairing) return
        val origin = if (manual) computerOrigin(address) else NetDeckBridgeClient.DEFAULT_LOOPBACK_URL
        if (origin == null) {
            pairingError = R.string.panel_error_address
            return
        }
        val pairCode = if (manual) code else null
        pairing = true
        pairingError = null
        scope.launch {
            try {
                val paired = monitor.pair(origin, pairCode)
                store.save(paired)
                session = paired
                address = paired.baseUrl
                code = ""
                changeFormOpen = false
                scopeMismatch = false
                page = PanelPage.Home
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                pairingError = when {
                    e is PairScopeRejectedException -> R.string.panel_error_scope
                    pairCode == null && e is HostHttpException && e.status == 403 ->
                        R.string.panel_error_network
                    else -> errorMessage(e, pairing = true)
                }
            } finally {
                pairing = false
            }
        }
    }

    // On the local (loopback) Pair screen, probe the companion channel once per entry/mode change so
    // the first-run screen can tell the user whether the tunnel exists before they tap the CTA (T05).
    // The effective Pair screen also covers the initial launch where page is still Home with no session.
    val showingPair = page == PanelPage.Pair ||
        (session == null && (page == PanelPage.Home || page == PanelPage.History))
    LaunchedEffect(showingPair, manual) {
        if (!showingPair || manual) {
            channelState = ChannelUiState.Idle
            return@LaunchedEffect
        }
        channelState = ChannelUiState.Checking
        channelState = when (monitor.probeChannel(NetDeckBridgeClient.DEFAULT_LOOPBACK_URL)) {
            ChannelProbeResult.Reachable -> ChannelUiState.Ready
            is ChannelProbeResult.Unreachable -> ChannelUiState.Missing
        }
    }

    // The main local CTA re-runs the short health probe (bounded ~2s) and only proceeds to 1-tap
    // auto-pair when the channel answers; otherwise it reveals the three copyable tunnel paths.
    fun connectLocalWithProbe() {
        if (pairing || ctaProbing) return
        scope.launch {
            ctaProbing = true
            channelState = ChannelUiState.Checking
            val probe = monitor.probeChannel(NetDeckBridgeClient.DEFAULT_LOOPBACK_URL)
            ctaProbing = false
            when (probe) {
                ChannelProbeResult.Reachable -> {
                    channelState = ChannelUiState.Ready
                    connect()
                }
                is ChannelProbeResult.Unreachable -> {
                    channelState = ChannelUiState.Missing
                    showHelp = true
                }
            }
        }
    }

    val screen = if (session == null && (page == PanelPage.Home || page == PanelPage.History)) PanelPage.Pair else page
    val scrolling = key(screen) { rememberScrollState() }
    // Platform back (PICO controller Y/B and system back) follows the pure PanelNavigation rules.
    // For the Exit target the callback is disabled, so the dispatcher falls through to finishing
    // the activity instead of trapping the user inside the panel (review B4 / T04).
    val backTarget = PanelNavigation.backTarget(
        page = page,
        hasSession = session != null,
        changeFormOpen = changeFormOpen,
        settingsReturn = settingsReturn,
    )
    val hostContext = LocalContext.current
    val backActivity = remember(hostContext) { hostContext.findComponentActivity() }
    DisposableEffect(backTarget, backActivity) {
        val activity = backActivity
        if (activity == null) return@DisposableEffect onDispose { }
        val callback = object : OnBackPressedCallback(backTarget !is PanelBackTarget.Exit) {
            override fun handleOnBackPressed() {
                when (val target = backTarget) {
                    is PanelBackTarget.GoTo -> {
                        // Leaving the Change-computer form by back/Cancel resumes the live poller.
                        changeFormOpen = false
                        page = target.page
                    }
                    PanelBackTarget.Exit -> Unit
                }
            }
        }
        activity.onBackPressedDispatcher.addCallback(activity, callback)
        onDispose { callback.remove() }
    }
    Column(Modifier.fillMaxSize().padding(10.dp), verticalArrangement = Arrangement.spacedBy(9.dp)) {
        BoxWithConstraints(Modifier.fillMaxWidth().toolbarSurface(solid)) {
            val narrowHeader = maxWidth < 360.dp
            Row(
                Modifier.fillMaxWidth()
                    .padding(horizontal = if (narrowHeader) 12.dp else 22.dp, vertical = 4.dp)
                    .semantics { contentDescription = res.getString(R.string.panel_nav_landmark) },
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(if (narrowHeader) 10.dp else 16.dp),
            ) {
                Image(painterResource(R.drawable.netsight_mark), contentDescription = null,
                    modifier = Modifier.size(28.dp).clip(RoundedCornerShape(7.dp)))
                Text("NetSight", color = Ink, fontSize = 19.sp, fontWeight = FontWeight.SemiBold,
                    maxLines = 1, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.weight(1f))
                if (screen != PanelPage.Settings) {
                    PanelButton(
                        if (narrowHeader) "" else res.getString(R.string.panel_settings),
                        enabled = !pairing && !forgetting,
                        icon = R.drawable.panel_settings_2,
                    ) {
                        code = ""
                        pairingError = null
                        changeFormOpen = false
                        settingsReturn = screen
                        page = PanelPage.Settings
                    }
                }
                PanelButton(res.getString(R.string.panel_language_short), icon = R.drawable.panel_globe) {
                    english = !english
                    preferences.edit().putBoolean("english", english).apply()
                }
            }
        }
        Column(
            Modifier.fillMaxWidth().weight(1f).clip(WindowShape).background(ContentSurface).verticalScroll(scrolling).padding(horizontal = 32.dp, vertical = 26.dp),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            Column(
                Modifier.widthIn(max = 680.dp).fillMaxWidth(),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                when (screen) {
                    PanelPage.Pair -> {
                        // T31: live inline validation for the manual form, mirroring the Web panel.
                        // The pure PairFormIssue rule is the single source shared with PanelPairValidationTest.
                        val formIssue = pairFormIssue(address, code, manual)
                        val addressInvalid = formIssue == PairFormIssue.AddressInvalid
                        val codeShort = formIssue == PairFormIssue.CodeIncomplete
                        val ctaBusy = pairing || ctaProbing
                        val ctaBlocked = manual && !ctaBusy &&
                            !pairCtaEnabled(address, code, manual, ctaBusy)
                        ComputerIdentity(
                            title = res.getString(R.string.panel_connect),
                            model = "",
                            subtitle = res.getString(if (manual) R.string.panel_remote_hint else R.string.panel_local_hint),
                        )
                        if (manual) {
                            PanelField(
                                label = res.getString(R.string.panel_address),
                                value = address,
                                enabled = !pairing,
                                helper = res.getString(
                                    if (addressInvalid) R.string.panel_hint_address_invalid
                                    else R.string.panel_hint_address,
                                ),
                                helperAlert = addressInvalid,
                            ) {
                                address = it
                                pairingError = null
                            }
                            PanelField(
                                label = res.getString(R.string.panel_code),
                                value = code,
                                secret = true,
                                enabled = !pairing,
                                helper = if (codeShort) {
                                    res.getString(R.string.panel_hint_code_incomplete, pairCodeRemaining(code))
                                } else {
                                    res.getString(R.string.panel_hint_code)
                                },
                                helperAlert = codeShort,
                                helperCount = "${code.length}/$PAIR_CODE_LENGTH",
                            ) {
                                code = it.filter { digit -> digit in '0'..'9' }.take(PAIR_CODE_LENGTH)
                                pairingError = null
                            }
                        } else {
                            ChannelStatus(channelState, res)
                            PairStepsCard(res)
                        }
                        pairingError?.let { Detail(res.getString(it), alert = true) }
                        if (showHelp || channelState == ChannelUiState.Missing) {
                            ChannelHelpCard(res)
                        }
                        PanelButton(
                            res.getString(when {
                                ctaBusy -> R.string.panel_loading
                                manual -> R.string.panel_pair
                                else -> R.string.panel_local
                            }),
                            primary = true,
                            enabled = pairCtaEnabled(address, code, manual, ctaBusy),
                            indeterminate = ctaBusy,
                            onClick = { if (manual) connect() else connectLocalWithProbe() },
                        )
                        // Explains why the primary CTA is disabled while the form is incomplete (T31).
                        if (ctaBlocked) {
                            FieldHint(res.getString(R.string.panel_hint_cta_need_fields))
                        }
                        // Single secondary path into the alternate connection mode, with a chevron.
                        PanelButton(
                            res.getString(if (manual) R.string.panel_tunnel else R.string.panel_other),
                            enabled = !pairing,
                            trailingIcon = R.drawable.panel_chevron_right,
                        ) {
                            manual = !manual
                            code = ""
                            pairingError = null
                            showHelp = false
                        }
                        PanelButton(res.getString(R.string.panel_how_to_connect), enabled = !pairing) {
                            showHelp = !showHelp
                        }
                        PanelButton(res.getString(R.string.net_title), enabled = !pairing) {
                            code = ""
                            page = PanelPage.Network
                        }
                        if (session != null) {
                            PanelButton(res.getString(R.string.panel_cancel), enabled = !pairing && !forgetting) {
                                // T21: Cancel aborts the Change-computer form back to the live Home panel.
                                changeFormOpen = false
                                code = ""
                                pairingError = null
                                page = PanelPage.Home
                            }
                        }
                    }
                    PanelPage.Home -> {
                        val computer = lastSample?.readings
                        ComputerIdentity(
                            title = computer?.hostname?.ifBlank { null } ?: res.getString(R.string.panel_home),
                            model = computer?.model.orEmpty(),
                            subtitle = listOfNotNull(computer?.model, computer?.os?.let(::displaySystem))
                                .filter { it.isNotBlank() }.joinToString(" · "),
                        )
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            val live = lastSample != null && readError == null
                            Box(Modifier.size(9.dp).clip(CircleShape).background(if (live) Tint else Secondary))
                            val label = when {
                                readError != null -> R.string.panel_offline
                                live -> R.string.panel_live
                                else -> R.string.panel_waiting
                            }
                            Detail(res.getString(label))
                            lastSample?.let {
                                Detail(res.getString(R.string.panel_last, DateFormat.getTimeInstance(DateFormat.MEDIUM, locale).format(Date(it.receivedAt))))
                            }
                        }
                        readError?.let {
                            Detail(res.getString(it), alert = true)
                            if (computer != null) Detail(res.getString(R.string.panel_stale))
                            PanelButton(res.getString(R.string.panel_retry), primary = true) { reload++ }
                        }
                        PanelButton(res.getString(R.string.net_title)) { page = PanelPage.Network }
                        if (computer != null) {
                            Metrics(computer, res, locale) { page = PanelPage.History }
                        } else if (history.isNotEmpty()) {
                            PanelButton(res.getString(R.string.panel_history)) { page = PanelPage.History }
                        }
                    }
                    PanelPage.History -> SampleHistory(history, res, locale) { page = PanelPage.Home }
                    PanelPage.Network -> HeadsetNetworkPanel(
                        res, locale, lastNetworkCheck,
                        onCompleted = { lastNetworkCheck = it },
                        onBack = { page = PanelPage.Home },
                    )
                    PanelPage.Settings -> {
                        Title(res.getString(R.string.panel_settings))
                        session?.let {
                            Detail(maskedHostPort(it.baseUrl, lastSample?.readings?.hostname))
                        }
                        TransparencyPreference(
                            label = res.getString(R.string.panel_liquid_glass),
                            enabled = !systemSolid,
                            checked = liquidGlassChecked(solid),
                            systemNote = if (systemSolid) res.getString(R.string.panel_system_display) else null,
                        ) { glassOn ->
                            // The stored preference is "solid controls"; the switch speaks glass semantics.
                            reduceTransparency = !glassOn
                            preferences.edit().putBoolean("solid_controls", !glassOn).apply()
                        }
                        if (forget && session != null) {
                            Detail(res.getString(R.string.panel_forget_ask))
                            PanelButton(
                                res.getString(if (forgetting) R.string.panel_forgetting else R.string.panel_forget),
                                primary = true,
                                destructive = true,
                                enabled = !forgetting,
                            ) {
                                val current = session ?: return@PanelButton
                                forgetting = true
                                scope.launch {
                                    // Revoke is best-effort inside forgetPanelSession; local clear always runs.
                                    forgetPanelSession(
                                        session = current,
                                        revoke = { monitor.revokePairing(it) },
                                        clearLocal = { store.clear() },
                                    )
                                    session = null
                                    code = ""
                                    address = ""
                                    manual = false
                                    readError = null
                                    scopeMismatch = false
                                    pairingError = null
                                    forget = false
                                    changeFormOpen = false
                                    forgetting = false
                                    page = PanelPage.Pair
                                }
                            }
                            PanelButton(res.getString(R.string.panel_cancel), enabled = !forgetting) { forget = false }
                        } else {
                            PanelButton(res.getString(R.string.panel_done), primary = true, enabled = !forgetting) { page = PanelPage.Home }
                            if (session != null) PanelButton(
                                res.getString(R.string.panel_change),
                                enabled = !forgetting,
                                trailingIcon = R.drawable.panel_chevron_right,
                            ) {
                                manual = true
                                code = ""
                                pairingError = null
                                changeFormOpen = true
                                page = PanelPage.Pair
                            }
                            // Destructive separation (DestructiveGap): extra vertical rhythm and a
                            // visually downgraded alert-tinted action rather than a loud equal button.
                            if (session != null) {
                                Spacer(Modifier.height(14.dp))
                                PanelButton(
                                    res.getString(R.string.panel_forget),
                                    enabled = !forgetting,
                                    destructive = true,
                                ) { forget = true }
                            }
                        }
                    }
                }
            }
        }
    }
}

internal fun displaySystem(os: String): String {
    val name = when (os.substringBefore('/').lowercase(Locale.ROOT)) {
        "darwin" -> "macOS"
        "windows" -> "Windows"
        "linux" -> "Linux"
        else -> return os
    }
    return when (val arch = os.substringAfter('/', "").lowercase(Locale.ROOT)) {
        "" -> name
        "amd64" -> "$name · x64"
        "arm64" -> "$name · ARM64"
        "386" -> "$name · x86"
        else -> "$name · $arch"
    }
}

/** Walks the ContextWrapper chain to the hosting ComponentActivity (PICO Spatial activity base). */
private tailrec fun Context.findComponentActivity(): ComponentActivity? = when (this) {
    is ComponentActivity -> this
    is ContextWrapper -> baseContext.findComponentActivity()
    else -> null
}

@Composable
private fun ComputerIdentity(title: String, model: String, subtitle: String) {
    // Only use a more specific silhouette when the companion identifies that form factor.
    val reported = model.lowercase(Locale.ROOT)
    val icon = when {
        listOf("macbook", "notebook", "laptop", "thinkpad").any { it in reported } -> R.drawable.panel_laptop
        "tower" in reported || "workstation" in reported -> R.drawable.panel_pc_case
        else -> R.drawable.panel_monitor
    }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(22.dp)) {
        Box(Modifier.size(76.dp).clip(RoundedCornerShape(20.dp)).background(PanelTokens.surfaceTint),
            contentAlignment = Alignment.Center) {
            Image(painterResource(icon), contentDescription = null, modifier = Modifier.size(43.dp),
                colorFilter = ColorFilter.tint(Tint))
        }
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(5.dp)) {
            Title(title)
            if (subtitle.isNotBlank()) Detail(subtitle)
        }
    }
}

@Composable
private fun ChannelStatus(state: ChannelUiState, res: Resources) {
    if (state == ChannelUiState.Idle) return
    val alert = state == ChannelUiState.Missing
    val dot = when (state) {
        ChannelUiState.Checking -> PanelTokens.warningDot
        ChannelUiState.Ready -> Tint
        ChannelUiState.Missing -> PanelTokens.alert
        ChannelUiState.Idle -> Secondary
    }
    val label = when (state) {
        ChannelUiState.Checking -> R.string.panel_channel_checking
        ChannelUiState.Ready -> R.string.panel_channel_ready
        ChannelUiState.Missing -> R.string.panel_channel_missing
        ChannelUiState.Idle -> R.string.panel_channel_checking
    }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        Box(Modifier.size(9.dp).clip(CircleShape).background(dot))
        Text(res.getString(label), color = if (alert) PanelTokens.alert else Secondary,
            fontSize = PanelTokens.BODY_SIZE.sp, lineHeight = PanelTokens.BODY_LINE.sp)
    }
}

/**
 * Three copyable first-run channel paths (tunnel tool / adb reverse / SSH reverse).
 * Commands mirror docs/PROTOCOL.md and skills/netsight/SKILL.md (T26 keeps them in sync).
 */
@Composable
private fun ChannelHelpCard(res: Resources) {
    Column(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp))
            .background(PanelTokens.surfaceTint)
            .border(1.dp, Separator, RoundedCornerShape(16.dp))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(res.getString(R.string.panel_help_intro), color = Ink,
            fontSize = PanelTokens.LABEL_SIZE.sp, lineHeight = 21.sp, fontWeight = FontWeight.Medium)
        listOf(
            R.string.panel_help_tunnel_label to R.string.panel_help_tunnel_cmd,
            R.string.panel_help_adb_label to R.string.panel_help_adb_cmd,
            R.string.panel_help_ssh_label to R.string.panel_help_ssh_cmd,
        ).forEach { (labelRes, cmdRes) ->
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(res.getString(labelRes), color = Secondary, fontSize = 14.sp,
                    fontWeight = FontWeight.Medium)
                SelectionContainer {
                    Text(
                        res.getString(cmdRes),
                        color = Ink,
                        fontSize = 13.sp,
                        lineHeight = 18.sp,
                        fontFamily = FontFamily.Monospace,
                        modifier = Modifier.fillMaxWidth()
                            .clip(RoundedCornerShape(8.dp))
                            .background(ContentSurface)
                            .border(1.dp, Separator, RoundedCornerShape(8.dp))
                            .padding(horizontal = 10.dp, vertical = 8.dp),
                    )
                }
            }
        }
    }
}

@Composable
private fun Metrics(host: ComputerReadings, res: Resources, locale: Locale, onHistory: () -> Unit) {
    val format = remember(locale) { NumberFormat.getNumberInstance(locale).apply { maximumFractionDigits = 1 } }
    val memoryUsed = host.memoryUsed
    val memoryTotal = host.memoryTotal
    val memoryDetail = if (memoryUsed != null && memoryTotal != null && memoryUsed >= 0 && memoryTotal > 0) {
        res.getString(R.string.panel_ram_detail, format.format(memoryUsed), format.format(memoryTotal))
    } else null
    val metrics = listOf(
        HostMetric(R.string.panel_cpu, R.drawable.panel_cpu, host.cpu),
        HostMetric(R.string.panel_ram, R.drawable.panel_memory_stick, host.memory, memoryDetail),
        HostMetric(R.string.panel_gpu, R.drawable.panel_gpu, host.gpu.takeUnless { host.gpuAvailable == false }),
    )
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween) {
        Text(res.getString(R.string.panel_overview), color = Ink, fontWeight = FontWeight.SemiBold,
            fontSize = PanelTokens.SECTION_SIZE.sp)
        PanelButton(res.getString(R.string.panel_history), onClick = onHistory)
    }
    Divider()
    BoxWithConstraints(Modifier.fillMaxWidth()) {
        if (maxWidth >= 550.dp) {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(26.dp)) {
                metrics.forEach { Meter(it, res, locale, Modifier.weight(1f)) }
            }
        } else {
            Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(18.dp)) {
                metrics.forEach { Meter(it, res, locale, Modifier.fillMaxWidth()) }
            }
        }
    }
}

private data class HostMetric(val label: Int, val icon: Int, val value: Float?, val detail: String? = null)

internal fun hostPercentFormatter(locale: Locale): NumberFormat =
    NumberFormat.getPercentInstance(locale).apply { maximumFractionDigits = 1 }

@Composable
private fun SampleHistory(history: List<HostSample>, res: Resources, locale: Locale, onBack: () -> Unit) {
    val clock = remember(locale) { java.text.SimpleDateFormat("HH:mm:ss", locale) }
    val percent = remember(locale) { hostPercentFormatter(locale) }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween) {
        Title(res.getString(R.string.panel_history))
        PanelButton(res.getString(R.string.panel_back_live), onClick = onBack)
    }
    Detail(res.getString(R.string.panel_history_scope))
    if (history.isEmpty()) {
        Detail(res.getString(R.string.panel_waiting))
        return
    }
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(9.dp)) {
        Row(Modifier.fillMaxWidth()) {
            listOf(
                R.string.panel_col_time,
                R.string.panel_col_cpu,
                R.string.panel_col_ram,
                R.string.panel_col_gpu,
            ).forEachIndexed { index, labelRes ->
                Text(res.getString(labelRes),
                    modifier = Modifier.weight(if (index == 0) 1.3f else 1f),
                    color = Secondary, fontSize = 14.sp, fontWeight = FontWeight.Medium)
            }
        }
        Divider()
        history.forEach { sample ->
            val data = sample.readings
            Row(Modifier.fillMaxWidth().heightIn(min = PanelTokens.HISTORY_ROW_MIN_HEIGHT_DP.dp)
                .semantics(mergeDescendants = true) {},
                verticalAlignment = Alignment.CenterVertically) {
                Text(clock.format(Date(sample.receivedAt)),
                    modifier = Modifier.weight(1.3f), color = Ink,
                    fontSize = PanelTokens.HISTORY_TIME_SIZE.sp,
                    style = TextStyle(fontFeatureSettings = "tnum"))
                if (data == null) {
                    Text(res.getString(R.string.panel_missed), modifier = Modifier.weight(3f),
                        color = Secondary, fontSize = PanelTokens.HISTORY_VALUE_SIZE.sp)
                } else {
                    val values = listOf(data.cpu, data.memory, data.gpu.takeUnless { data.gpuAvailable == false })
                    values.forEach { value ->
                        val measured = value.measuredPercent()
                        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Text(measured?.let { percent.format(it / 100f) } ?: res.getString(R.string.panel_unavailable),
                                color = if (measured == null) Secondary else Ink,
                                fontSize = PanelTokens.HISTORY_VALUE_SIZE.sp,
                                fontWeight = if (measured == null) FontWeight.Normal else FontWeight.Medium,
                                style = TextStyle(fontFeatureSettings = "tnum"))
                            if (measured != null) {
                                PanelProgressBar(measured / 100f, Modifier.width(56.dp).height(4.dp))
                            }
                        }
                    }
                }
            }
            Divider()
        }
    }
}

@Composable
private fun Meter(metric: HostMetric, res: Resources, locale: Locale, modifier: Modifier) {
    val measured = metric.value.measuredPercent()
    val formatter = remember(locale) { hostPercentFormatter(locale) }
    Column(modifier.padding(vertical = 4.dp), verticalArrangement = Arrangement.spacedBy(9.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Image(painterResource(metric.icon), contentDescription = null, modifier = Modifier.size(19.dp),
                colorFilter = ColorFilter.tint(Secondary))
            Text(res.getString(metric.label), color = Secondary,
                fontSize = PanelTokens.METRIC_LABEL_SIZE.sp, fontWeight = FontWeight.Medium)
        }
        Box(Modifier.heightIn(min = 43.dp), contentAlignment = Alignment.CenterStart) {
            Text(measured?.let { formatter.format(it / 100.0) } ?: res.getString(R.string.panel_unavailable),
                color = if (measured == null) Secondary else Ink,
                fontSize = if (measured == null) PanelTokens.BODY_SIZE.sp else PanelTokens.METRIC_VALUE_SIZE.sp,
                fontWeight = if (measured == null) FontWeight.Normal else FontWeight.SemiBold, maxLines = 1,
                style = TextStyle(fontFeatureSettings = "tnum"))
        }
        if (measured != null) {
            PanelProgressBar(measured / 100f, Modifier.fillMaxWidth().height(6.dp))
        }
        metric.detail?.let { Text(it, color = Secondary, fontSize = PanelTokens.LABEL_SIZE.sp, lineHeight = 21.sp) }
    }
}

@Composable
internal fun Title(label: String) = Text(label, color = Ink, fontWeight = FontWeight.SemiBold,
    fontSize = PanelTokens.TITLE_SIZE.sp, lineHeight = PanelTokens.TITLE_LINE.sp,
    maxLines = 2, overflow = TextOverflow.Ellipsis)

@Composable
internal fun Detail(label: String, alert: Boolean = false) = Text(label,
    fontSize = PanelTokens.BODY_SIZE.sp, lineHeight = PanelTokens.BODY_LINE.sp,
    color = if (alert) PanelTokens.alert else Secondary,
    modifier = if (alert) {
        Modifier.semantics { liveRegion = LiveRegionMode.Assertive }
    } else Modifier)

@Composable
internal fun Divider() = Spacer(Modifier.fillMaxWidth().height(1.dp).background(Separator))

/** Inline validation guidance under a field or next to a disabled CTA (T31). */
@Composable
private fun FieldHint(text: String, alert: Boolean = false) {
    Text(
        text,
        color = if (alert) PanelTokens.alert else Secondary,
        fontSize = 13.sp,
        lineHeight = 18.sp,
        modifier = Modifier.fillMaxWidth().semantics { liveRegion = LiveRegionMode.Polite },
    )
}

@Composable
private fun PanelField(
    label: String,
    value: String,
    secret: Boolean = false,
    enabled: Boolean,
    helper: String? = null,
    helperAlert: Boolean = false,
    helperCount: String? = null,
    onChange: (String) -> Unit,
) {
    var focused by remember { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(label, fontSize = PanelTokens.LABEL_SIZE.sp, color = Ink, fontWeight = FontWeight.Medium)
        BasicTextField(
            value = value, onValueChange = onChange, singleLine = true, enabled = enabled,
            textStyle = TextStyle(fontSize = 18.sp, color = Ink),
            keyboardOptions = KeyboardOptions(keyboardType = if (secret) KeyboardType.NumberPassword else KeyboardType.Uri),
            visualTransformation = if (secret) PasswordVisualTransformation() else VisualTransformation.None,
            cursorBrush = SolidColor(Ink), modifier = Modifier.fillMaxWidth().onFocusChanged { focused = it.hasFocus }.semantics { contentDescription = label },
            decorationBox = { inner ->
                Box(Modifier.fillMaxWidth().heightIn(min = 60.dp).clip(RoundedCornerShape(14.dp))
                    .background(Field)
                    .border(
                        if (focused) 2.dp else 1.dp,
                        if (focused) Tint else PanelTokens.fieldBorder,
                        RoundedCornerShape(14.dp),
                    )
                    .padding(horizontal = 16.dp, vertical = 12.dp), contentAlignment = Alignment.CenterStart) { inner() }
            },
        )
        if (helper != null || helperCount != null) {
            Row(
                Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                if (helper != null) {
                    Text(
                        helper,
                        color = if (helperAlert) PanelTokens.alert else Secondary,
                        fontSize = 13.sp,
                        lineHeight = 18.sp,
                        modifier = Modifier.weight(1f).semantics { liveRegion = LiveRegionMode.Polite },
                    )
                }
                if (helperCount != null) {
                    Text(helperCount, color = Secondary, fontSize = 13.sp,
                        style = TextStyle(fontFeatureSettings = "tnum"))
                }
            }
        }
    }
}

@Composable
internal fun PanelButton(
    label: String,
    primary: Boolean = false,
    enabled: Boolean = true,
    icon: Int? = null,
    trailingIcon: Int? = null,
    destructive: Boolean = false,
    indeterminate: Boolean = false,
    onClick: () -> Unit,
) {
    val shape = RoundedCornerShape(24.dp)
    val interactions = remember { MutableInteractionSource() }
    val hovered by interactions.collectIsHoveredAsState()
    val focused by interactions.collectIsFocusedAsState()
    val pressed by interactions.collectIsPressedAsState()
    val background = when {
        !enabled -> Field
        destructive && primary && pressed -> Color(0xFF6E2D18)
        destructive && primary && hovered -> Color(0xFF9C462B)
        destructive && primary -> PanelTokens.alert
        destructive && pressed -> Color(0xFFF2DDD3)
        destructive && hovered -> Color(0xFFF4E2D9)
        destructive -> PanelTokens.alertSurface
        primary && pressed -> PanelTokens.tintPressed
        primary && hovered -> PanelTokens.tintHover
        primary -> Tint
        pressed -> PanelTokens.ghostPressed
        hovered -> PanelTokens.ghostHover
        else -> PanelTokens.ghost
    }
    val labelColor = when {
        !enabled -> Secondary
        destructive && primary -> PanelTokens.onTint
        destructive -> PanelTokens.alert
        primary -> PanelTokens.onTint
        else -> Ink
    }
    Box(Modifier.heightIn(min = 60.dp).widthIn(min = 56.dp).clip(shape)
        .background(background)
        .border(2.dp, if (enabled && focused) Tint else Color.Transparent, shape)
        .clickable(interactionSource = interactions, indication = null, enabled = enabled, role = Role.Button, onClick = onClick)
        .padding(horizontal = if (primary) 26.dp else 14.dp, vertical = 12.dp), contentAlignment = Alignment.Center) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (icon != null) Image(painterResource(icon), null, Modifier.size(19.dp), colorFilter = ColorFilter.tint(labelColor))
            if (indeterminate) PanelBusyIndicator()
            Text(label, color = labelColor,
                fontSize = PanelTokens.BUTTON_SIZE.sp, fontWeight = FontWeight.Medium)
            if (trailingIcon != null) Image(painterResource(trailingIcon), null, Modifier.size(18.dp),
                colorFilter = ColorFilter.tint(labelColor))
        }
    }
}

/** Thin indeterminate moving segment used inside busy primary actions (T20). */
@Composable
private fun PanelBusyIndicator(modifier: Modifier = Modifier) {
    val transition = rememberInfiniteTransition(label = "panel-busy")
    val offset by transition.animateFloat(
        initialValue = -1f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(900, easing = LinearEasing), RepeatMode.Restart),
        label = "panel-busy-offset",
    )
    Canvas(modifier.width(44.dp).height(4.dp)) {
        drawRoundRect(Separator, cornerRadius = CornerRadius(2.dp.toPx(), 2.dp.toPx()))
        val segment = size.width * 0.38f
        val x = (offset * 0.5f + 0.5f) * (size.width - segment)
        drawRoundRect(Tint, topLeft = Offset(x, 0f), size = Size(segment, size.height),
            cornerRadius = CornerRadius(2.dp.toPx(), 2.dp.toPx()))
    }
}

/** Continuous thin track progress with progress-bar semantics, shared by meters and history rows. */
@Composable
internal fun PanelProgressBar(progress: Float, modifier: Modifier = Modifier) {
    val clamped = progress.coerceIn(0f, 1f)
    Canvas(modifier.semantics {
        progressBarRangeInfo = ProgressBarRangeInfo(clamped, 0f..1f)
    }) {
        val radius = size.height / 2f
        drawRoundRect(Separator, cornerRadius = CornerRadius(radius, radius))
        if (clamped > 0f) {
            drawRoundRect(Tint, size = Size(size.width * clamped, size.height),
                cornerRadius = CornerRadius(radius, radius))
        }
    }
}

/** Three-step first-run guide for the zero-device Pair screen (T21/X9). */
@Composable
private fun PairStepsCard(res: Resources) {
    val steps = listOf(R.string.panel_step_1, R.string.panel_step_2, R.string.panel_step_3)
    Column(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp))
            .background(PanelTokens.surfaceTint)
            .border(1.dp, Separator, RoundedCornerShape(16.dp))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        steps.forEachIndexed { index, stepRes ->
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Box(Modifier.size(26.dp).clip(CircleShape).background(Tint), contentAlignment = Alignment.Center) {
                    Text("${index + 1}", color = PanelTokens.onTint, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                }
                Text(res.getString(stepRes), color = Ink, fontSize = PanelTokens.LABEL_SIZE.sp,
                    lineHeight = 20.sp, modifier = Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun TransparencyPreference(label: String, enabled: Boolean, checked: Boolean, systemNote: String?,
    onChange: (Boolean) -> Unit) {
    val interactions = remember { MutableInteractionSource() }
    val focused by interactions.collectIsFocusedAsState()
    Row(
        Modifier.fillMaxWidth().heightIn(min = 60.dp).clip(RoundedCornerShape(14.dp))
            .border(2.dp, if (focused) Tint else Color.Transparent, RoundedCornerShape(14.dp))
            .toggleable(value = checked, interactionSource = interactions, indication = null, enabled = enabled,
                role = Role.Switch, onValueChange = onChange).padding(horizontal = 8.dp),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Column(Modifier.weight(1f)) {
            Text(label, color = Ink, fontSize = 18.sp, fontWeight = FontWeight.Medium)
            if (systemNote != null) Detail(systemNote)
        }
        Box(Modifier.size(width = 48.dp, height = 28.dp).clip(CircleShape)
            .background(if (checked) Tint else Color(0xFF839185)).padding(3.dp),
            contentAlignment = if (checked) Alignment.CenterEnd else Alignment.CenterStart) {
            Box(Modifier.size(22.dp).clip(CircleShape).background(ContentSurface))
        }
    }
}
