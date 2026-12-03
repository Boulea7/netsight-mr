package dev.netsight.mr.ui

import android.content.Context
import android.view.TextureView
import android.view.ViewGroup
import androidx.annotation.OptIn
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.DefaultHttpDataSource
import androidx.media3.exoplayer.DefaultLoadControl
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.hls.HlsMediaSource
import androidx.media3.exoplayer.rtsp.RtspMediaSource
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import com.pico.spatial.ui.design.Text
import dev.netsight.mr.graphics.RealMjpegFrameSurface
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.OnboardingStatus
import dev.netsight.mr.model.VideoPlaybackBackend
import dev.netsight.mr.ui.i18n.NetSightCopy
import dev.netsight.mr.ui.theme.NetSightPalette
import dev.netsight.mr.ui.theme.SpatialTokens

data class ResolvedVideoTarget(
    val backend: VideoPlaybackBackend,
    val uri: String?,
)

/**
 * Selects the highest-fidelity hardware-accelerated video source for a real device:
 * 1. Direct/relayed RTSP (`rtsp_url`) via Qualcomm Media3 ExoPlayer RTSP hardware codec
 * 2. HLS (`hls_url`) via Media3 ExoPlayer HLS hardware codec
 * 3. Smooth high-FPS MJPEG stream (`/stream/:id.mjpeg`) fallback
 * 4. Honest Kiroshi diagnostic panel when the device has no active stream
 */
object VideoSourceResolver {
    fun resolve(
        device: DeviceNode,
        mjpegAvailable: Boolean,
        media3FailedForUri: String?,
    ): ResolvedVideoTarget {
        val rtsp = device.rtspUrl?.trim().takeIf { !it.isNullOrBlank() }
        if (rtsp != null && rtsp != media3FailedForUri) {
            return ResolvedVideoTarget(VideoPlaybackBackend.MEDIA3_RTSP, rtsp)
        }
        val hls = device.hlsUrl?.trim().takeIf { !it.isNullOrBlank() }
        if (hls != null && hls != media3FailedForUri) {
            return ResolvedVideoTarget(VideoPlaybackBackend.MEDIA3_HLS, hls)
        }
        if (mjpegAvailable && device.streamUrl.isNotBlank()) {
            return ResolvedVideoTarget(VideoPlaybackBackend.MJPEG_FALLBACK, device.streamUrl)
        }
        return ResolvedVideoTarget(VideoPlaybackBackend.DIAGNOSTIC_IDLE, null)
    }
}

/**
 * Hardware-accelerated live video renderer for floating 3D MR WindowContainers and inline Optics feeds.
 * Uses Media3 ExoPlayer bound to a TextureView (never SurfaceView) so translucent PICO Spatial Compose
 * windows composite cleanly without punch-through artifacts, with seamless MJPEG fallback and honest
 * Kiroshi diagnostics when no live stream is available.
 */
@Composable
fun LiveHardwareVideoSurface(
    device: DeviceNode,
    liveMjpegFrame: ImageBitmap?,
    mjpegStreamConnected: Boolean,
    authToken: String?,
    timeSec: Float,
    palette: NetSightPalette,
    copy: NetSightCopy,
    onOpenProtocolHub: () -> Unit,
    onRequestMjpegFallback: (DeviceNode) -> Unit,
    modifier: Modifier = Modifier,
) {
    var failedMedia3Uri by remember(device.id, device.rtspUrl, device.hlsUrl) { mutableStateOf<String?>(null) }
    var media3Status by remember(device.id) { mutableStateOf("") }

    val resolved = VideoSourceResolver.resolve(
        device = device,
        mjpegAvailable = mjpegStreamConnected || device.streamUrl.isNotBlank(),
        media3FailedForUri = failedMedia3Uri,
    )

    // When Media3 falls back to MJPEG, ensure MJPEG pull loop is active on the controller.
    LaunchedEffect(device.id, resolved.backend) {
        if (resolved.backend == VideoPlaybackBackend.MJPEG_FALLBACK) {
            onRequestMjpegFallback(device)
        }
    }

    Box(
        modifier = modifier
            .fillMaxSize()
            .background(palette.feedSurface),
    ) {
        when (resolved.backend) {
            VideoPlaybackBackend.MEDIA3_RTSP,
            VideoPlaybackBackend.MEDIA3_HLS -> {
                val streamUri = resolved.uri.orEmpty()
                Media3TextureVideoView(
                    uri = streamUri,
                    isRtsp = resolved.backend == VideoPlaybackBackend.MEDIA3_RTSP,
                    authToken = authToken,
                    onPlaybackState = { media3Status = it },
                    onPlaybackError = { err ->
                        media3Status = err
                        failedMedia3Uri = streamUri
                    },
                    modifier = Modifier.fillMaxSize(),
                )
                VideoBackendBadge(
                    label = if (resolved.backend == VideoPlaybackBackend.MEDIA3_RTSP) {
                        copy.videoBackendRtsp
                    } else {
                        copy.videoBackendHls
                    },
                    detail = media3Status,
                    accent = palette.successAccent,
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .padding(8.dp),
                )
            }

            VideoPlaybackBackend.MJPEG_FALLBACK -> {
                if (liveMjpegFrame != null) {
                    RealMjpegFrameSurface(
                        liveFrame = liveMjpegFrame,
                        timeSec = timeSec,
                        tintColor = palette.primaryAccent,
                        modifier = Modifier.fillMaxSize(),
                    )
                    VideoBackendBadge(
                        label = copy.videoBackendMjpeg,
                        detail = "${liveMjpegFrame.width}x${liveMjpegFrame.height}",
                        accent = palette.primaryAccent,
                        modifier = Modifier
                            .align(Alignment.BottomEnd)
                            .padding(8.dp),
                    )
                } else {
                    KiroshiOpticalDiagnosticCard(
                        device = device,
                        palette = palette,
                        copy = copy,
                        headline = if (device.hasVideo) copy.bridgeConnecting else copy.videoDiagnosticTitle,
                        detail = if (device.hasVideo) {
                            "${device.streamUrl} · ${device.effectiveHost}"
                        } else {
                            copy.videoDiagnosticNoStream
                        },
                        onOpenProtocolHub = onOpenProtocolHub,
                    )
                }
            }

            VideoPlaybackBackend.DIAGNOSTIC_IDLE -> {
                KiroshiOpticalDiagnosticCard(
                    device = device,
                    palette = palette,
                    copy = copy,
                    headline = copy.videoDiagnosticTitle,
                    detail = if (device.onboardingStatus == OnboardingStatus.PAIRING_REQUIRED) {
                        device.pairingHint.ifBlank { copy.videoDiagnosticPairingRequired }
                    } else {
                        copy.videoDiagnosticNoStream
                    },
                    onOpenProtocolHub = onOpenProtocolHub,
                )
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun Media3TextureVideoView(
    uri: String,
    isRtsp: Boolean,
    authToken: String?,
    onPlaybackState: (String) -> Unit,
    onPlaybackError: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val player = remember(context, uri, isRtsp) {
        buildLowLatencyPlayer(context, uri, isRtsp, authToken)
    }

    DisposableEffect(player) {
        val listener = object : Player.Listener {
            override fun onPlaybackStateChanged(state: Int) {
                val label = when (state) {
                    Player.STATE_BUFFERING -> "BUFFERING"
                    Player.STATE_READY -> "LIVE HW"
                    Player.STATE_ENDED -> "ENDED"
                    else -> "IDLE"
                }
                onPlaybackState(label)
            }

            override fun onPlayerError(error: PlaybackException) {
                onPlaybackError(error.errorCodeName)
            }
        }
        player.addListener(listener)
        player.prepare()
        player.playWhenReady = true
        onDispose {
            player.removeListener(listener)
            player.release()
        }
    }

    AndroidView(
        modifier = modifier,
        factory = { ctx ->
            TextureView(ctx).apply {
                layoutParams = ViewGroup.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.MATCH_PARENT,
                )
                isOpaque = false
                player.setVideoTextureView(this)
            }
        },
        update = { view ->
            player.setVideoTextureView(view)
        },
    )
}

@OptIn(UnstableApi::class)
private fun buildLowLatencyPlayer(
    context: Context,
    uri: String,
    isRtsp: Boolean,
    authToken: String?,
): ExoPlayer {
    val loadControl = DefaultLoadControl.Builder()
        .setBufferDurationsMs(250, 1500, 150, 250)
        .build()

    val player = ExoPlayer.Builder(context)
        .setLoadControl(loadControl)
        .build()

    val mediaItem = MediaItem.fromUri(uri)
    val mediaSource = when {
        isRtsp -> RtspMediaSource.Factory()
            .setForceUseRtpTcp(true)
            .setTimeoutMs(5000L)
            .createMediaSource(mediaItem)

        uri.contains(".m3u8", ignoreCase = true) -> {
            val headers = if (!authToken.isNullOrBlank()) {
                mapOf("Authorization" to "Bearer $authToken")
            } else {
                emptyMap()
            }
            val httpFactory = DefaultHttpDataSource.Factory()
                .setDefaultRequestProperties(headers)
                .setConnectTimeoutMs(4000)
                .setReadTimeoutMs(6000)
            HlsMediaSource.Factory(httpFactory).createMediaSource(mediaItem)
        }

        else -> DefaultMediaSourceFactory(context).createMediaSource(mediaItem)
    }

    player.setMediaSource(mediaSource)
    return player
}

@Composable
private fun VideoBackendBadge(
    label: String,
    detail: String,
    accent: Color,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier
            .clip(RoundedCornerShape(10.dp))
            .background(Color(0xC0060D18))
            .border(BorderStroke(1.dp, accent.copy(alpha = 0.8f)), RoundedCornerShape(10.dp))
            .padding(horizontal = 10.dp, vertical = 5.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = if (detail.isNotBlank()) "$label · $detail" else label,
            color = accent,
            fontSize = 14.sp,
            fontWeight = FontWeight.Bold,
            fontFamily = FontFamily.Monospace,
        )
    }
}

@Composable
private fun KiroshiOpticalDiagnosticCard(
    device: DeviceNode,
    palette: NetSightPalette,
    copy: NetSightCopy,
    headline: String,
    detail: String,
    onOpenProtocolHub: () -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(14.dp),
        verticalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = headline,
                    color = palette.secondaryAccent,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.weight(1f),
                )
                Text(
                    text = device.protocol.ifBlank { device.deviceKind.badgeCode }.uppercase(),
                    color = palette.primaryAccent,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Bold,
                    fontFamily = FontFamily.Monospace,
                )
            }
            Text(
                text = detail,
                color = palette.textPrimary,
                fontSize = 14.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                text = buildString {
                    if (device.effectiveHost.isNotBlank()) append("IP ${device.effectiveHost}")
                    if (device.port > 0) append(":${device.port}")
                    if (device.vendor.isNotBlank()) append(" · ${device.vendor}")
                }.ifBlank { copy.videoDiagnosticGuide },
                color = palette.textSecondary,
                fontSize = 14.sp,
                fontFamily = FontFamily.Monospace,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }

        if (device.onboardingStatus == OnboardingStatus.PAIRING_REQUIRED || !device.hasVideo) {
            Spacer(modifier = Modifier.height(6.dp))
            SpatialPillButton(
                label = copy.configureProtocolCta,
                accent = palette.primaryAccent,
                filled = false,
                palette = palette,
                onClick = onOpenProtocolHub,
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}
