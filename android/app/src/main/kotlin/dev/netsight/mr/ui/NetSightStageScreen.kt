package dev.netsight.mr.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import com.pico.spatial.ui.platform.containers.LocalSpatialNavigator
import dev.netsight.mr.graphics.HoldToBreachRing
import dev.netsight.mr.ui.i18n.NetSightI18n
import dev.netsight.mr.ui.theme.SpatialTokens
import dev.netsight.mr.ui.theme.paletteFor
import kotlinx.coroutines.launch

/**
 * Full Space Mixed Reality `Stage` (`NetSightMRStage`) for Stage 3 "Pin to Reality":
 * Activates real PICO `WorldTrackingManager`, `HMDTrackingProvider`, `EyeTrackingProvider`,
 * `HandTrackingProvider`, and `ControllerTrackingProvider` over VST passthrough so users can gaze
 * at physical cameras, TVs, monitors, or lights and pinch to bind persistent 3D Kiroshi tags —
 * and complete 1.5s Hold-to-Breach pinch confirmation hands-free!
 */
@Composable
fun NetSightStageScreen(
    controller: NetSightController,
    modifier: Modifier = Modifier,
) {
    val state by controller.state.collectAsState()
    val palette = paletteFor(state.themeMode)
    val copy = NetSightI18n.copyFor(state.language)
    val navigator = LocalSpatialNavigator.current
    val scope = rememberCoroutineScope()

    DisposableEffect(controller) {
        controller.startFullSpaceTracking()
        onDispose {
            controller.stopFullSpaceTracking()
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .padding(24.dp),
    ) {
        // Hands-free Hold-to-Breach confirmation ring floating center-stage when confirm-tier action is armed
        val pending = state.pendingConfirmation
        if (pending != null) {
            Column(
                modifier = Modifier
                    .align(Alignment.Center)
                    .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
                    .background(palette.glassCardElevated)
                    .border(BorderStroke(2.dp, palette.dangerAccent), RoundedCornerShape(SpatialTokens.OuterRadius))
                    .padding(24.dp),
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = copy.holdToBreachTitle,
                    color = palette.dangerAccent,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
                Box(contentAlignment = Alignment.Center, modifier = Modifier.size(136.dp)) {
                    HoldToBreachRing(
                        progress = pending.holdProgress,
                        active = pending.holdActive,
                        accentColor = palette.secondaryAccent,
                        dangerColor = palette.dangerAccent,
                        trackColor = palette.glassBorder,
                        modifier = Modifier.fillMaxSize(),
                    )
                    Text(
                        text = "${(pending.holdProgress * 100).toInt()}%",
                        color = palette.textPrimary,
                        fontSize = 22.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace,
                    )
                }
                Text(
                    text = "${pending.action.label} → ${pending.deviceName}",
                    color = palette.textPrimary,
                    fontSize = SpatialTokens.BodyText,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = copy.holdToBreachInstruction,
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.MetaText,
                )
                SpatialPillButton(
                    label = copy.holdToBreachCancel,
                    accent = palette.textSecondary,
                    filled = false,
                    palette = palette,
                    onClick = controller::cancelPendingConfirmation,
                )
            }
        }

        Column(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth(0.92f)
                .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
                .background(palette.glassCardBg)
                .border(
                    BorderStroke(1.5.dp, palette.primaryAccent.copy(alpha = 0.78f)),
                    RoundedCornerShape(SpatialTokens.OuterRadius),
                )
                .padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(
                        text = copy.stageHeaderTitle,
                        color = palette.primaryAccent,
                        fontSize = 18.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace,
                    )
                    Text(
                        text = "Ray=${state.tracking.activeSource.name} · HMD=${state.tracking.hmdTrackingActive} · Eye=${state.tracking.eyeTrackingActive} · Hand=${state.tracking.handTrackingActive} · Ctrl=${state.tracking.controllerConnected}",
                        color = palette.textSecondary,
                        fontSize = SpatialTokens.MetaText,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                    Text(
                        text = copy.stagePinInstruction,
                        color = palette.textSecondary,
                        fontSize = SpatialTokens.MetaText,
                    )
                }

                SpatialPillButton(
                    label = copy.exitStage,
                    accent = palette.secondaryAccent,
                    filled = true,
                    palette = palette,
                    onClick = {
                        controller.stopFullSpaceTracking()
                        scope.launch {
                            runCatching { navigator.closeStage() }
                        }
                    },
                )
            }

            // Quick 1-pinch / trigger WorldAnchor tagger bar for real discovered devices
            if (state.devices.isNotEmpty()) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
                ) {
                    state.devices.take(4).forEach { device ->
                        val pinned = state.anchors.any { it.deviceId == device.id && it.pinnedByUser }
                        SpatialPillButton(
                            label = if (pinned) "★ ${device.name.take(10)}" else "PIN ${device.name.take(10)}",
                            accent = when {
                                state.optics.lockedDeviceId == device.id -> palette.secondaryAccent
                                pinned -> palette.successAccent
                                else -> palette.primaryAccent
                            },
                            filled = state.optics.lockedDeviceId == device.id,
                            palette = palette,
                            onClick = {
                                controller.selectDevice(device.id)
                                controller.pinWorldAnchorForDevice(device)
                            },
                            modifier = Modifier.weight(1f),
                        )
                    }
                }
            } else {
                Text(
                    text = copy.anchorsEmpty,
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.MetaText,
                )
            }

            SegmentedRamGauge(ram = state.ramBudget, palette = palette, copy = copy)
        }
    }
}
