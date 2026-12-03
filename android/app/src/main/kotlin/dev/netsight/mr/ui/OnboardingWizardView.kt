package dev.netsight.mr.ui

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import dev.netsight.mr.graphics.KiroshiRadarBackdrop
import dev.netsight.mr.model.AppLanguage
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.DiscoveredBridge
import dev.netsight.mr.model.OnboardingStage
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.model.ProtocolHubKind
import dev.netsight.mr.ui.i18n.NetSightCopy
import dev.netsight.mr.ui.theme.NetSightPalette
import dev.netsight.mr.ui.theme.SpatialTokens

/**
 * Truthful 4-Stage Guided Onboarding Wizard for real physical LAN hardware:
 * - Stage 0 (0-3s): Live LAN Radar (NsdManager + Companion Bridge auto-probe) showing real devices.
 * - Stage 1: 1-tap Mac Companion Bridge auto-pair + EncryptedSharedPreferences + exponential-backoff WS.
 * - Stage 2: Multi-Protocol Hardware Hub Cards (HA, Matter :5580, Mi Home, ONVIF Camera, Smart TV, SSH/ADB/WoL).
 * - Stage 3: Pin to Reality (WorldTrackingManager 3D spatial anchors + Full Space MR Stage).
 */
@Composable
fun OnboardingWizardView(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    timeSec: Float,
    onSelectStage: (OnboardingStage) -> Unit,
    onRescanLan: () -> Unit,
    onSelectDeviceInOptics: (String) -> Unit,
    onHandOffGazeDrop: (DeviceNode) -> Unit,
    onUrlChange: (String) -> Unit,
    onPairCodeChange: (String) -> Unit,
    onProbeBridge: () -> Unit,
    onAutoPairLocal: () -> Unit,
    onConnectPairCode: () -> Unit,
    onDisconnectBridge: () -> Unit,
    onSelectDiscoveredBridge: (DiscoveredBridge) -> Unit,
    onSubmitProtocolHub: (ProtocolHubKind, Map<String, String>) -> Unit,
    onPinAnchor: (DeviceNode) -> Unit,
    onUnbindAnchor: (String) -> Unit,
    onEnterFullSpaceStage: () -> Unit,
    onEnterOptics: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier
            .fillMaxSize()
            .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
            .background(palette.glassCardBg)
            .border(BorderStroke(1.2.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.OuterRadius))
            .padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        // Header + Enter Optics CTA
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
                Text(
                    text = copy.wizardTitle,
                    color = palette.textPrimary,
                    fontSize = SpatialTokens.TitleText,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = copy.wizardSubtitle,
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.MetaText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            SpatialPillButton(
                label = copy.stepEnterOptics,
                accent = palette.primaryAccent,
                filled = state.devices.isNotEmpty() || state.bridgeConnected,
                palette = palette,
                onClick = onEnterOptics,
            )
        }

        // 4-Stage Kiroshi Stepper Bar (>=60dp hit targets)
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            OnboardingStage.entries.forEach { stage ->
                val selected = state.onboardingStage == stage
                val completed = when (stage) {
                    OnboardingStage.STAGE_0_RADAR -> state.devices.isNotEmpty() || state.discoveredBridges.isNotEmpty()
                    OnboardingStage.STAGE_1_BRIDGE -> state.bridgeConnected
                    OnboardingStage.STAGE_2_PROTOCOLS -> state.protocolHubs.homeAssistantConfigured ||
                        state.protocolHubs.matterConfigured ||
                        state.protocolHubs.onvifCount > 0 ||
                        state.protocolHubs.miioCount > 0 ||
                        state.protocolHubs.smartTvCount > 0
                    OnboardingStage.STAGE_3_PIN_REALITY -> state.anchors.any { it.pinnedByUser }
                }
                val accent = when {
                    selected -> palette.secondaryAccent
                    completed -> palette.successAccent
                    else -> palette.primaryAccent
                }
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .heightIn(min = SpatialTokens.MinHitTarget)
                        .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                        .background(
                            if (selected) accent.copy(alpha = 0.22f) else palette.glassCardElevated,
                        )
                        .border(
                            BorderStroke(if (selected) 1.8.dp else 1.dp, if (selected || completed) accent else palette.glassBorder),
                            RoundedCornerShape(SpatialTokens.InnerRadius),
                        )
                        .clickable(role = Role.Tab) { onSelectStage(stage) }
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = if (completed) "✓ ${copy.stageLabel(stage)}" else copy.stageLabel(stage),
                        color = if (selected || completed) accent else palette.textSecondary,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
        }

        // Animated Stage Body
        AnimatedContent(
            targetState = state.onboardingStage,
            transitionSpec = {
                fadeIn(animationSpec = spring(stiffness = Spring.StiffnessMediumLow)) togetherWith
                    fadeOut(animationSpec = spring(stiffness = Spring.StiffnessMediumLow))
            },
            label = "onboarding-stage-transition",
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth(),
        ) { stage ->
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
            ) {
                when (stage) {
                    OnboardingStage.STAGE_0_RADAR -> Stage0LanRadarContent(
                        state = state,
                        palette = palette,
                        copy = copy,
                        timeSec = timeSec,
                        onRescanLan = onRescanLan,
                        onAutoPairLocal = onAutoPairLocal,
                        onSelectStage1 = { onSelectStage(OnboardingStage.STAGE_1_BRIDGE) },
                        onInspectDevice = { id ->
                            onSelectDeviceInOptics(id)
                            onEnterOptics()
                        },
                        onHandOffGazeDrop = onHandOffGazeDrop,
                    )

                    OnboardingStage.STAGE_1_BRIDGE -> Stage1BridgePairContent(
                        state = state,
                        palette = palette,
                        copy = copy,
                        onUrlChange = onUrlChange,
                        onPairCodeChange = onPairCodeChange,
                        onProbe = onProbeBridge,
                        onAutoPair = onAutoPairLocal,
                        onConnectPairCode = onConnectPairCode,
                        onDisconnect = onDisconnectBridge,
                        onSelectDiscovered = onSelectDiscoveredBridge,
                        onNextStage = { onSelectStage(OnboardingStage.STAGE_2_PROTOCOLS) },
                    )

                    OnboardingStage.STAGE_2_PROTOCOLS -> Stage2ProtocolHubsContent(
                        state = state,
                        palette = palette,
                        copy = copy,
                        onSubmitHub = onSubmitProtocolHub,
                        onGoToStage1 = { onSelectStage(OnboardingStage.STAGE_1_BRIDGE) },
                        onNextStage = { onSelectStage(OnboardingStage.STAGE_3_PIN_REALITY) },
                    )

                    OnboardingStage.STAGE_3_PIN_REALITY -> Stage3PinToRealityContent(
                        state = state,
                        palette = palette,
                        copy = copy,
                        onPinAnchor = onPinAnchor,
                        onUnbindAnchor = onUnbindAnchor,
                        onEnterFullSpace = onEnterFullSpaceStage,
                        onEnterOptics = onEnterOptics,
                    )
                }
            }
        }
    }
}

@Composable
private fun Stage0LanRadarContent(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    timeSec: Float,
    onRescanLan: () -> Unit,
    onAutoPairLocal: () -> Unit,
    onSelectStage1: () -> Unit,
    onInspectDevice: (String) -> Unit,
    onHandOffGazeDrop: (DeviceNode) -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        // Live mini Kiroshi tactical radar visual
        Box(
            modifier = Modifier
                .size(128.dp)
                .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                .background(palette.viewportBg)
                .border(BorderStroke(1.2.dp, palette.primaryAccent.copy(alpha = 0.65f)), RoundedCornerShape(SpatialTokens.InnerRadius)),
            contentAlignment = Alignment.Center,
        ) {
            KiroshiRadarBackdrop(
                timeSec = timeSec,
                gridColor = palette.viewportGrid,
                primaryColor = palette.primaryAccent,
                accentColor = palette.secondaryAccent,
                scanningActive = state.lanScanning,
                modifier = Modifier.fillMaxSize(),
            )
            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                Text(
                    text = "${state.devices.size}",
                    color = palette.secondaryAccent,
                    fontSize = 26.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
                Text(
                    text = if (state.language == AppLanguage.ZH_CN) "真实目标" else "NODES",
                    color = palette.textSecondary,
                    fontSize = 14.sp,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }

        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(
                text = copy.stage0Title,
                color = palette.primaryAccent,
                fontSize = 18.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
            Text(
                text = copy.stage0Desc,
                color = palette.textSecondary,
                fontSize = SpatialTokens.MetaText,
            )
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                StatusBadge(
                    text = "${copy.statusLiveReady}: ${state.liveReadyCount}",
                    accent = palette.successAccent,
                    palette = palette,
                )
                StatusBadge(
                    text = "${copy.statusPairingRequired}: ${state.pairingRequiredCount}",
                    accent = palette.secondaryAccent,
                    palette = palette,
                )
                if (state.configuredCount > 0) {
                    StatusBadge(
                        text = "${copy.statusConfigured}: ${state.configuredCount}",
                        accent = palette.primaryAccent,
                        palette = palette,
                    )
                }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap)) {
                SpatialPillButton(
                    label = if (state.lanScanning) copy.scanningLan else copy.rescanLan,
                    accent = palette.primaryAccent,
                    filled = false,
                    palette = palette,
                    onClick = onRescanLan,
                )
                if (state.bridgeAutoPairAvailable && !state.bridgeConnected) {
                    SpatialPillButton(
                        label = copy.oneTapAutoPair,
                        accent = palette.successAccent,
                        filled = true,
                        palette = palette,
                        onClick = onAutoPairLocal,
                    )
                } else {
                    SpatialPillButton(
                        label = copy.stepNext,
                        accent = palette.secondaryAccent,
                        filled = true,
                        palette = palette,
                        onClick = onSelectStage1,
                    )
                }
            }
        }
    }

    if (state.devices.isEmpty()) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                .background(palette.glassCardElevated)
                .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.InnerRadius))
                .padding(18.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Text(
                text = copy.noLanDevicesYet,
                color = palette.textPrimary,
                fontSize = SpatialTokens.BodyText,
                fontWeight = FontWeight.SemiBold,
            )
            Text(
                text = copy.noLanDevicesHint,
                color = palette.textSecondary,
                fontSize = SpatialTokens.MetaText,
            )
        }
    } else {
        state.devices.forEach { device ->
            val statusAccent = when (device.onboardingStatus) {
                OnboardingStatus.LIVE_READY -> palette.successAccent
                OnboardingStatus.CONFIGURED -> palette.primaryAccent
                OnboardingStatus.PAIRING_REQUIRED -> palette.secondaryAccent
            }
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                    .background(palette.glassCardElevated)
                    .border(BorderStroke(1.dp, statusAccent.copy(alpha = 0.55f)), RoundedCornerShape(SpatialTokens.InnerRadius))
                    .padding(14.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        StatusBadge(
                            text = device.deviceKind.badgeCode,
                            accent = palette.primaryAccent,
                            palette = palette,
                        )
                        Text(
                            text = device.name,
                            color = palette.textPrimary,
                            fontSize = SpatialTokens.BodyText,
                            fontWeight = FontWeight.SemiBold,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f, fill = false),
                        )
                        StatusBadge(
                            text = copy.onboardingStatusLabel(device.onboardingStatus),
                            accent = statusAccent,
                            palette = palette,
                        )
                    }
                    Text(
                        text = buildString {
                            append(device.protocol.ifBlank { device.deviceKind.displayLabel(state.language) }.uppercase())
                            if (device.effectiveHost.isNotBlank()) append(" · ${device.effectiveHost}")
                            if (device.port > 0) append(":${device.port}")
                            if (device.vendor.isNotBlank()) append(" · ${device.vendor}")
                            if (device.hasVideo) append(" · VIDEO")
                        },
                        color = palette.textSecondary,
                        fontSize = SpatialTokens.MetaText,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }

                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    if (device.canHandOffToGazeDrop) {
                        SpatialPillButton(
                            label = "GAZEDROP",
                            accent = palette.secondaryAccent,
                            filled = false,
                            palette = palette,
                            onClick = { onHandOffGazeDrop(device) },
                        )
                    }
                    SpatialPillButton(
                        label = if (state.language == AppLanguage.ZH_CN) "锁定扫描" else "LOCK",
                        accent = palette.primaryAccent,
                        filled = true,
                        palette = palette,
                        onClick = { onInspectDevice(device.id) },
                    )
                }
            }
        }
    }
}

@Composable
private fun Stage1BridgePairContent(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onUrlChange: (String) -> Unit,
    onPairCodeChange: (String) -> Unit,
    onProbe: () -> Unit,
    onAutoPair: () -> Unit,
    onConnectPairCode: () -> Unit,
    onDisconnect: () -> Unit,
    onSelectDiscovered: (DiscoveredBridge) -> Unit,
    onNextStage: () -> Unit,
) {
    Text(
        text = copy.stage1Title,
        color = palette.primaryAccent,
        fontSize = 18.sp,
        fontWeight = FontWeight.Bold,
        fontFamily = FontFamily.Monospace,
    )
    Text(
        text = copy.stage1Desc,
        color = palette.textSecondary,
        fontSize = SpatialTokens.MetaText,
    )

    // Bridge status banner
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(
                if (state.bridgeConnected) palette.successAccent.copy(alpha = 0.14f) else palette.glassCardElevated,
            )
            .border(
                BorderStroke(1.2.dp, if (state.bridgeConnected) palette.successAccent else palette.glassBorder),
                RoundedCornerShape(SpatialTokens.InnerRadius),
            )
            .padding(14.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(
                text = copy.bridgeStateLabel(state.linkState),
                color = if (state.bridgeConnected) palette.successAccent else palette.secondaryAccent,
                fontSize = SpatialTokens.BodyText,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
            Text(
                text = state.bridgeStatusDetail.ifBlank { copy.tokenPersistedHint },
                color = palette.textSecondary,
                fontSize = SpatialTokens.MetaText,
                fontFamily = FontFamily.Monospace,
            )
        }
        if (state.bridgeConnected || state.bridgeHasStoredToken) {
            SpatialPillButton(
                label = copy.disconnectAndForget,
                accent = palette.dangerAccent,
                filled = false,
                palette = palette,
                onClick = onDisconnect,
            )
        }
    }

    if (state.bridgeAutoPairAvailable && !state.bridgeConnected) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                .background(palette.successAccent.copy(alpha = 0.16f))
                .border(BorderStroke(1.5.dp, palette.successAccent), RoundedCornerShape(SpatialTokens.InnerRadius))
                .padding(14.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = copy.loopbackDetectedBadge,
                color = palette.successAccent,
                fontSize = SpatialTokens.BodyText,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.weight(1f),
            )
            SpatialPillButton(
                label = copy.oneTapAutoPair,
                accent = palette.successAccent,
                filled = true,
                palette = palette,
                onClick = onAutoPair,
            )
        }
    }

    // Manual endpoint & 6-digit pairing code (zero autoFocus!)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            text = copy.bridgeUrlLabel,
            color = palette.textSecondary,
            fontSize = SpatialTokens.MetaText,
            fontWeight = FontWeight.Medium,
        )
        SpatialTextInput(
            value = state.bridgeUrlInput,
            onValueChange = onUrlChange,
            palette = palette,
        )
    }

    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            text = copy.pairCodeLabel,
            color = palette.textSecondary,
            fontSize = SpatialTokens.MetaText,
            fontWeight = FontWeight.Medium,
        )
        SpatialTextInput(
            value = state.pairCodeInput,
            onValueChange = onPairCodeChange,
            palette = palette,
            placeholder = copy.pairCodeHint,
        )
    }

    Row(horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap)) {
        SpatialPillButton(
            label = copy.probeBridge,
            accent = palette.secondaryAccent,
            filled = false,
            palette = palette,
            onClick = onProbe,
        )
        SpatialPillButton(
            label = copy.pairAndConnect,
            accent = palette.primaryAccent,
            filled = true,
            palette = palette,
            onClick = onConnectPairCode,
        )
        if (state.bridgeConnected) {
            SpatialPillButton(
                label = copy.stepNext,
                accent = palette.successAccent,
                filled = true,
                palette = palette,
                onClick = onNextStage,
            )
        }
    }

    // Discovered `_netsight._tcp` + Loopback bridges
    Text(
        text = "mDNS / LOOPBACK BRIDGES (_netsight._tcp)",
        color = palette.textSecondary,
        fontSize = 14.sp,
        fontWeight = FontWeight.Bold,
        fontFamily = FontFamily.Monospace,
    )
    if (state.discoveredBridges.isEmpty()) {
        Text(
            text = copy.noBridgesFoundYet,
            color = palette.textSecondary,
            fontSize = SpatialTokens.MetaText,
        )
    } else {
        state.discoveredBridges.forEach { found ->
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = SpatialTokens.MinHitTarget)
                    .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                    .background(palette.glassCardElevated)
                    .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.InnerRadius))
                    .clickable(role = Role.Button) { onSelectDiscovered(found) }
                    .padding(horizontal = 16.dp, vertical = 12.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "${found.serviceName} · ${found.baseUrl}",
                        color = palette.textPrimary,
                        fontSize = SpatialTokens.BodyText,
                        fontFamily = FontFamily.Monospace,
                    )
                    if (found.autoPairAvailable) {
                        Text(
                            text = copy.loopbackDetectedBadge,
                            color = palette.successAccent,
                            fontSize = 14.sp,
                            fontFamily = FontFamily.Monospace,
                        )
                    }
                }
                Text(
                    text = if (found.autoPairAvailable) "AUTO-PAIR" else "SELECT",
                    color = palette.primaryAccent,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }
    }
}

@Composable
private fun Stage2ProtocolHubsContent(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onSubmitHub: (ProtocolHubKind, Map<String, String>) -> Unit,
    onGoToStage1: () -> Unit,
    onNextStage: () -> Unit,
) {
    var selectedHub by remember { mutableStateOf(ProtocolHubKind.HOME_ASSISTANT) }

    // Per-protocol local input fields (never pre-seeded with secrets)
    var haUrl by remember { mutableStateOf(state.protocolHubs.homeAssistantUrl.ifBlank { "http://homeassistant.local:8123" }) }
    var haToken by remember { mutableStateOf("") }
    var matterUrl by remember { mutableStateOf(state.protocolHubs.matterWsUrl.ifBlank { "ws://127.0.0.1:5580/ws" }) }
    var miName by remember { mutableStateOf("") }
    var miIp by remember { mutableStateOf("") }
    var miToken by remember { mutableStateOf("") }
    var onvifName by remember { mutableStateOf("") }
    var onvifHost by remember { mutableStateOf("") }
    var onvifUser by remember { mutableStateOf("") }
    var onvifPass by remember { mutableStateOf("") }
    var onvifRtsp by remember { mutableStateOf("") }
    var tvName by remember { mutableStateOf("") }
    var tvProtocol by remember { mutableStateOf("webos") }
    var tvHost by remember { mutableStateOf("") }
    var computeName by remember { mutableStateOf("") }
    var computeProtocol by remember { mutableStateOf("ssh") }
    var computeHost by remember { mutableStateOf("") }
    var computePort by remember { mutableStateOf("") }
    var computeUser by remember { mutableStateOf("") }
    var computeMac by remember { mutableStateOf("") }

    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = copy.stage2Title,
                color = palette.primaryAccent,
                fontSize = 18.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
            Text(
                text = copy.stage2Desc,
                color = palette.textSecondary,
                fontSize = SpatialTokens.MetaText,
            )
        }
        SpatialPillButton(
            label = copy.stepNext,
            accent = palette.secondaryAccent,
            filled = true,
            palette = palette,
            onClick = onNextStage,
        )
    }

    if (!state.bridgeConnected) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                .background(palette.secondaryAccent.copy(alpha = 0.14f))
                .border(BorderStroke(1.2.dp, palette.secondaryAccent), RoundedCornerShape(SpatialTokens.InnerRadius))
                .padding(14.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = copy.hubPairRequiredBridgeNote,
                color = palette.textPrimary,
                fontSize = SpatialTokens.MetaText,
                modifier = Modifier.weight(1f),
            )
            SpatialPillButton(
                label = copy.stage1Label,
                accent = palette.secondaryAccent,
                filled = true,
                palette = palette,
                onClick = onGoToStage1,
            )
        }
    }

    // Protocol Hub Cards Selector Row
    val hubKinds = listOf(
        ProtocolHubKind.HOME_ASSISTANT,
        ProtocolHubKind.MATTER,
        ProtocolHubKind.MI_HOME,
        ProtocolHubKind.ONVIF_CAMERA,
        ProtocolHubKind.SMART_TV,
        ProtocolHubKind.COMPUTE,
    )
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        hubKinds.forEach { kind ->
            val active = selectedHub == kind
            val configured = when (kind) {
                ProtocolHubKind.HOME_ASSISTANT -> state.protocolHubs.homeAssistantConfigured
                ProtocolHubKind.MATTER -> state.protocolHubs.matterConfigured
                ProtocolHubKind.MI_HOME -> state.protocolHubs.miioCount > 0
                ProtocolHubKind.ONVIF_CAMERA -> state.protocolHubs.onvifCount > 0
                ProtocolHubKind.SMART_TV -> state.protocolHubs.smartTvCount > 0
                ProtocolHubKind.COMPUTE -> state.protocolHubs.computeCount > 0
            }
            val accent = when {
                active -> palette.secondaryAccent
                configured -> palette.successAccent
                else -> palette.primaryAccent
            }
            Column(
                modifier = Modifier
                    .weight(1f)
                    .heightIn(min = SpatialTokens.MinHitTarget)
                    .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                    .background(if (active) accent.copy(alpha = 0.2f) else palette.glassCardElevated)
                    .border(
                        BorderStroke(if (active) 1.8.dp else 1.dp, if (active || configured) accent else palette.glassBorder),
                        RoundedCornerShape(SpatialTokens.InnerRadius),
                    )
                    .clickable(role = Role.Button) { selectedHub = kind }
                    .padding(10.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.Center,
            ) {
                Text(
                    text = kind.wireId.uppercase(),
                    color = accent,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                )
                Text(
                    text = if (configured) copy.hubPairedBadge else copy.hubReadyBadge,
                    color = if (configured) palette.successAccent else palette.textSecondary,
                    fontSize = 14.sp,
                    maxLines = 1,
                )
            }
        }
    }

    // Selected Protocol Hub Form Card
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(palette.glassCardElevated)
            .border(BorderStroke(1.2.dp, palette.primaryAccent.copy(alpha = 0.65f)), RoundedCornerShape(SpatialTokens.InnerRadius))
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(
            text = copy.hubTitle(selectedHub),
            color = palette.textPrimary,
            fontSize = 18.sp,
            fontWeight = FontWeight.Bold,
        )
        Text(
            text = copy.hubSubtitle(selectedHub),
            color = palette.textSecondary,
            fontSize = SpatialTokens.MetaText,
        )

        val zh = state.language == AppLanguage.ZH_CN
        when (selectedHub) {
            ProtocolHubKind.HOME_ASSISTANT -> {
                LabeledField(
                    if (zh) "Home Assistant 地址" else "Home Assistant URL",
                    haUrl,
                    { haUrl = it },
                    palette,
                    "http://homeassistant.local:8123",
                )
                LabeledField(
                    if (zh) "长期访问令牌 (LLAT)" else "Long-Lived Access Token",
                    haToken,
                    { haToken = it },
                    palette,
                    "eyJ...",
                )
                SpatialPillButton(
                    label = copy.submitHub,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = {
                        onSubmitHub(
                            ProtocolHubKind.HOME_ASSISTANT,
                            mapOf("url" to haUrl, "token" to haToken),
                        )
                    },
                )
            }

            ProtocolHubKind.MATTER -> {
                LabeledField(
                    if (zh) "Matter WebSocket 地址" else "Matter WebSocket URL",
                    matterUrl,
                    { matterUrl = it },
                    palette,
                    "ws://127.0.0.1:5580/ws",
                )
                SpatialPillButton(
                    label = copy.submitHub,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = {
                        onSubmitHub(ProtocolHubKind.MATTER, mapOf("ws_url" to matterUrl))
                    },
                )
            }

            ProtocolHubKind.MI_HOME -> {
                LabeledField(
                    if (zh) "设备名称" else "Device Name",
                    miName,
                    { miName = it },
                    palette,
                    if (zh) "客厅吸顶灯" else "Living Room Lamp",
                )
                LabeledField(
                    if (zh) "miIO 局域网 IP" else "miIO LAN IP",
                    miIp,
                    { miIp = it },
                    palette,
                    "192.0.2.50",
                )
                LabeledField(
                    if (zh) "32 位十六进制 miIO 令牌" else "32-Hex miIO Token",
                    miToken,
                    { miToken = it },
                    palette,
                    if (zh) "32 位十六进制令牌" else "32-char hex token",
                )
                SpatialPillButton(
                    label = copy.submitHub,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = {
                        onSubmitHub(
                            ProtocolHubKind.MI_HOME,
                            mapOf("name" to miName, "ip" to miIp, "token" to miToken),
                        )
                    },
                )
            }

            ProtocolHubKind.ONVIF_CAMERA -> {
                LabeledField(
                    if (zh) "摄像头名称" else "Camera Name",
                    onvifName,
                    { onvifName = it },
                    palette,
                    if (zh) "玄关监控" else "Front Door CCTV",
                )
                LabeledField(
                    if (zh) "ONVIF 主机 / IP" else "ONVIF Host / IP",
                    onvifHost,
                    { onvifHost = it },
                    palette,
                    "192.0.2.80",
                )
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Box(modifier = Modifier.weight(1f)) {
                        LabeledField(if (zh) "用户名" else "Username", onvifUser, { onvifUser = it }, palette, "admin")
                    }
                    Box(modifier = Modifier.weight(1f)) {
                        LabeledField(if (zh) "密码" else "Password", onvifPass, { onvifPass = it }, palette, "••••••")
                    }
                }
                LabeledField(
                    if (zh) "直连 RTSP 地址（选填）" else "Direct RTSP URL (Optional)",
                    onvifRtsp,
                    { onvifRtsp = it },
                    palette,
                    "rtsp://camera.local:554/stream1",
                )
                SpatialPillButton(
                    label = copy.submitHub,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = {
                        onSubmitHub(
                            ProtocolHubKind.ONVIF_CAMERA,
                            mapOf(
                                "name" to onvifName,
                                "host" to onvifHost,
                                "username" to onvifUser,
                                "password" to onvifPass,
                                "rtsp_url" to onvifRtsp,
                            ),
                        )
                    },
                )
            }

            ProtocolHubKind.SMART_TV -> {
                LabeledField(
                    if (zh) "电视 / 扬声器名称" else "TV / Speaker Name",
                    tvName,
                    { tvName = it },
                    palette,
                    if (zh) "客厅 OLED 电视" else "Living Room OLED",
                )
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    listOf("webos", "tizen", "chromecast", "airplay").forEach { proto ->
                        SpatialPillButton(
                            label = proto.uppercase(),
                            accent = palette.secondaryAccent,
                            filled = tvProtocol == proto,
                            palette = palette,
                            onClick = { tvProtocol = proto },
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
                LabeledField(
                    if (zh) "电视 / 投屏主机 IP" else "TV / Cast IP",
                    tvHost,
                    { tvHost = it },
                    palette,
                    "192.0.2.90",
                )
                SpatialPillButton(
                    label = copy.submitHub,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = {
                        onSubmitHub(
                            ProtocolHubKind.SMART_TV,
                            mapOf("name" to tvName, "protocol" to tvProtocol, "host" to tvHost),
                        )
                    },
                )
            }

            ProtocolHubKind.COMPUTE -> {
                LabeledField(
                    if (zh) "算力主机名称" else "Compute Host Name",
                    computeName,
                    { computeName = it },
                    palette,
                    if (zh) "工作站主机" else "Build Workstation",
                )
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    listOf("ssh", "adb", "wol").forEach { proto ->
                        SpatialPillButton(
                            label = proto.uppercase(),
                            accent = palette.secondaryAccent,
                            filled = computeProtocol == proto,
                            palette = palette,
                            onClick = { computeProtocol = proto },
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Box(modifier = Modifier.weight(2f)) {
                        LabeledField(
                            if (zh) "主机地址 / IP" else "Host / IP",
                            computeHost,
                            { computeHost = it },
                            palette,
                            "192.0.2.95",
                        )
                    }
                    Box(modifier = Modifier.weight(1f)) {
                        LabeledField(
                            if (zh) "端口（选填）" else "Port (Opt.)",
                            computePort,
                            { computePort = it },
                            palette,
                            if (computeProtocol == "adb") "5555" else "22",
                        )
                    }
                }
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Box(modifier = Modifier.weight(1f)) {
                        LabeledField(
                            if (zh) "SSH 用户名（选填）" else "SSH User (Opt.)",
                            computeUser,
                            { computeUser = it },
                            palette,
                            "dev",
                        )
                    }
                    Box(modifier = Modifier.weight(1f)) {
                        LabeledField(
                            if (zh) "MAC 地址（WoL 选填）" else "MAC (WoL Opt.)",
                            computeMac,
                            { computeMac = it },
                            palette,
                            "00:11:22:33:44:55",
                        )
                    }
                }
                SpatialPillButton(
                    label = copy.submitHub,
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = {
                        onSubmitHub(
                            ProtocolHubKind.COMPUTE,
                            mapOf(
                                "name" to computeName,
                                "protocol" to computeProtocol,
                                "host" to computeHost,
                                "port" to computePort,
                                "user" to computeUser,
                                "mac" to computeMac,
                            ),
                        )
                    },
                )
            }
        }

        if (state.hubFeedbackMessage.isNotBlank()) {
            Text(
                text = state.hubFeedbackMessage,
                color = palette.secondaryAccent,
                fontSize = SpatialTokens.MetaText,
                fontFamily = FontFamily.Monospace,
            )
        }
    }
}

@Composable
private fun Stage3PinToRealityContent(
    state: NetSightUiState,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onPinAnchor: (DeviceNode) -> Unit,
    onUnbindAnchor: (String) -> Unit,
    onEnterFullSpace: () -> Unit,
    onEnterOptics: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = copy.stage3Title,
                color = palette.primaryAccent,
                fontSize = 18.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
            Text(
                text = copy.stage3Desc,
                color = palette.textSecondary,
                fontSize = SpatialTokens.MetaText,
            )
        }
        Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            SpatialPillButton(
                label = copy.fullSpaceStage,
                accent = palette.secondaryAccent,
                filled = true,
                palette = palette,
                onClick = onEnterFullSpace,
            )
            SpatialPillButton(
                label = copy.stepEnterOptics,
                accent = palette.primaryAccent,
                filled = false,
                palette = palette,
                onClick = onEnterOptics,
            )
        }
    }

    if (state.devices.isEmpty()) {
        Text(
            text = copy.anchorsEmpty,
            color = palette.textSecondary,
            fontSize = SpatialTokens.BodyText,
        )
    } else {
        state.devices.forEach { device ->
            val anchor = state.anchors.firstOrNull { it.deviceId == device.id }
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                    .background(palette.glassCardElevated)
                    .border(
                        BorderStroke(1.dp, if (anchor?.pinnedByUser == true) palette.successAccent else palette.glassBorder),
                        RoundedCornerShape(SpatialTokens.InnerRadius),
                    )
                    .padding(14.dp),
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
                            "${copy.anchorPinnedLabel} · (${"%.2f".format(anchor.worldX)}m, ${"%.2f".format(anchor.worldY)}m, ${"%.2f".format(anchor.worldZ)}m)"
                        } else {
                            copy.anchorUnpinnedLabel
                        },
                        color = if (anchor?.pinnedByUser == true) palette.successAccent else palette.textSecondary,
                        fontSize = SpatialTokens.MetaText,
                        fontFamily = FontFamily.Monospace,
                    )
                }
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    SpatialPillButton(
                        label = copy.pinAnchor,
                        accent = palette.primaryAccent,
                        filled = true,
                        palette = palette,
                        onClick = { onPinAnchor(device) },
                    )
                    if (anchor?.pinnedByUser == true) {
                        SpatialPillButton(
                            label = copy.unbindAnchor,
                            accent = palette.dangerAccent,
                            filled = false,
                            palette = palette,
                            onClick = { onUnbindAnchor(device.id) },
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun LabeledField(
    label: String,
    value: String,
    onValueChange: (String) -> Unit,
    palette: NetSightPalette,
    placeholder: String = "",
) {
    Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
        Text(
            text = label,
            color = palette.textSecondary,
            fontSize = SpatialTokens.MetaText,
            fontWeight = FontWeight.Medium,
        )
        SpatialTextInput(
            value = value,
            onValueChange = onValueChange,
            palette = palette,
            placeholder = placeholder,
        )
    }
}
