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
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.pico.spatial.ui.design.Text
import com.pico.spatial.ui.foundation.material.backgroundMaterial
import com.pico.spatial.ui.platform.Material
import com.pico.spatial.ui.platform.containers.LocalSpatialNavigator
import dev.netsight.mr.VIDEO_STREAM_WINDOW_ID
import dev.netsight.mr.model.NavSection
import dev.netsight.mr.model.OnboardingStage
import dev.netsight.mr.ui.i18n.NetSightI18n
import dev.netsight.mr.ui.theme.SpatialTokens
import dev.netsight.mr.ui.theme.paletteFor

/**
 * Detached draggable floating 3D MR `WindowContainer` (`NetSightVideoStream`).
 * Decodes real RTSP/ONVIF cameras, Home Assistant streams, and Mac live screen feeds on Qualcomm
 * hardware via Media3 ExoPlayer (with high-FPS MJPEG fallback), or presents honest Kiroshi optical
 * diagnostics when no video stream is configured yet.
 */
@Composable
fun VideoStreamWindowScreen(
    controller: NetSightController,
    modifier: Modifier = Modifier,
) {
    val state by controller.state.collectAsState()
    val palette = paletteFor(state.themeMode)
    val copy = NetSightI18n.copyFor(state.language)
    val navigator = LocalSpatialNavigator.current
    val context = LocalContext.current

    // Close window container cleanly when controller intercepts Y/B Back press.
    LaunchedEffect(state.closeVideoWindowRequestSeq) {
        if (state.closeVideoWindowRequestSeq > 0L) {
            runCatching {
                navigator.closeWindowContainer(VIDEO_STREAM_WINDOW_ID, VIDEO_STREAM_WINDOW_ID)
            }
        }
    }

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

    val activeDevice = state.lockedDevice
        ?: state.devices.firstOrNull { it.supportsVideoFeed }
        ?: state.devices.firstOrNull()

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
                    text = activeDevice?.let { "${copy.videoWindowTitle} · ${it.name}" } ?: copy.videoWindowTitle,
                    color = palette.secondaryAccent,
                    fontSize = 18.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    text = activeDevice?.let {
                        buildString {
                            append(it.protocol.ifBlank { it.deviceKind.displayLabel(state.language) }.uppercase())
                            if (it.effectiveHost.isNotBlank()) append(" · ${it.effectiveHost}")
                            if (it.subtitle.isNotBlank()) append(" · ${it.subtitle}")
                        }
                    } ?: copy.deckStandbyBody,
                    color = palette.textSecondary,
                    fontSize = SpatialTokens.MetaText,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
            SpatialPillButton(
                label = copy.closeWindow,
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
                .border(
                    BorderStroke(1.5.dp, palette.primaryAccent.copy(alpha = 0.75f)),
                    RoundedCornerShape(SpatialTokens.InnerRadius),
                ),
        ) {
            if (activeDevice != null) {
                LiveHardwareVideoSurface(
                    device = activeDevice,
                    liveMjpegFrame = if (state.liveFeedDeviceId == activeDevice.id) state.liveFeedFrame else null,
                    mjpegStreamConnected = state.bridgeConnected,
                    authToken = controller.currentSessionToken,
                    timeSec = animTimeSec,
                    palette = palette,
                    copy = copy,
                    onOpenProtocolHub = {
                        controller.setOnboardingStage(OnboardingStage.STAGE_2_PROTOCOLS)
                        controller.setNavSection(NavSection.WIZARD)
                    },
                    onRequestMjpegFallback = controller::requestMjpegFallback,
                )
            } else {
                Column(
                    modifier = Modifier
                        .fillMaxSize()
                        .padding(24.dp),
                    verticalArrangement = Arrangement.Center,
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    Text(
                        text = copy.videoDiagnosticTitle,
                        color = palette.secondaryAccent,
                        fontSize = 18.sp,
                        fontWeight = FontWeight.Bold,
                        fontFamily = FontFamily.Monospace,
                    )
                    Text(
                        text = copy.videoDiagnosticGuide,
                        color = palette.textSecondary,
                        fontSize = SpatialTokens.BodyText,
                    )
                }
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
                        accent = if (quickAction.isDestructive) palette.dangerAccent else palette.primaryAccent,
                        filled = false,
                        palette = palette,
                        onClick = { controller.triggerSignalAction(activeDevice, quickAction) },
                        modifier = Modifier.weight(1f),
                    )
                }
                if (activeDevice.canHandOffToGazeDrop) {
                    SpatialPillButton(
                        label = copy.beamToGazeDrop,
                        accent = palette.secondaryAccent,
                        filled = true,
                        palette = palette,
                        onClick = { controller.handOffToGazeDrop(context, activeDevice) },
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
    }
}
