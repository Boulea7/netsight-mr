package dev.netsight.mr.ui

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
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
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import com.pico.spatial.ui.foundation.material.backgroundMaterial
import com.pico.spatial.ui.platform.Material
import com.pico.spatial.ui.platform.containers.LocalSpatialNavigator
import dev.netsight.mr.VIDEO_STREAM_WINDOW_ID
import dev.netsight.mr.graphics.LiveDeviceFeedCanvas
import dev.netsight.mr.ui.theme.SpatialTokens
import dev.netsight.mr.ui.theme.paletteFor

/**
 * Detached multi-window `VideoStreamWindow` (PICO OS 6 Spatial Compose WindowContainer).
 * Floats right next to the target device in Shared Space so the user can inspect the live MJPEG
 * or SimGrid 60fps virtual display while operating the Signal Deck in the primary window.
 */
@Composable
fun VideoStreamWindowScreen(
    controller: NetSightController,
    modifier: Modifier = Modifier,
) {
    val state by controller.state.collectAsState()
    val palette = paletteFor(state.themeMode)
    val navigator = LocalSpatialNavigator.current

    val infiniteTransition = rememberInfiniteTransition(label = "stream-window-clock")
    val animTimeSec by infiniteTransition.animateFloat(
        initialValue = 0f,
        targetValue = 60f,
        animationSpec = infiniteRepeatable(
            animation = tween(durationMillis = 60_000, easing = LinearEasing),
            repeatMode = RepeatMode.Restart,
        ),
        label = "stream-time",
    )

    val activeDevice = state.lockedDevice ?: state.devices.firstOrNull()
    Column(
        modifier = modifier
            .fillMaxSize()
            .backgroundMaterial(true, Material.Thin)
            .background(palette.glassWindowBg)
            .padding(18.dp),
        verticalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = activeDevice?.let { "VIDEO STREAM · ${it.name}" } ?: "VIDEO STREAM WINDOW",
                    color = palette.secondaryAccent,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
                Text(
                    text = activeDevice?.subtitle ?: "Select any target in NetSight MR",
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.MetaText,
                )
            }
            SpatialPillButton(
                label = "CLOSE [X]",
                accent = palette.textSecondary,
                filled = false,
                palette = palette,
                onClick = {
                    controller.setVideoWindowOpen(false)
                    runCatching {
                        navigator.closeWindowContainer(VIDEO_STREAM_WINDOW_ID, VIDEO_STREAM_WINDOW_ID)
                    }
                },
            )
        }

        Box(
            modifier = Modifier
                .weight(1f)
                .fillMaxWidth()
                .clip(RoundedCornerShape(SpatialTokens.InnerRadius))
                .border(BorderStroke(1.5.dp, palette.primaryAccent.copy(alpha = 0.7f)), RoundedCornerShape(SpatialTokens.InnerRadius)),
        ) {
            if (activeDevice != null) {
                LiveDeviceFeedCanvas(
                    device = activeDevice,
                    liveFrame = if (state.liveFeedDeviceId == activeDevice.id) state.liveFeedFrame else null,
                    timeSec = animTimeSec,
                    audioSpectrum = state.audioSpectrum,
                    roomPowerHistory = state.roomPowerHistory,
                    cameraAlertLevel = state.cameraAlertLevel,
                    primaryColor = palette.primaryAccent,
                    accentColor = palette.secondaryAccent,
                    surfaceTint = palette.feedSurface,
                )
            }
        }

        if (activeDevice != null) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(SpatialTokens.MinGap),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                activeDevice.actions.take(2).forEach { quickAction ->
                    SpatialPillButton(
                        label = "${quickAction.label} (${quickAction.ramCost} RAM)",
                        accent = palette.primaryAccent,
                        filled = false,
                        palette = palette,
                        onClick = { controller.triggerSignalAction(activeDevice, quickAction) },
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}
