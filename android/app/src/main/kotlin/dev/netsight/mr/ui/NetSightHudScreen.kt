package dev.netsight.mr.ui

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.pointer.PointerEventType
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import com.pico.spatial.ui.foundation.material.backgroundMaterial
import com.pico.spatial.ui.platform.Material
import com.pico.spatial.ui.platform.ability.UpperLimbRenderMode
import com.pico.spatial.ui.platform.containers.LocalSpatialNavigator
import com.pico.spatial.ui.platform.containers.StageStyle
import dev.netsight.mr.NETSIGHT_MR_STAGE_ID
import dev.netsight.mr.VIDEO_STREAM_WINDOW_ID
import dev.netsight.mr.graphics.LiveDeviceFeedCanvas
import dev.netsight.mr.graphics.OpticsOverlayLayer
import dev.netsight.mr.model.ConnectionMode
import dev.netsight.mr.model.DeviceKind
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.NavSection
import dev.netsight.mr.model.NetSightThemeMode
import dev.netsight.mr.model.OpticsState
import dev.netsight.mr.model.PendingConfirmation
import dev.netsight.mr.model.RamBudget
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.model.SpatialDeviceAnchor
import dev.netsight.mr.ui.theme.NetSightPalette
import dev.netsight.mr.ui.theme.SpatialTokens
import dev.netsight.mr.ui.theme.paletteFor
import kotlin.math.roundToInt
import kotlinx.coroutines.launch

@Composable
fun NetSightHudScreen(
    controller: NetSightController,
    modifier: Modifier = Modifier,
) {
    val state by controller.state.collectAsState()
    val palette = paletteFor(state.themeMode)
    val navigator = LocalSpatialNavigator.current
    val scope = rememberCoroutineScope()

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
                // Collapsed leading vertical navigation rail (<=3 views, >=60dp hit targets, zero dual headers)
                LeadingSpatialRail(
                    selected = state.navSection,
                    palette = palette,
                    onSelect = controller::setNavSection,
                )

                // Active workspace content area
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .fillMaxHeight(),
                ) {
                    when (state.navSection) {
                        NavSection.OPTICS -> OpticsWorkbenchView(
                            state = state,
                            palette = palette,
                            timeSec = animTimeSec,
                            onHover = controller::onPointerHover,
                            onSelectDevice = controller::selectDevice,
                            onDismissDeck = controller::dismissDeck,
                            onTriggerAction = controller::triggerSignalAction,
                            onPinAnchor = { dev -> controller.pinWorldAnchorForDevice(dev) },
                            onDetachStreamWindow = {
                                controller.setVideoWindowOpen(true)
                                runCatching {
                                    navigator.openWindowContainer(
                                        VIDEO_STREAM_WINDOW_ID,
                                        VIDEO_STREAM_WINDOW_ID,
                                        android.os.Bundle(),
                                    )
                                }
                            },
                            onConfirmPending = controller::confirmPendingAction,
                            onCancelPending = controller::cancelPendingConfirmation,
                        )

                        NavSection.ANCHORS -> SpatialAnchorsView(
                            state = state,
                            palette = palette,
                            onPinDevice = { dev -> controller.pinWorldAnchorForDevice(dev) },
                            onUnbindDevice = controller::unbindWorldAnchor,
                            onToggleDwell = controller::toggleGazeDwellPreset,
                            onEnterStage = {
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
                            },
                        )

                        NavSection.BRIDGE -> BridgePairingView(
                            state = state,
                            palette = palette,
                            onUrlChange = controller::updateBridgeUrl,
                            onPairCodeChange = controller::updatePairCode,
                            onProbe = controller::probeBridgeHealth,
                            onConnect = controller::connectLiveBridge,
                            onSwitchSimGrid = controller::switchToSimGridMode,
                            onSelectDiscovered = controller::selectDiscoveredBridge,
                        )
                    }
                }
            }

            // Single compact bottom pill ornament (RAM budget, Mode, Theme, Mute, Multi-Window, Full Space Stage)
            BottomOrnamentPill(
                state = state,
                palette = palette,
                onToggleTheme = controller::toggleTheme,
                onToggleMute = controller::toggleMute,
                onToggleVideoWindow = {
                    if (state.videoWindowOpen) {
                        controller.setVideoWindowOpen(false)
                        runCatching {
                            navigator.closeWindowContainer(VIDEO_STREAM_WINDOW_ID, VIDEO_STREAM_WINDOW_ID)
                        }
                    } else {
                        controller.setVideoWindowOpen(true)
                        runCatching {
                            navigator.openWindowContainer(
                                VIDEO_STREAM_WINDOW_ID,
                                VIDEO_STREAM_WINDOW_ID,
                                android.os.Bundle(),
                            )
                        }
                    }
                },
                onOpenFullSpace = {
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
                },
            )
        }
    }
}

@Composable
private fun LeadingSpatialRail(
    selected: NavSection,
    palette: NetSightPalette,
    onSelect: (NavSection) -> Unit,
) {
    Column(
        modifier = Modifier
            .width(SpatialTokens.RailWidth)
            .fillMaxHeight()
            .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
            .background(palette.glassCardBg)
            .border(BorderStroke(1.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.OuterRadius))
            .padding(vertical = 16.dp, horizontal = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        // Minimal brand prism mark
        Box(
            modifier = Modifier
                .size(48.dp)
                .clip(CircleShape)
                .background(palette.primaryAccent.copy(alpha = 0.16f))
                .border(BorderStroke(1.5.dp, palette.primaryAccent), CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = "NS",
                color = palette.primaryAccent,
                fontSize = 16.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
            )
        }

        Spacer(modifier = Modifier.height(6.dp))

        RailItem(
            code = "OPT",
            label = "Optics",
            selected = selected == NavSection.OPTICS,
            palette = palette,
            onClick = { onSelect(NavSection.OPTICS) },
        )
        RailItem(
            code = "ANC",
            label = "Anchors",
            selected = selected == NavSection.ANCHORS,
            palette = palette,
            onClick = { onSelect(NavSection.ANCHORS) },
        )
        RailItem(
            code = "NET",
            label = "Bridge",
            selected = selected == NavSection.BRIDGE,
            palette = palette,
            onClick = { onSelect(NavSection.BRIDGE) },
        )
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
        )
    }
}

@Composable
private fun OpticsWorkbenchView(
    state: NetSightUiState,
    palette: NetSightPalette,
    timeSec: Float,
    onHover: (String?) -> Unit,
    onSelectDevice: (String) -> Unit,
    onDismissDeck: () -> Unit,
    onTriggerAction: (DeviceNode, SignalActionSpec) -> Unit,
    onPinAnchor: (DeviceNode) -> Unit,
    onDetachStreamWindow: () -> Unit,
    onConfirmPending: () -> Unit,
    onCancelPending: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxSize(),
        horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        // Left/Center: Mixed Reality Spatial Optics Viewport + AGSL Reticle + Glowing Bézier Tether + Floating Live Screen Feed
        BoxWithConstraints(
            modifier = Modifier
                .weight(1.42f)
                .fillMaxHeight()
                .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
                .background(palette.viewportBg)
                .border(BorderStroke(1.2.dp, palette.glassBorder), RoundedCornerShape(SpatialTokens.OuterRadius)),
        ) {
            val viewportW = constraints.maxWidth.toFloat().coerceAtLeast(1f)
            val viewportH = constraints.maxHeight.toFloat().coerceAtLeast(1f)

            // Subtle spatial perspective grid floor + horizon
            SpatialPerspectiveGrid(
                gridColor = palette.viewportGrid,
                accentColor = palette.primaryAccent,
                modifier = Modifier.fillMaxSize(),
            )

            val focusedAnchor = state.anchors.firstOrNull { it.deviceId == state.focusedDeviceId }
            val lockedDevice = state.lockedDevice
            val targetNorm = focusedAnchor?.let { Offset(it.viewportX, it.viewportY) }

            // Place the floating live screen feed right beside the gazed/locked physical device!
            val feedNorm = focusedAnchor?.let { anchor ->
                val feedX = if (anchor.viewportX < 0.5f) {
                    (anchor.viewportX + 0.34f).coerceAtMost(0.76f)
                } else {
                    (anchor.viewportX - 0.34f).coerceAtLeast(0.24f)
                }
                val feedY = anchor.viewportY.coerceIn(0.26f, 0.68f)
                Offset(feedX, feedY)
            }

            // Custom AGSL RuntimeShader Reticle + Glowing Bézier Data Tether
            OpticsOverlayLayer(
                timeSec = timeSec,
                targetNormalized = targetNorm,
                feedAnchorNormalized = if (lockedDevice != null) feedNorm else null,
                lockProgress = state.optics.acquireProgress,
                tetherIntensity = if (lockedDevice != null) 1f else state.optics.lockStrength * 0.45f,
                primaryColor = palette.primaryAccent,
                accentColor = palette.secondaryAccent,
                modifier = Modifier.fillMaxSize(),
            )

            // 4 Interactive Spatial Physical Device Anchors
            state.devices.forEach { device ->
                val anchor = state.anchors.firstOrNull { it.deviceId == device.id } ?: return@forEach
                val isLocked = state.optics.lockedDeviceId == device.id
                val isAcquiring = state.optics.candidateDeviceId == device.id && !isLocked
                val chipW = 196.dp
                val chipH = 78.dp
                val offsetX = (anchor.viewportX * viewportW).roundToInt() - (chipW.value * 0.5f).roundToInt()
                val offsetY = (anchor.viewportY * viewportH).roundToInt() - (chipH.value * 0.5f).roundToInt()

                SpatialDeviceNodeChip(
                    device = device,
                    anchor = anchor,
                    isLocked = isLocked,
                    isAcquiring = isAcquiring,
                    acquireProgress = if (isAcquiring) state.optics.acquireProgress else if (isLocked) 1f else 0f,
                    palette = palette,
                    modifier = Modifier
                        .offset {
                            IntOffset(
                                x = offsetX.coerceIn(14, (viewportW.toInt() - 220).coerceAtLeast(14)),
                                y = offsetY.coerceIn(66, (viewportH.toInt() - 110).coerceAtLeast(66)),
                            )
                        }
                        .width(chipW)
                        .heightIn(min = SpatialTokens.MinHitTarget)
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

            // Floating Live Screen Feed anchored directly next to the locked target via Bézier Data Tether
            if (lockedDevice != null && feedNorm != null) {
                val cardW = 290.dp
                val cardH = 216.dp
                val feedX = (feedNorm.x * viewportW).roundToInt() - 145
                val feedY = (feedNorm.y * viewportH).roundToInt() - 108

                FloatingLiveFeedCard(
                    device = lockedDevice,
                    state = state,
                    timeSec = timeSec,
                    palette = palette,
                    onDetach = onDetachStreamWindow,
                    modifier = Modifier
                        .offset {
                            IntOffset(
                                x = feedX.coerceIn(16, (viewportW.toInt() - 310).coerceAtLeast(16)),
                                y = feedY.coerceIn(66, (viewportH.toInt() - 240).coerceAtLeast(66)),
                            )
                        }
                        .width(cardW)
                        .height(cardH),
                )
            }

            // Top single-line calm status strip inside viewport (no duplicate header bars)
            Row(
                modifier = Modifier
                    .align(Alignment.TopStart)
                    .fillMaxWidth()
                    .padding(16.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    StatusBadge(
                        text = state.optics.state.name,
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

                StatusBadge(
                    text = "CPU ${state.host.cpuPercent.toInt()}% · ${state.host.thermalC.toInt()}°C",
                    accent = palette.primaryAccent,
                    palette = palette,
                )
            }
        }

        // Right Column: Tiered Signal Action Deck + Segmented RAM Budget Gauge + Tier-3 Confirmation Card
        SignalActionDeckPanel(
            state = state,
            palette = palette,
            onTriggerAction = onTriggerAction,
            onPinAnchor = onPinAnchor,
            onDismissDeck = onDismissDeck,
            onDetachStreamWindow = onDetachStreamWindow,
            onConfirmPending = onConfirmPending,
            onCancelPending = onCancelPending,
            modifier = Modifier
                .weight(0.95f)
                .fillMaxHeight(),
        )
    }
}

@Composable
private fun SpatialPerspectiveGrid(
    gridColor: Color,
    accentColor: Color,
    modifier: Modifier = Modifier,
) {
    Canvas(modifier = modifier) {
        val horizonY = size.height * 0.24f
        val cols = 8
        for (i in 0..cols) {
            val frac = i.toFloat() / cols
            val topX = size.width * (0.18f + frac * 0.64f)
            val botX = size.width * (-0.12f + frac * 1.24f)
            drawLine(gridColor, Offset(topX, horizonY), Offset(botX, size.height), strokeWidth = 1.2f)
        }
        for (row in 0..6) {
            val t = row / 6f
            val y = horizonY + (size.height - horizonY) * (t * t)
            drawLine(gridColor, Offset(0f, y), Offset(size.width, y), strokeWidth = 1.2f)
        }
        drawLine(
            color = accentColor.copy(alpha = 0.26f),
            start = Offset(0f, horizonY),
            end = Offset(size.width, horizonY),
            strokeWidth = 1.5f,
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
    palette: NetSightPalette,
    modifier: Modifier = Modifier,
) {
    val borderCol = when {
        isLocked -> palette.secondaryAccent
        isAcquiring -> palette.primaryAccent
        else -> palette.glassBorder
    }
    val bgCol = if (isLocked) palette.glassCardElevated else palette.glassCardBg

    Column(
        modifier = modifier
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(bgCol)
            .border(BorderStroke(if (isLocked) 2.dp else 1.dp, borderCol), RoundedCornerShape(SpatialTokens.InnerRadius))
            .padding(horizontal = 14.dp, vertical = 10.dp),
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
                text = if (anchor.pinnedByUser) "ANCHOR" else device.status.uppercase(),
                color = if (anchor.pinnedByUser) palette.successAccent else palette.textSecondary,
                fontSize = 14.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = FontFamily.Monospace,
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
        if (isAcquiring && acquireProgress > 0.01f) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(4.dp)
                    .clip(RoundedCornerShape(2.dp))
                    .background(palette.glassBorder.copy(alpha = 0.4f)),
            ) {
                Box(
                    modifier = Modifier
                        .fillMaxWidth(acquireProgress.coerceIn(0f, 1f))
                        .fillMaxHeight()
                        .background(palette.secondaryAccent),
                )
            }
        } else {
            Text(
                text = device.metrics.entries.take(2).joinToString(" · ") { "${it.key} ${it.value}" },
                color = palette.textSecondary,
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
    timeSec: Float,
    palette: NetSightPalette,
    onDetach: () -> Unit,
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
                text = "LIVE FEED · ${device.name}",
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
                    text = "POP OUT",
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
            LiveDeviceFeedCanvas(
                device = device,
                liveFrame = if (state.liveFeedDeviceId == device.id) state.liveFeedFrame else null,
                timeSec = timeSec,
                audioSpectrum = state.audioSpectrum,
                roomPowerHistory = state.roomPowerHistory,
                cameraAlertLevel = state.cameraAlertLevel,
                primaryColor = palette.primaryAccent,
                accentColor = palette.secondaryAccent,
                surfaceTint = palette.feedSurface,
            )
            Text(
                text = if (state.liveFeedDeviceId == device.id && state.liveFeedFrame != null) {
                    "MJPEG LIVE"
                } else {
                    "SIMGRID 60FPS"
                },
                color = Color.White.copy(alpha = 0.82f),
                fontSize = 14.sp,
                fontWeight = FontWeight.Bold,
                fontFamily = FontFamily.Monospace,
                modifier = Modifier
                    .align(Alignment.BottomEnd)
                    .padding(6.dp),
            )
        }
    }
}

@Composable
private fun SignalActionDeckPanel(
    state: NetSightUiState,
    palette: NetSightPalette,
    onTriggerAction: (DeviceNode, SignalActionSpec) -> Unit,
    onPinAnchor: (DeviceNode) -> Unit,
    onDismissDeck: () -> Unit,
    onDetachStreamWindow: () -> Unit,
    onConfirmPending: () -> Unit,
    onCancelPending: () -> Unit,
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
        // Segmented Tactical RAM Budget Gauge
        SegmentedRamGauge(
            ram = state.ramBudget,
            palette = palette,
        )

        if (state.pendingConfirmation != null) {
            Tier3ConfirmationPanel(
                pending = state.pendingConfirmation,
                palette = palette,
                onConfirm = onConfirmPending,
                onCancel = onCancelPending,
            )
        } else if (locked == null) {
            Column(
                modifier = Modifier
                    .weight(1f)
                    .fillMaxWidth(),
                verticalArrangement = Arrangement.Center,
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                Text(
                    text = "SIGNAL DECK STANDBY",
                    color = palette.primaryAccent,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
                Spacer(modifier = Modifier.height(10.dp))
                Text(
                    text = "Gaze or select any physical device in the MR Optics Viewport to tether its live feed and arm tiered Signal Actions.",
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.BodyText,
                    fontWeight = FontWeight.Medium,
                )
            }
        } else {
            // Locked Target Header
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
                        text = locked.subtitle.ifBlank { "${locked.deviceKind.displayLabel} · ${locked.latencyMs}ms" },
                        color = palette.textSecondary,
                        fontSize = SpatialTokens.MetaText,
                        fontWeight = FontWeight.Medium,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }

                SpatialPillButton(
                    label = "CLOSE [X]",
                    accent = palette.textSecondary,
                    filled = false,
                    palette = palette,
                    onClick = onDismissDeck,
                )
            }

            // Actions list separated into Safe (Tier 1 & 2) and Destructive (Tier 3) with >=24dp gap
            val safeActions = locked.actions.filterNot { it.isDestructive }
            val destructiveActions = locked.actions.filter { it.isDestructive }

            Column(
                modifier = Modifier
                    .weight(1f)
                    .verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
            ) {
                safeActions.forEach { action ->
                    SignalActionButton(
                        action = action,
                        availableRam = state.ramBudget.availableInt,
                        palette = palette,
                        onClick = { onTriggerAction(locked, action) },
                    )
                }

                if (destructiveActions.isNotEmpty()) {
                    // Explicit >=24dp spatial separation before destructive Tier-3 system actions
                    Spacer(modifier = Modifier.height(SpatialTokens.DestructiveGap - SpatialTokens.MinGap))
                    Text(
                        text = "TIER-3 SYSTEM (CONFIRM REQUIRED)",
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

                // Multi-window & WorldAnchor quick utility row
                Spacer(modifier = Modifier.height(4.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
                ) {
                    SpatialPillButton(
                        label = "PIN ANCHOR",
                        accent = palette.primaryAccent,
                        filled = false,
                        palette = palette,
                        onClick = { onPinAnchor(locked) },
                        modifier = Modifier.weight(1f),
                    )
                    SpatialPillButton(
                        label = "VIDEO WINDOW",
                        accent = palette.secondaryAccent,
                        filled = false,
                        palette = palette,
                        onClick = onDetachStreamWindow,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}

@Composable
fun SegmentedRamGauge(
    ram: RamBudget,
    palette: NetSightPalette,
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
                text = "SIGNAL RAM BUDGET",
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
private fun Tier3ConfirmationPanel(
    pending: PendingConfirmation,
    palette: NetSightPalette,
    onConfirm: () -> Unit,
    onCancel: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
            .background(palette.dangerAccent.copy(alpha = 0.14f))
            .border(BorderStroke(1.5.dp, palette.dangerAccent), RoundedCornerShape(SpatialTokens.InnerRadius))
            .padding(18.dp),
        verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        Text(
            text = "CONFIRM TIER-3 SIGNAL",
            color = palette.dangerAccent,
            fontSize = 16.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
        Text(
            text = "${pending.action.label} on ${pending.deviceName} (${pending.action.ramCost} RAM)",
            color = palette.textPrimary,
            fontSize = SpatialTokens.BodyText,
            fontWeight = FontWeight.SemiBold,
        )
        Text(
            text = "Token armed: ${pending.confirmToken.take(20)}. Deliberate confirmation prevents accidental disruption.",
            color = palette.textSecondary,
            fontSize = SpatialTokens.MetaText,
        )
        Spacer(modifier = Modifier.height(8.dp))
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(SpatialTokens.DestructiveGap),
        ) {
            SpatialPillButton(
                label = "CANCEL",
                accent = palette.textSecondary,
                filled = false,
                palette = palette,
                onClick = onCancel,
                modifier = Modifier.weight(1f),
            )
            SpatialPillButton(
                label = "EXECUTE",
                accent = palette.dangerAccent,
                filled = true,
                palette = palette,
                onClick = onConfirm,
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun SpatialAnchorsView(
    state: NetSightUiState,
    palette: NetSightPalette,
    onPinDevice: (DeviceNode) -> Unit,
    onUnbindDevice: (String) -> Unit,
    onToggleDwell: () -> Unit,
    onEnterStage: () -> Unit,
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
                    text = "Spatial WorldAnchors & Ray Trackers",
                    color = palette.textPrimary,
                    fontSize = SpatialTokens.TitleText,
                    fontWeight = FontWeight.Bold,
                )
                Text(
                    text = "Active Ray: ${state.tracking.activeSource.name} · ${state.tracking.detectorStatus}",
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.MetaText,
                )
            }
            Row(horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap)) {
                SpatialPillButton(
                    label = if (state.authenticLongGazeDwell) "DWELL: 2.0s" else "DWELL: 0.42s",
                    accent = palette.secondaryAccent,
                    filled = false,
                    palette = palette,
                    onClick = onToggleDwell,
                )
                SpatialPillButton(
                    label = "FULL SPACE STAGE",
                    accent = palette.primaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = onEnterStage,
                )
            }
        }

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
                        text = "${device.name} (${device.deviceKind.displayLabel})",
                        color = palette.textPrimary,
                        fontSize = SpatialTokens.BodyText,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Text(
                        text = if (anchor?.pinnedByUser == true) {
                            "Bound WorldAnchor ${anchor.worldAnchorUuid?.take(14) ?: "local"} · (${"%.2f".format(anchor.worldX)}m, ${"%.2f".format(anchor.worldY)}m, ${"%.2f".format(anchor.worldZ)}m)"
                        } else {
                            "Default room coordinates · Ready for 1-pinch or Space Controller trigger bind"
                        },
                        color = palette.textSecondary,
                        fontSize = SpatialTokens.MetaText,
                        fontFamily = FontFamily.Monospace,
                    )
                }

                Row(horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap)) {
                    SpatialPillButton(
                        label = "PIN ANCHOR",
                        accent = palette.primaryAccent,
                        filled = true,
                        palette = palette,
                        onClick = { onPinDevice(device) },
                    )
                    if (anchor?.pinnedByUser == true) {
                        SpatialPillButton(
                            label = "UNBIND",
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

@Composable
private fun BridgePairingView(
    state: NetSightUiState,
    palette: NetSightPalette,
    onUrlChange: (String) -> Unit,
    onPairCodeChange: (String) -> Unit,
    onProbe: () -> Unit,
    onConnect: () -> Unit,
    onSwitchSimGrid: () -> Unit,
    onSelectDiscovered: (dev.netsight.mr.model.DiscoveredBridge) -> Unit,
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
                    text = "netdeck-bridge Connection & Pairing",
                    color = palette.textPrimary,
                    fontSize = SpatialTokens.TitleText,
                    fontWeight = FontWeight.Bold,
                )
                Text(
                    text = state.bridgeStatusLabel,
                    color = palette.primaryAccent,
                    fontSize = SpatialTokens.MetaText,
                    fontFamily = FontFamily.Monospace,
                )
            }
            SpatialPillButton(
                label = "SIMGRID DEMO",
                accent = palette.secondaryAccent,
                filled = state.connectionMode == ConnectionMode.SIM_GRID,
                palette = palette,
                onClick = onSwitchSimGrid,
            )
        }

        // Manual LAN URL (Zero autoFocus keyboard ambush!)
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                text = "Bridge LAN URL (e.g. http://<bridge-host>:9477)",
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
                text = if (!state.bridgeDemoHintCode.isNullOrBlank()) {
                    "6-Digit Pairing Token (Demo code detected: ${state.bridgeDemoHintCode})"
                } else {
                    "6-Digit Pairing Token"
                },
                color = palette.textSecondary,
                fontSize = SpatialTokens.MetaText,
                fontWeight = FontWeight.Medium,
            )
            SpatialTextInput(
                value = state.pairCodeInput,
                onValueChange = onPairCodeChange,
                palette = palette,
            )
        }

        Row(horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap)) {
            SpatialPillButton(
                label = "PROBE HEALTH",
                accent = palette.secondaryAccent,
                filled = false,
                palette = palette,
                onClick = onProbe,
            )
            SpatialPillButton(
                label = "PAIR & CONNECT",
                accent = palette.primaryAccent,
                filled = true,
                palette = palette,
                onClick = onConnect,
            )
        }

        // mDNS `_netsight._tcp.` discovered bridges
        Text(
            text = "mDNS DISCOVERED BRIDGES (_netsight._tcp)",
            color = palette.textSecondary,
            fontSize = 14.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
        if (state.discoveredBridges.isEmpty()) {
            Text(
                text = "Listening on LAN for _netsight._tcp advertisements (run `netdeck-bridge --listen :9477 --demo` on your host).",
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
                    Text(
                        text = "${found.serviceName} · ${found.baseUrl}",
                        color = palette.textPrimary,
                        fontSize = SpatialTokens.BodyText,
                        fontFamily = FontFamily.Monospace,
                    )
                    Text(
                        text = "SELECT",
                        color = palette.primaryAccent,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Bold,
                    )
                }
            }
        }
    }
}

@Composable
private fun SpatialTextInput(
    value: String,
    onValueChange: (String) -> Unit,
    palette: NetSightPalette,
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
                text = if (state.connectionMode == ConnectionMode.SIM_GRID) "SIMGRID MR" else "BRIDGE LIVE",
                accent = if (state.connectionMode == ConnectionMode.SIM_GRID) palette.secondaryAccent else palette.successAccent,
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
            horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            SpatialPillButton(
                label = if (state.themeMode == NetSightThemeMode.CYBER_OPTICS) "CYBER-OPTICS" else "ctOS MINIMAL",
                accent = palette.primaryAccent,
                filled = false,
                palette = palette,
                onClick = onToggleTheme,
            )
            SpatialPillButton(
                label = if (state.muted) "SFX MUTED" else "SFX ON",
                accent = if (state.muted) palette.textSecondary else palette.secondaryAccent,
                filled = false,
                palette = palette,
                onClick = onToggleMute,
            )
            SpatialPillButton(
                label = if (state.videoWindowOpen) "CLOSE STREAM" else "STREAM WINDOW",
                accent = palette.secondaryAccent,
                filled = state.videoWindowOpen,
                palette = palette,
                onClick = onToggleVideoWindow,
            )
            SpatialPillButton(
                label = "FULL SPACE MR",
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
            .padding(horizontal = 16.dp, vertical = 12.dp),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = label,
            color = if (filled) palette.textOnAccent else accent,
            fontSize = 14.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
            maxLines = 1,
        )
    }
}
