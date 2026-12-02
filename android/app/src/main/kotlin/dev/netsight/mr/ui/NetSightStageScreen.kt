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
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import com.pico.spatial.ui.platform.containers.LocalSpatialNavigator
import dev.netsight.mr.ui.theme.SpatialTokens
import dev.netsight.mr.ui.theme.paletteFor
import kotlinx.coroutines.launch

/**
 * Full Space Mixed Reality `Stage` container for PICO Space Pro:
 * Activates SensePack (`WorldTrackingManager`) and TrackingPack (`ControllerTrackingProvider`,
 * `EyeTrackingProvider`, `HMDTrackingProvider`, `HandTrackingProvider`) for 1-pinch / 6DoF trigger
 * physical device WorldAnchor tagging over transparent VST passthrough.
 */
@Composable
fun NetSightStageScreen(
    controller: NetSightController,
    modifier: Modifier = Modifier,
) {
    val state by controller.state.collectAsState()
    val palette = paletteFor(state.themeMode)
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
        Column(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth(0.9f)
                .clip(RoundedCornerShape(SpatialTokens.OuterRadius))
                .background(palette.glassCardBg)
                .border(BorderStroke(1.5.dp, palette.primaryAccent.copy(alpha = 0.75f)), RoundedCornerShape(SpatialTokens.OuterRadius))
                .padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "NETSIGHT MR · FULL SPACE STAGE",
                        color = palette.primaryAccent,
                        fontSize = 18.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace,
                    )
                    Text(
                        text = "Ray: ${state.tracking.activeSource.name} · Eye=${state.tracking.eyeTrackingActive} · Controller=${state.tracking.controllerConnected} · Hand=${state.tracking.handTrackingActive}",
                        color = palette.textSecondary,
                        fontSize = SpatialTokens.MetaText,
                        fontFamily = FontFamily.Monospace,
                    )
                }

                SpatialPillButton(
                    label = "EXIT STAGE",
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

            // Quick 1-pinch / trigger WorldAnchor tagger bar for all 4 physical device classes
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
            ) {
                state.devices.forEach { device ->
                    SpatialPillButton(
                        label = "TAG ${device.deviceKind.badgeCode}",
                        accent = if (state.optics.lockedDeviceId == device.id) palette.secondaryAccent else palette.primaryAccent,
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

            SegmentedRamGauge(ram = state.ramBudget, palette = palette)
        }
    }
}
