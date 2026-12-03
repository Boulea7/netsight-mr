package dev.netsight.mr.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import com.pico.spatial.ui.foundation.material.backgroundMaterial
import com.pico.spatial.ui.platform.HandController
import com.pico.spatial.ui.platform.HandControllerHapticType
import com.pico.spatial.ui.platform.LocalHandControllerHaptic
import com.pico.spatial.ui.platform.Material
import com.pico.spatial.ui.platform.ability.UpperLimbRenderMode
import com.pico.spatial.ui.platform.containers.LocalSpatialNavigator
import com.pico.spatial.ui.platform.containers.StageStyle
import dev.netsight.mr.NETSIGHT_MR_STAGE_ID
import dev.netsight.mr.VIDEO_STREAM_WINDOW_ID
import dev.netsight.mr.graphics.HoldToBreachRing
import dev.netsight.mr.graphics.KiroshiRadarBackdrop
import dev.netsight.mr.model.AppLanguage
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.NavSection
import dev.netsight.mr.model.NetSightThemeMode
import dev.netsight.mr.model.OnboardingStage
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.model.OpticsState
import dev.netsight.mr.model.PendingConfirmation
import dev.netsight.mr.model.RamBudget
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.model.SpatialDeviceAnchor
import dev.netsight.mr.ui.i18n.NetSightCopy
import dev.netsight.mr.ui.i18n.NetSightI18n
import dev.netsight.mr.ui.theme.NetSightPalette
import dev.netsight.mr.ui.theme.SpatialTokens
import dev.netsight.mr.ui.theme.paletteFor
import kotlinx.coroutines.launch

@Composable
fun NetSightHudScreen(
    controller: NetSightController,
    modifier: Modifier = Modifier,
) {
    val state by controller.state.collectAsState()
    val palette = paletteFor(state.themeMode)
    val copy = NetSightI18n.copyFor(state.language)
    val navigator = LocalSpatialNavigator.current
    val haptic = LocalHandControllerHaptic.current
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    // Deliberate PICO HyperSense haptics strictly on lock/breach/pin commits (zero hover buzz).
    LaunchedEffect(state.lastHapticEvent.seq) {
        if (state.lastHapticEvent.seq <= 0L) return@LaunchedEffect
        val pulse = when (state.lastHapticEvent.kind) {
            SpatialHapticPulseKind.LOCK_COMMIT -> HandControllerHapticType.Press
            SpatialHapticPulseKind.BREACH_COMPLETE -> HandControllerHapticType.custom(85, 220, 90)
            SpatialHapticPulseKind.ANCHOR_PINNED -> HandControllerHapticType.Step
        }
        runCatching { haptic.feedback(pulse, HandController.Right) }
    }

    val infiniteTransition = rememberInfiniteTransition(label = "optics-clock")
    val animTimeSec by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 60f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 60_000, easing = LinearEasing),
            repeatMode = RepeatMode.Restart,
        ),
        label = "shader-time",
    )

    val openFullSpaceStage: () -> Unit = {
        controller.startFullSpaceTracking()
        scope.launch {
            runCatching {
                navigator.openStage(
                    NETSIGHT_MR_STAGE_ID,
                    StageStyle.Mixed,
                    android.os.Bundle(),
                    UpperLimbRenderMode.Default,
                )
            }
        }
    }

    val openVideoWindow: () -> Unit = {
        controller.setVideoWindowOpen(true)
        runCatching {
            navigator.openWindowContainer(
                VIDEO_STREAM_WINDOW_ID,
                VIDEO_STREAM_WINDOW_ID,
                android.os.Bundle(),
            )
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .backgroundMaterial(true, Material.Thin)
            .background(palette.glassWindowBg)
            .padding(18.dp),
    ) {
        Column(
            modifier = Modifier.fillMaxSize(),
            verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
        ) {
            Row(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
            ) {
                LeadingSpatialRail(
                    selected = state.navSection,
                    language = state.language,
                    bridgeConnected = state.bridgeConnected,
                    palette = palette,
                    copy = copy,
                    onSelect = controller::setNavSection,
                    onToggleLanguage = controller::toggleLanguage,
                )

                AnimatedContent(
                    targetState = state.navSection,
                    transitionSpec = {
                        fadeIn(animationSpec = spring(stiffness = Spring.StiffnessMediumLow)) togetherWith
                            fadeOut(animationSpec = spring(stiffness = Spring.StiffnessMediumLow))
                    },
                    label = "nav-section-transition",
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                ) { section ->
                    when (section) {
                        NavSection.OPTICS -> OpticsWorkbenchView(
                            state = state,
                            anchors = controller.effectiveAnchorsForCurrentDevices(),
                            authToken = controller.currentSessionToken,
                            palette = palette,
                            copy = copy,
                            timeSec = animTimeSec,
                            onHover = controller::onPointerHover,
                            onSelectDevice = controller::selectDevice,
                            onDismissDeck = controller::dismissDeck,
                            onTriggerAction = controller::triggerSignalAction,
                            onHoldBreachChanged = controller::setHoldToBreachPressed,
                            onCancelPending = controller::cancelPendingConfirmation,
                            onPinAnchor = { dev -> controller.pinWorldAnchorForDevice(dev) },
                            onDetachStreamWindow = openVideoWindow,
                            onHandOffGazeDrop = { dev -> controller.handOffToGazeDrop(context, dev) },
                            onRequestMjpegFallback = controller::requestMjpegFallback,
                            onOpenWizardStage = { stage ->
                                controller.setOnboardingStage(stage)
                                controller.setNavSection(NavSection.WIZARD)
                            },
                            onRescanLan = controller::triggerLanRescan,
                        )

                        NavSection.WIZARD -> OnboardingWizardView(
                            state = state,
                            palette = palette,
                            copy = copy,
                            timeSec = animTimeSec,
                            onSelectStage = controller::setOnboardingStage,
                            onRescanLan = controller::triggerLanRescan,
                            onSelectDeviceInOptics = controller::selectDevice,
                            onHandOffGazeDrop = { dev -> controller.handOffToGazeDrop(context, dev) },
                            onUrlChange = controller::updateBridgeUrl,
                            onPairCodeChange = controller::updatePairCode,
                            onProbeBridge = controller::probeBridgeHealth,
                            onAutoPairLocal = controller::autoPairLocalBridge,
                            onConnectPairCode = controller::connectWithPairCode,
                            onDisconnectBridge = controller::disconnectAndClearToken,
                            onSelectDiscoveredBridge = controller::selectDiscoveredBridge,
                            onSubmitProtocolHub = controller::submitProtocolHubConfig,
                            onPinAnchor = { dev -> controller.pinWorldAnchorForDevice(dev) },
                            onUnbindAnchor = controller::unbindWorldAnchor,
                            onEnterFullSpaceStage = openFullSpaceStage,
                            onEnterOptics = { controller.setNavSection(NavSection.OPTICS) },
                        )

                        NavSection.ANCHORS -> SpatialAnchorsView(
                            state = state,
                            palette = palette,
                            copy = copy,
                            onPinDevice = { dev -> controller.pinWorldAnchorForDevice(dev) },
                            onUnbindDevice = controller::unbindWorldAnchor,
                            onToggleDwell = controller::toggleGazeDwellPreset,
                            onEnterStage = openFullSpaceStage,
                            onOpenWizard = { controller.setNavSection(NavSection.WIZARD) },
                        )
                    }
                }
            }

            BottomOrnamentPill(
                state = state,
                palette = palette,
                copy = copy,
                onToggleTheme = controller::toggleTheme,
                onToggleMute = controller::toggleMute,
                onToggleVideoWindow = {
                    if (state.videoWindowOpen) {
                        controller.setVideoWindowOpen(false)
                        runCatching {
                            navigator.closeWindowContainer(VIDEO_STREAM_WINDOW_ID, VIDEO_STREAM_WINDOW_ID)
                        }
                    } else {
                        openVideoWindow()
                    }
                },
                onOpenFullSpace = openFullSpaceStage,
            )
        }
    }
}

@Composable
private fun LeadingSpatialRail(
    selected: NavSection,
    language: AppLanguage,
    bridgeConnected: Boolean,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onSelect: (NavSection) -> Unit,
    onToggleLanguage: () -> Unit,
) {
    Column(
        modifier = Modifier
            .width(SpatialTokens.RailWidth)
            .fillMaxHeight()
            .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
            .background(palette.glassCardBg)
            .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.OuterRadius))
            .padding(vertical = 14.dp, horizontal = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(CircleShape)
                .background(palette.primaryAccent.copy(alpha = 0.16f))
                .border(BorderStroke(1.5.dp, if (bridgeConnected) palette.successAccent else palette.primaryAccent), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = "NS",
                color = if (bridgeConnected) palette.successAccent else palette.primaryAccent,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
        }

        RailItem(
            code = "OPT",
            label = copy.navOptics,
            selected = selected == NavSection.OPTICS,
            palette = palette,
            onClick = { onSelect(NavSection.OPTICS) },
        )
        RailItem(
            code = "NET",
            label = copy.navWizard,
            selected = selected == NavSection.WIZARD,
            palette = palette,
            onClick = { onSelect(NavSection.WIZARD) },
        )
        RailItem(
            code = "ANC",
            label = copy.navAnchors,
            selected = selected == NavSection.ANCHORS,
            palette = palette,
            onClick = { onSelect(NavSection.ANCHORS) },
        )

        Spacer(modifier = Modifier.weight(1f))

        // Instant Simplified Chinese <-> English i18n switcher (>=60dp hit target)
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .sizeIn(minWidth = SpatialTokens.MinHitTarget, minHeight = SpatialTokens.MinHitTarget)
                .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                .background(palette.glassCardElevated)
                .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.InnerRadius))
                .clickable(role = Role.Button, onClick = onToggleLanguage),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = if (language == AppLanguage.ZH_CN) "中/EN" else "EN/中",
                color = palette.secondaryAccent,
                fontSize = 14.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
        }
    }
}

@Composable
private fun RailItem(
    code: String,
    label: String,
    selected: Boolean,
    palette: NetSightPalette,
    onClick: () -> Unit,
) {
    val bg = if (selected) palette.primaryAccent.copy(alpha = 0.22f) else Color.Transparent
    val borderColor = if (selected) palette.primaryAccent else palette.glassBorder.copy(alpha = 0.35f)
    val textColor = if (selected) palette.primaryAccent else palette.textSecondary

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .sizeIn(minWidth = SpatialTokens.MinHitTarget, minHeight = 68.dp)
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(bg)
            .border(BorderStroke(1.dp, borderColor), RoundedCornerShape(SpatialTokens.InnerRadius))
            .clickable(role = Role.Button, onClick = onClick)
            .padding(vertical = 10.dp, horizontal = 4.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
    ) {
        Text(
            text = code,
            color = textColor,
            fontSize = 15.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
        Spacer(modifier = Modifier.height(3.dp))
        Text(
            text = label,
            color = if (selected) palette.textPrimary else palette.textSecondary,
            fontSize = 14.sp,
            fontWeight = FontWeight.Medium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}

@Composable
private fun OpticsWorkbenchView(
    state: NetSightUiState,
    anchors: List<SpatialDeviceAnchor>,
    authToken: String?,
    palette: NetSightPalette,
    copy: NetSightCopy,
    timeSec: Float,
    onHover: (String?) -> Unit,
    onSelectDevice: (String) -> Unit,
    onDismissDeck: () -> Unit,
    onTriggerAction: (DeviceNode, SignalActionSpec) -> Unit,
    onHoldBreachChanged: (Boolean) -> Unit,
    onCancelPending: () -> Unit,
    onPinAnchor: (DeviceNode) -> Unit,
    onDetachStreamWindow: () -> Unit,
    onHandOffGazeDrop: (DeviceNode) -> Unit,
    onRequestMjpegFallback: (DeviceNode) -> Unit,
    onOpenWizardStage: (OnboardingStage) -> Unit,
    onRescanLan: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxSize(),
        horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        // Left/Center: Live Kiroshi Radar Backdrop + Non-Overlapping 2-Column Scrollable Tactical Grid + Docked Live Feed
        Box(
            modifier = Modifier
                .weight(1.42f)
                .fillMaxHeight()
                .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
                .background(palette.viewportBg)
                .border(BorderStroke(1.2.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.OuterRadius)),
        ) {
            KiroshiRadarBackdrop(
                timeSec = timeSec,
                gridColor = palette.viewportGrid,
                primaryColor = palette.primaryAccent,
                accentColor = palette.secondaryAccent,
                scanningActive = state.lanScanning || state.optics.lockedDeviceId == null,
                modifier = Modifier.fillMaxSize(),
            )

            val lockedDevice = state.lockedDevice
            val dwellLabel = if (state.authenticLongGazeDwell) "2.0s" else "0.42s"

            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                // Single-line top tactical status bar
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier.weight(1f),
                    ) {
                        StatusBadge(
                            text = copy.opticsStateLabel(state.optics.state),
                            accent = if (state.optics.state == OpticsState.LOCKED || state.optics.state == OpticsState.DECK_OPEN) {
                                palette.secondaryAccent
                            } else {
                                palette.primaryAccent
                            },
                            palette = palette,
                        )
                        Text(
                            text = state.statusBanner,
                            color = palette.textPrimary,
                            fontSize = 15.sp,
                            fontWeight = FontWeight.Medium,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }

                    Spacer(modifier = Modifier.width(8.dp))

                    val hostSummary = if (state.host.hasLiveTelemetry) {
                        buildString {
                            append("CPU ${state.host.cpuPercent.toInt()}%")
                            state.host.thermalC?.let { append(" · ${it.toInt()}°C") }
                        }
                    } else {
                        copy.hostTelemetryWaiting
                    }
                    StatusBadge(
                        text = hostSummary,
                        accent = if (state.host.hasLiveTelemetry) palette.successAccent else palette.primaryAccent,
                        palette = palette,
                    )
                }

                if (state.devices.isEmpty()) {
                    // Honest Kiroshi empty-radar guidance (zero fake demo devices!)
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth(),
                        contentAlignment = Alignment.Center,
                    ) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth(0.84f)
                                .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
                                .background(palette.glassCardElevated)
                                .border(BorderStroke(1.4.dp, palette.primaryAccent.copy(alpha = 0.7f)), RoundedCornerShape(SpatialTokens.OuterRadius))
                                .padding(22.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(12.dp),
                        ) {
                            Text(
                                text = copy.noLanDevicesYet,
                                color = palette.primaryAccent,
                                fontSize = 18.sp,
                                fontWeight = FontWeight.Bold,
                                fontFamily = FontFamily.Monospace,
                            )
                            Text(
                                text = copy.noLanDevicesHint,
                                color = palette.textSecondary,
                                fontSize = SpatialTokens.BodyText,
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap)) {
                                SpatialPillButton(
                                    label = copy.rescanLan,
                                    accent = palette.secondaryAccent,
                                    filled = false,
                                    palette = palette,
                                    onClick = onRescanLan,
                                )
                                SpatialPillButton(
                                    label = copy.deckOpenWizardCta,
                                    accent = palette.primaryAccent,
                                    filled = true,
                                    palette = palette,
                                    onClick = { onOpenWizardStage(OnboardingStage.STAGE_1_BRIDGE) },
                                )
                            }
                        }
                    }
                } else {
                    // Docked Live Hardware Video / Optical Diagnostic Card (zero overlap with target grid)
                    AnimatedVisibility(
                        visible = lockedDevice != null,
                        enter = fadeIn(spring(stiffness = Spring.StiffnessMediumLow)) +
                            expandVertically(spring(stiffness = Spring.StiffnessMediumLow)),
                        exit = fadeOut(tween(140)) + shrinkVertically(tween(160)),
                    ) {
                        if (lockedDevice != null) {
                            FloatingLiveFeedCard(
                                device = lockedDevice,
                                state = state,
                                authToken = authToken,
                                timeSec = timeSec,
                                palette = palette,
                                copy = copy,
                                onDetach = onDetachStreamWindow,
                                onOpenProtocolHub = { onOpenWizardStage(OnboardingStage.STAGE_2_PROTOCOLS) },
                                onRequestMjpegFallback = onRequestMjpegFallback,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(198.dp),
                            )
                        }
                    }

                    // Non-overlapping 2-column scrollable Kiroshi Tactical Grid (supports 1..32+ real LAN devices)
                    val orderedDevices = state.devices.sortedBy {
                        when (it.onboardingStatus) {
                            OnboardingStatus.LIVE_READY -> 0
                            OnboardingStatus.CONFIGURED -> 1
                            OnboardingStatus.PAIRING_REQUIRED -> 2
                        }
                    }
                    val anchorByDeviceId = anchors.associateBy { it.deviceId }

                    Column(
                        modifier = Modifier
                            .weight(1f)
                            .fillMaxWidth()
                            .verticalScroll(rememberScrollState()),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        orderedDevices.chunked(2).forEach { rowDevices ->
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                rowDevices.forEach { device ->
                                    val anchor = anchorByDeviceId[device.id] ?: SpatialDeviceAnchor(
                                        deviceId = device.id,
                                        kind = device.deviceKind,
                                        label = device.name,
                                        viewportX = 0.5f,
                                        viewportY = 0.5f,
                                        worldX = 0f,
                                        worldY = 1.25f,
                                        worldZ = -1.65f,
                                    )
                                    val isLocked = state.optics.lockedDeviceId == device.id
                                    val isAcquiring = state.optics.candidateDeviceId == device.id && !isLocked

                                    SpatialDeviceNodeChip(
                                        device = device,
                                        anchor = anchor,
                                        isLocked = isLocked,
                                        isAcquiring = isAcquiring,
                                        acquireProgress = if (isAcquiring) state.optics.acquireProgress else if (isLocked) 1f else 0f,
                                        dwellLabel = dwellLabel,
                                        language = state.language,
                                        palette = palette,
                                        copy = copy,
                                        modifier = Modifier
                                            .weight(1f)
                                            .heightIn(min = 96.dp)
                                            .pointerInput(device.id) {
                                                awaitPointerEventScope {
                                                    while (true) {
                                                        val event = awaitPointerEvent()
                                                        when (event.type) {
                                                            PointerEventType.Enter -> onHover(device.id)
                                                            PointerEventType.Exit -> onHover(null)
                                                        }
                                                    }
                                                }
                                            }
                                            .clickable(role = Role.Button) { onSelectDevice(device.id) },
                                    )
                                }
                                if (rowDevices.size == 1) {
                                    Spacer(modifier = Modifier.weight(1f))
                                }
                            }
                        }
                    }
                }
            }
        }

        // Right Column: Tiered Kiroshi Signal Action Deck + 1.5s Hold-to-Breach Ring + GazeDrop Handoff
        SignalActionDeckPanel(
            state = state,
            palette = palette,
            copy = copy,
            onTriggerAction = onTriggerAction,
            onHoldBreachChanged = onHoldBreachChanged,
            onCancelPending = onCancelPending,
            onPinAnchor = onPinAnchor,
            onDismissDeck = onDismissDeck,
            onDetachStreamWindow = onDetachStreamWindow,
            onHandOffGazeDrop = onHandOffGazeDrop,
            onOpenWizard = { onOpenWizardStage(OnboardingStage.STAGE_1_BRIDGE) },
            modifier = Modifier
                .weight(0.95f)
                .fillMaxHeight(),
        )
    }
}

@Composable
private fun SpatialDeviceNodeChip(
    device: DeviceNode,
    anchor: SpatialDeviceAnchor,
    isLocked: Boolean,
    isAcquiring: Boolean,
    acquireProgress: Float,
    dwellLabel: String,
    language: AppLanguage,
    palette: NetSightPalette,
    copy: NetSightCopy,
    modifier: Modifier = Modifier,
) {
    val scale by animateFloatAsState(
        targetValue = if (isLocked) 1.04f else if (isAcquiring) 1.02f else 1f,
        animationSpec = spring(stiffness = Spring.StiffnessMediumLow),
        label = "chip-scale",
    )
    val statusColor = when (device.onboardingStatus) {
        OnboardingStatus.LIVE_READY -> palette.successAccent
        OnboardingStatus.CONFIGURED -> palette.primaryAccent
        OnboardingStatus.PAIRING_REQUIRED -> palette.secondaryAccent
    }
    val borderCol = when {
        isLocked -> palette.secondaryAccent
        isAcquiring -> palette.primaryAccent
        else -> statusColor.copy(alpha = 0.65f)
    }
    val bgCol = if (isLocked || isAcquiring) palette.glassCardElevated else palette.glassCardBg

    val reticleColor = if (isLocked) palette.secondaryAccent else palette.primaryAccent
    Row(
        modifier = modifier
            .scale(scale)
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(bgCol.copy(alpha = if (isLocked || isAcquiring) 0.94f else 0.86f))
            .border(BorderStroke(if (isLocked) 2.dp else 1.2.dp, borderCol), RoundedCornerShape(SpatialTokens.InnerRadius))
            .drawWithContent {
                drawContent()
                if (isLocked || isAcquiring) {
                    val arm = 14.dp.toPx()
                    val stroke = 2.6.dp.toPx()
                    val inset = 4.dp.toPx()
                    val w = size.width
                    val h = size.height
                    // Crisp 4-corner Kiroshi reticle lock brackets
                    drawLine(reticleColor, Offset(inset, inset), Offset(inset + arm, inset), stroke, StrokeCap.Round)
                    drawLine(reticleColor, Offset(inset, inset), Offset(inset, inset + arm), stroke, StrokeCap.Round)
                    drawLine(reticleColor, Offset(w - inset - arm, inset), Offset(w - inset, inset), stroke, StrokeCap.Round)
                    drawLine(reticleColor, Offset(w - inset, inset), Offset(w - inset, inset + arm), stroke, StrokeCap.Round)
                    drawLine(reticleColor, Offset(inset, h - inset), Offset(inset + arm, h - inset), stroke, StrokeCap.Round)
                    drawLine(reticleColor, Offset(inset, h - inset - arm), Offset(inset, h - inset), stroke, StrokeCap.Round)
                    drawLine(reticleColor, Offset(w - inset - arm, h - inset), Offset(w - inset, h - inset), stroke, StrokeCap.Round)
                    drawLine(reticleColor, Offset(w - inset, h - inset - arm), Offset(w - inset, h - inset), stroke, StrokeCap.Round)
                }
            }
            .padding(horizontal = 14.dp, vertical = 12.dp),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Kiroshi circular iris dwell reticle (lights up with % ring while acquiring/locked)
        if (isAcquiring || isLocked) {
            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier
                    .size(44.dp)
                    .clip(CircleShape)
                    .background(Color(0xB8060D18)),
            ) {
                HoldToBreachRing(
                    progress = acquireProgress,
                    active = isAcquiring,
                    accentColor = palette.primaryAccent,
                    dangerColor = if (isLocked) palette.secondaryAccent else palette.primaryAccent,
                    trackColor = palette.glassBorder,
                    modifier = Modifier.fillMaxSize(),
                )
                Text(
                    text = if (isLocked) "✓" else "${(acquireProgress * 100).toInt()}%",
                    color = if (isLocked) palette.secondaryAccent else palette.primaryAccent,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }

        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = device.deviceKind.badgeCode,
                    color = if (isLocked) palette.secondaryAccent else palette.primaryAccent,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
                Text(
                    text = if (anchor.pinnedByUser) {
                        if (language == AppLanguage.ZH_CN) "3D 锚点" else "3D PIN"
                    } else {
                        copy.onboardingStatusLabel(device.onboardingStatus)
                    },
                    color = if (anchor.pinnedByUser) palette.successAccent else statusColor,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                )
            }
            Text(
                text = device.name,
                color = palette.textPrimary,
                fontSize = SpatialTokens.BodyText,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            val subline = when {
                isAcquiring -> if (language == AppLanguage.ZH_CN) {
                    "凝视 $dwellLabel 展开 · ${(acquireProgress * 100).toInt()}%"
                } else {
                    "HOLD GAZE ($dwellLabel) · ${(acquireProgress * 100).toInt()}%"
                }

                isLocked -> if (language == AppLanguage.ZH_CN) {
                    "已锁定 · 展开实时画面与指令"
                } else {
                    "LOCKED · LIVE FEED & DECK ACTIVE"
                }

                else -> device.formatMetricSubline()
            }
            Text(
                text = subline,
                color = if (isAcquiring || isLocked) palette.secondaryAccent else palette.textSecondary,
                fontSize = 14.sp,
                fontFamily = FontFamily.Monospace,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}

@Composable
private fun FloatingLiveFeedCard(
    device: DeviceNode,
    state: NetSightUiState,
    authToken: String?,
    timeSec: Float,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onDetach: () -> Unit,
    onOpenProtocolHub: () -> Unit,
    onRequestMjpegFallback: (DeviceNode) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(palette.glassCardElevated)
            .border(BorderStroke(1.5.dp, palette.secondaryAccent.copy(alpha = 0.85f)), RoundedCornerShape(SpatialTokens.InnerRadius))
            .padding(10.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = if (state.language == AppLanguage.ZH_CN) "实时 · ${device.name}" else "LIVE · ${device.name}",
                color = palette.secondaryAccent,
                fontSize = 14.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.weight(1f),
            )
            Box(
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .background(palette.primaryAccent.copy(alpha = 0.2f))
                    .border(BorderStroke(1.dp, palette.primaryAccent), RoundedCornerShape(10.dp))
                    .clickable(role = Role.Button, onClick = onDetach)
                    .padding(horizontal = 10.dp, vertical = 4.dp),
            ) {
                Text(
                    text = copy.popOutVideo,
                    color = palette.primaryAccent,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }

        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .clip(RoundedCornerShape(10.dp))
                .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(10.dp)),
        ) {
            LiveHardwareVideoSurface(
                device = device,
                liveMjpegFrame = if (state.liveFeedDeviceId == device.id) state.liveFeedFrame else null,
                mjpegStreamConnected = state.bridgeConnected,
                authToken = authToken,
                timeSec = timeSec,
                palette = palette,
                copy = copy,
                onOpenProtocolHub = onOpenProtocolHub,
                onRequestMjpegFallback = onRequestMjpegFallback,
            )
        }
    }
}

@Composable
private fun SignalActionDeckPanel(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onTriggerAction: (DeviceNode, SignalActionSpec) -> Unit,
    onHoldBreachChanged: (Boolean) -> Unit,
    onCancelPending: () -> Unit,
    onPinAnchor: (DeviceNode) -> Unit,
    onDismissDeck: () -> Unit,
    onDetachStreamWindow: () -> Unit,
    onHandOffGazeDrop: (DeviceNode) -> Unit,
    onOpenWizard: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val locked = state.lockedDevice
    Column(
        modifier = modifier
            .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
            .background(palette.glassCardBg)
            .border(BorderStroke(1.2.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.OuterRadius))
            .padding(18.dp),
        verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        SegmentedRamGauge(
            ram = state.ramBudget,
            palette = palette,
            copy = copy,
        )

        // Animate smoothly between standby, locked device deck, and 1.5s Hold-to-Breach safety gate
        val deckMode = when {
            state.pendingConfirmation != null -> "breach"
            locked == null -> "standby"
            else -> "deck:${locked.id}"
        }
        AnimatedContent(
            targetState = deckMode,
            transitionSpec = {
                fadeIn(animationSpec = spring(stiffness = Spring.StiffnessMediumLow)) togetherWith
                    fadeOut(animationSpec = tween(durationMillis = 140))
            },
            label = "signalDeckMode",
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
        ) { mode ->
            when {
                mode == "breach" && state.pendingConfirmation != null -> {
                    Box(
                        modifier = Modifier.fillMaxSize(),
                        contentAlignment = Alignment.Center,
                    ) {
                        Tier3HoldToBreachPanel(
                            pending = state.pendingConfirmation,
                            palette = palette,
                            copy = copy,
                            onHoldChanged = onHoldBreachChanged,
                            onCancel = onCancelPending,
                        )
                    }
                }

                mode == "standby" || locked == null -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.Center,
                        horizontalAlignment = Alignment.CenterHorizontally,
                    ) {
                        Text(
                            text = copy.deckStandbyTitle,
                            color = palette.primaryAccent,
                            fontSize = 18.sp,
                            fontWeight = FontWeight.Bold,
                            fontFamily = FontFamily.Monospace,
                        )
                        Spacer(modifier = Modifier.height(10.dp))
                        Text(
                            text = copy.deckStandbyBody,
                            color = palette.textSecondary,
                            fontSize = SpatialTokens.BodyText,
                            fontWeight = FontWeight.Medium,
                        )
                        Spacer(modifier = Modifier.height(18.dp))
                        SpatialPillButton(
                            label = copy.deckOpenWizardCta,
                            accent = palette.secondaryAccent,
                            filled = !state.bridgeConnected,
                            palette = palette,
                            onClick = onOpenWizard,
                        )
                    }
                }

                else -> {
                    Column(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = locked.name,
                                    color = palette.textPrimary,
                                    fontSize = SpatialTokens.TitleText,
                                    fontWeight = FontWeight.Bold,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = locked.subtitle.ifBlank {
                                        listOfNotNull(
                                            locked.deviceKind.displayLabel(state.language),
                                            locked.effectiveHost.takeIf { it.isNotBlank() },
                                        ).joinToString(" · ")
                                    },
                                    color = palette.textSecondary,
                                    fontSize = SpatialTokens.MetaText,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }

                            SpatialPillButton(
                                label = copy.closeWindow,
                                accent = palette.textSecondary,
                                filled = false,
                                palette = palette,
                                onClick = onDismissDeck,
                            )
                        }

                        val safeActions = locked.actions.filterNot { it.isDestructive }
                        val destructiveActions = locked.actions.filter { it.isDestructive }

                        Column(
                            modifier = Modifier
                                .weight(1f)
                                .verticalScroll(rememberScrollState()),
                            verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
                        ) {
                            if (locked.actions.isEmpty()) {
                                Column(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                                        .background(palette.glassCardElevated)
                                        .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.InnerRadius))
                                        .padding(14.dp),
                                    verticalArrangement = Arrangement.spacedBy(8.dp),
                                ) {
                                    Text(
                                        text = copy.onboardingStatusLabel(locked.onboardingStatus),
                                        color = palette.secondaryAccent,
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.Bold,
                                        fontFamily = FontFamily.Monospace,
                                    )
                                    Text(
                                        text = locked.pairingHint.ifBlank { copy.hubPairRequiredBridgeNote },
                                        color = palette.textSecondary,
                                        fontSize = SpatialTokens.MetaText,
                                    )
                                    SpatialPillButton(
                                        label = copy.configureProtocolCta,
                                        accent = palette.primaryAccent,
                                        filled = true,
                                        palette = palette,
                                        onClick = onOpenWizard,
                                        modifier = Modifier.fillMaxWidth(),
                                    )
                                }
                            } else {
                                safeActions.forEach { action ->
                                    SignalActionButton(
                                        action = action,
                                        availableRam = state.ramBudget.availableInt,
                                        palette = palette,
                                        onClick = { onTriggerAction(locked, action) },
                                    )
                                }

                                if (destructiveActions.isNotEmpty()) {
                                    Spacer(modifier = Modifier.height(SpatialTokens.DestructiveGap - SpatialTokens.MinGap))
                                    Text(
                                        text = copy.tier3SectionTitle,
                                        color = palette.dangerAccent,
                                        fontSize = 14.sp,
                                        fontWeight = FontWeight.Bold,
                                        fontFamily = FontFamily.Monospace,
                                    )
                                    destructiveActions.forEach { action ->
                                        SignalActionButton(
                                            action = action,
                                            availableRam = state.ramBudget.availableInt,
                                            palette = palette,
                                            onClick = { onTriggerAction(locked, action) },
                                        )
                                    }
                                }
                            }

                            // Spatial Anchor + Floating Video Window + GazeDrop XR Quick-Link
                            Spacer(modifier = Modifier.height(4.dp))
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                            ) {
                                SpatialPillButton(
                                    label = copy.pinAnchor,
                                    accent = palette.primaryAccent,
                                    filled = false,
                                    palette = palette,
                                    onClick = { onPinAnchor(locked) },
                                    modifier = Modifier.weight(1f),
                                )
                                SpatialPillButton(
                                    label = copy.popOutVideo,
                                    accent = palette.secondaryAccent,
                                    filled = false,
                                    palette = palette,
                                    onClick = onDetachStreamWindow,
                                    modifier = Modifier.weight(1f),
                                )
                            }

                            if (locked.canHandOffToGazeDrop) {
                                SpatialPillButton(
                                    label = copy.beamToGazeDrop,
                                    accent = palette.successAccent,
                                    filled = true,
                                    palette = palette,
                                    onClick = { onHandOffGazeDrop(locked) },
                                    modifier = Modifier.fillMaxWidth(),
                                )
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun Tier3HoldToBreachPanel(
    pending: PendingConfirmation,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onHoldChanged: (Boolean) -> Unit,
    onCancel: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(palette.dangerAccent.copy(alpha = 0.14f))
            .border(BorderStroke(1.6.dp, palette.dangerAccent), RoundedCornerShape(SpatialTokens.InnerRadius))
            .padding(18.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            text = copy.holdToBreachTitle,
            color = palette.dangerAccent,
            fontSize = 16.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
        Text(
            text = "${pending.action.label} → ${pending.deviceName} (${pending.action.ramCost} RAM)",
            color = palette.textPrimary,
            fontSize = SpatialTokens.BodyText,
            fontWeight = FontWeight.SemiBold,
        )

        Box(
            contentAlignment = Alignment.Center,
            modifier = Modifier.size(116.dp),
        ) {
            HoldToBreachRing(
                progress = pending.holdProgress,
                active = pending.holdActive,
                accentColor = palette.secondaryAccent,
                dangerColor = palette.dangerAccent,
                trackColor = palette.glassBorder,
                modifier = Modifier.fillMaxSize(),
            )
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Text(
                    text = "${(pending.holdProgress * 100).toInt()}%",
                    color = palette.textPrimary,
                    fontSize = 20.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
                if (pending.holdSource.isNotBlank()) {
                    Text(
                        text = pending.holdSource,
                        color = palette.secondaryAccent,
                        fontSize = 14.sp,
                        fontFamily = FontFamily.Monospace,
                    )
                }
            }
        }

        Text(
            text = copy.holdToBreachInstruction,
            color = palette.textSecondary,
            fontSize = SpatialTokens.MetaText,
        )

        // Press-and-hold 1.5s Compose gesture target (also responds hands-free to PICO pinch/trigger!)
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .heightIn(min = 64.dp)
                .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                .background(if (pending.holdActive) palette.dangerAccent else palette.dangerAccent.copy(alpha = 0.24f))
                .border(BorderStroke(1.5.dp, palette.dangerAccent), RoundedCornerShape(SpatialTokens.InnerRadius))
                .pointerInput(pending.confirmToken) {
                    detectTapGestures(
                        onPress = {
                            onHoldChanged(true)
                            tryAwaitRelease()
                            onHoldChanged(false)
                        },
                    )
                }
                .padding(horizontal = 16.dp, vertical = 14.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = if (pending.holdActive) {
                    "${copy.holdToBreachButtonCharging} ${(pending.holdProgress * 100).toInt()}%"
                } else {
                    copy.holdToBreachButtonIdle
                },
                color = if (pending.holdActive) palette.textOnAccent else palette.dangerAccent,
                fontSize = 15.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
        }

        Spacer(modifier = Modifier.height(SpatialTokens.DestructiveGap - 16.dp))

        SpatialPillButton(
            label = copy.holdToBreachCancel,
            accent = palette.textSecondary,
            filled = false,
            palette = palette,
            onClick = onCancel,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

@Composable
fun SegmentedRamGauge(
    ram: RamBudget,
    palette: NetSightPalette,
    copy: NetSightCopy,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(palette.glassCardElevated)
            .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.InnerRadius))
            .padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = copy.ramBudgetTitle,
                color = palette.textSecondary,
                fontSize = 14.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
            Text(
                text = "${ram.availableInt} / ${ram.max} RAM  (+${ram.rechargePerSec}/s)",
                color = palette.secondaryAccent,
                fontSize = 15.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
        }

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(5.dp),
        ) {
            val total = ram.max.coerceAtLeast(1)
            for (i in 0 until total) {
                val fillFraction = (ram.available - i).coerceIn(0f, 1f)
                val color = when {
                    fillFraction >= 0.99f -> palette.secondaryAccent
                    fillFraction > 0.05f -> palette.primaryAccent.copy(alpha = 0.65f)
                    else -> palette.glassBorder.copy(alpha = 0.28f)
                }
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .height(12.dp)
                        .clip(RoundedCornerShape(4.dp))
                        .background(color),
                )
            }
        }
    }
}

@Composable
private fun SignalActionButton(
    action: SignalActionSpec,
    availableRam: Int,
    palette: NetSightPalette,
    onClick: () -> Unit,
) {
    val onCooldown = action.cooldownRemainingMs > 0L
    val affordable = availableRam >= action.ramCost
    val enabled = !onCooldown && affordable
    val accent = when {
        action.isDestructive -> palette.dangerAccent
        action.tier == 2 -> palette.secondaryAccent
        else -> palette.primaryAccent
    }

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = SpatialTokens.MinHitTarget)
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(
                if (enabled) accent.copy(alpha = 0.14f) else palette.glassCardElevated.copy(alpha = 0.45f),
            )
            .border(
                BorderStroke(1.2.dp, if (enabled) accent else palette.glassBorder.copy(alpha = 0.4f)),
                RoundedCornerShape(SpatialTokens.InnerRadius),
            )
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 12.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(
            modifier = Modifier.weight(1f),
            verticalArrangement = Arrangement.spacedBy(2.dp),
        ) {
            Text(
                text = "> ${action.label}",
                color = if (enabled) palette.textPrimary else palette.textSecondary,
                fontSize = SpatialTokens.BodyText,
                fontWeight = FontWeight.SemiBold,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = if (onCooldown) {
                    "COOLDOWN ${(action.cooldownRemainingMs + 999L) / 1000L}s"
                } else {
                    action.description.ifBlank { action.tierLabel }
                },
                color = palette.textSecondary,
                fontSize = SpatialTokens.MetaText,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }

        Spacer(modifier = Modifier.width(12.dp))

        Box(
            modifier = Modifier
                .clip(RoundedCornerShape(10.dp))
                .background(accent.copy(alpha = if (enabled) 0.24f else 0.10f))
                .padding(horizontal = 10.dp, vertical = 6.dp),
        ) {
            Text(
                text = "${action.ramCost.toString().padStart(2, '0')} RAM",
                color = if (enabled) accent else palette.textSecondary,
                fontSize = 14.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
        }
    }
}

@Composable
private fun SpatialAnchorsView(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onPinDevice: (DeviceNode) -> Unit,
    onUnbindDevice: (String) -> Unit,
    onToggleDwell: () -> Unit,
    onEnterStage: () -> Unit,
    onOpenWizard: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
            .background(palette.glassCardBg)
            .border(BorderStroke(1.2.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.OuterRadius))
            .padding(20.dp)
            .verticalScroll(rememberScrollState()),
        verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = copy.anchorsTitle,
                    color = palette.textPrimary,
                    fontSize = SpatialTokens.TitleText,
                    fontWeight = FontWeight.Bold,
                )
                Text(
                    text = "Ray=${state.tracking.activeSource.name} · HMD=${state.tracking.hmdTrackingActive} · Eye=${state.tracking.eyeTrackingActive} · Hand=${state.tracking.handTrackingActive}",
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.MetaText,
                    fontFamily = FontFamily.Monospace,
                )
            }
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                SpatialPillButton(
                    label = if (state.authenticLongGazeDwell) copy.dwellAuthentic else copy.dwellFast,
                    accent = palette.secondaryAccent,
                    filled = false,
                    palette = palette,
                    onClick = onToggleDwell,
                )
                SpatialPillButton(
                    label = copy.fullSpaceStage,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = onEnterStage,
                )
            }
        }

        if (state.devices.isEmpty()) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                    .background(palette.glassCardElevated)
                    .padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = copy.anchorsEmpty,
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.BodyText,
                )
                SpatialPillButton(
                    label = copy.deckOpenWizardCta,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = onOpenWizard,
                )
            }
        } else {
            state.devices.forEach { device ->
                val anchor = state.anchors.firstOrNull { it.deviceId == device.id }
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                        .background(palette.glassCardElevated)
                        .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.InnerRadius))
                        .padding(16.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            text = "${device.name} (${device.deviceKind.displayLabel(state.language)})",
                            color = palette.textPrimary,
                            fontSize = SpatialTokens.BodyText,
                            fontWeight = FontWeight.SemiBold,
                        )
                        Text(
                            text = if (anchor?.pinnedByUser == true) {
                                "${copy.anchorPinnedLabel} ${anchor.worldAnchorUuid?.take(12).orEmpty()} · (${"%.2f".format(anchor.worldX)}m, ${"%.2f".format(anchor.worldY)}m, ${"%.2f".format(anchor.worldZ)}m)"
                            } else {
                                copy.anchorUnpinnedLabel
                            },
                            color = palette.textSecondary,
                            fontSize = SpatialTokens.MetaText,
                            fontFamily = FontFamily.Monospace,
                        )
                    }

                    Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                        SpatialPillButton(
                            label = copy.pinAnchor,
                            accent = palette.primaryAccent,
                            filled = true,
                            palette = palette,
                            onClick = { onPinDevice(device) },
                        )
                        if (anchor?.pinnedByUser == true) {
                            SpatialPillButton(
                                label = copy.unbindAnchor,
                                accent = palette.dangerAccent,
                                filled = false,
                                palette = palette,
                                onClick = { onUnbindDevice(device.id) },
                            )
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun SpatialTextInput(
    value: String,
    onValueChange: (String) -> Unit,
    palette: NetSightPalette,
    placeholder: String = "",
) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = SpatialTokens.MinHitTarget)
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(palette.glassCardElevated)
            .border(BorderStroke(1.2.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.InnerRadius))
            .padding(horizontal = 16.dp, vertical = 16.dp),
        contentAlignment = Alignment.CenterStart,
    ) {
        if (value.isEmpty() && placeholder.isNotEmpty()) {
            Text(
                text = placeholder,
                color = palette.textSecondary.copy(alpha = 0.6f),
                fontSize = SpatialTokens.BodyText,
                fontFamily = FontFamily.Monospace,
            )
        }
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = true,
            textStyle = TextStyle(
                color = palette.textPrimary,
                fontSize = SpatialTokens.BodyText,
                fontFamily = FontFamily.Monospace,
                fontWeight = FontWeight.Medium,
            ),
            cursorBrush = SolidColor(palette.primaryAccent),
            modifier = Modifier.fillMaxWidth(),
        )
    }
}

@Composable
private fun BottomOrnamentPill(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onToggleTheme: () -> Unit,
    onToggleMute: () -> Unit,
    onToggleVideoWindow: () -> Unit,
    onOpenFullSpace: () -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .heightIn(min = 68.dp)
            .clip(RoundedCornerShape(SpatialTokens.PillRadius))
            .background(palette.glassCardBg)
            .border(BorderStroke(1.2.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.PillRadius))
            .padding(horizontal = 18.dp, vertical = 6.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Row(
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            StatusBadge(
                text = copy.bridgeStateLabel(state.linkState),
                accent = if (state.bridgeConnected) palette.successAccent else palette.secondaryAccent,
                palette = palette,
            )
            Text(
                text = "RAM ${state.ramBudget.availableInt}/${state.ramBudget.max}",
                color = palette.textPrimary,
                fontSize = 15.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
        }

        Row(
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            SpatialPillButton(
                label = if (state.themeMode == NetSightThemeMode.CYBER_OPTICS) copy.themeCyber else copy.themeCtos,
                accent = palette.primaryAccent,
                filled = false,
                palette = palette,
                onClick = onToggleTheme,
            )
            SpatialPillButton(
                label = if (state.muted) copy.sfxMuted else copy.sfxOn,
                accent = if (state.muted) palette.textSecondary else palette.secondaryAccent,
                filled = false,
                palette = palette,
                onClick = onToggleMute,
            )
            SpatialPillButton(
                label = if (state.videoWindowOpen) copy.streamWindowClose else copy.streamWindowOpen,
                accent = palette.secondaryAccent,
                filled = state.videoWindowOpen,
                palette = palette,
                onClick = onToggleVideoWindow,
            )
            SpatialPillButton(
                label = copy.fullSpaceStage,
                accent = palette.primaryAccent,
                filled = true,
                palette = palette,
                onClick = onOpenFullSpace,
            )
        }
    }
}

@Composable
fun StatusBadge(
    text: String,
    accent: Color,
    palette: NetSightPalette,
) {
    Box(
        modifier = Modifier
            .clip(RoundedCornerShape(10.dp))
            .background(accent.copy(alpha = 0.16f))
            .border(BorderStroke(1.dp, accent.copy(alpha = 0.8f)), RoundedCornerShape(10.dp))
            .padding(horizontal = 10.dp, vertical = 5.dp),
    ) {
        Text(
            text = text,
            color = accent,
            fontSize = 14.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
            maxLines = 1,
        )
    }
}

@Composable
fun SpatialPillButton(
    label: String,
    accent: Color,
    filled: Boolean,
    palette: NetSightPalette,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier
            .sizeIn(minWidth = SpatialTokens.MinHitTarget, minHeight = SpatialTokens.MinHitTarget)
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(if (filled) accent else accent.copy(alpha = 0.12f))
            .border(BorderStroke(1.2.dp, accent), RoundedCornerShape(SpatialTokens.InnerRadius))
            .clickable(role = Role.Button, onClick = onClick)
            .padding(horizontal = 14.dp, vertical = 12.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            color = if (filled) palette.textOnAccent else accent,
            fontSize = 14.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
    }
}
