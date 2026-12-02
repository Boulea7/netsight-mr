package dev.netsight.mr.graphics

import android.graphics.RuntimeShader
import android.os.Build
import androidx.annotation.RequiresApi
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import dev.netsight.mr.model.DeviceKind
import dev.netsight.mr.model.DeviceNode
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.sin

/**
 * Custom AGSL RuntimeShaders (Android 13 / API 33+ through Android 16 on PICO Space Pro):
 * 1. RETICLE_OPTICS_AGSL: 4 animated tactical corner brackets snapping inward on lock + holographic scanline pulse.
 * 2. BEZIER_TETHER_AGSL: Glowing animated quadratic Bézier data tether with traveling optical telemetry packets.
 * 3. HOLO_FEED_SCANLINE_AGSL: Subtle translucent CRT/hologram scanline + chromatic edge vignette over live feeds.
 */
object OpticsAgslShaders {
    const val RETICLE_OPTICS_AGSL: String = """
        uniform float2 uResolution;
        uniform float2 uCenter;
        uniform float uTime;
        uniform float uLockProgress;
        uniform float uRadius;
        uniform float4 uPrimaryColor;
        uniform float4 uAccentColor;

        half4 main(float2 fragCoord) {
            float2 p = fragCoord - uCenter;
            float2 ap = abs(p);

            // Corner brackets contract smoothly from 1.48x radius to 1.0x radius as lock approaches 1.0
            float boxHalf = mix(uRadius * 1.48, uRadius, smoothstep(0.0, 1.0, uLockProgress));
            float armLen = boxHalf * mix(0.36, 0.50, uLockProgress);
            float thickness = mix(2.2, 3.4, uLockProgress);

            float dx = abs(ap.x - boxHalf);
            float dy = abs(ap.y - boxHalf);
            float inArmX = step(boxHalf - armLen, ap.x) * step(ap.x, boxHalf + thickness);
            float inArmY = step(boxHalf - armLen, ap.y) * step(ap.y, boxHalf + thickness);

            float horiz = smoothstep(thickness, 0.0, dy) * inArmX;
            float vert = smoothstep(thickness, 0.0, dx) * inArmY;
            float bracket = clamp(horiz + vert, 0.0, 1.0);

            // Soft optical bloom around the 4 corner brackets
            float glowH = exp(-dy * 0.24) * inArmX;
            float glowV = exp(-dx * 0.24) * inArmY;
            float bracketGlow = clamp(glowH + glowV, 0.0, 1.0) * 0.42;

            // Inner segmented optical ring & lock-acquire radial sweep
            float dist = length(p);
            float ringR = boxHalf * 0.62;
            float ringMask = smoothstep(2.0, 0.0, abs(dist - ringR));
            float angle = atan(p.y, p.x); // -pi .. pi
            float normAngle = (angle + 3.14159265) / 6.2831853;
            float sweep = step(normAngle, max(0.06, uLockProgress));
            float ticks = step(0.18, fract(normAngle * 12.0));
            float ring = ringMask * mix(0.28, 0.95, sweep) * ticks;

            // Holographic horizontal scanline pulse inside the reticle box
            float insideBox = step(ap.x, boxHalf) * step(ap.y, boxHalf);
            float scanPhase = fract(uTime * 0.55) * 2.0 - 1.0;
            float scanY = (p.y / max(boxHalf, 1.0)) - scanPhase;
            float scanBeam = exp(-abs(scanY) * 18.0) * insideBox * (0.28 + 0.22 * uLockProgress);
            float fineLines = (0.5 + 0.5 * sin(fragCoord.y * 0.9 - uTime * 4.0)) * insideBox * 0.06;

            // Center precision diamond pip
            float diamond = smoothstep(6.0, 3.0, ap.x + ap.y);

            float3 col = uPrimaryColor.rgb * (bracket + bracketGlow + fineLines)
                       + uAccentColor.rgb * (ring + scanBeam + diamond * 0.95);
            float alpha = clamp(bracket * 0.95 + bracketGlow * 0.45 + ring * 0.85 + scanBeam * 0.65 + diamond * 0.8 + fineLines, 0.0, 1.0);

            return half4(half3(col * alpha), half(alpha));
        }
    """

    const val BEZIER_TETHER_AGSL: String = """
        uniform float2 uResolution;
        uniform float2 uStart;
        uniform float2 uControl;
        uniform float2 uEnd;
        uniform float uTime;
        uniform float uIntensity;
        uniform float4 uPrimaryColor;
        uniform float4 uAccentColor;

        half4 main(float2 fragCoord) {
            float minDist = 1e6;
            float bestT = 0.0;

            // Sample 24 segments along quadratic Bezier B(t) for exact visual smoothness on mobile GPU
            float2 prev = uStart;
            for (int i = 1; i <= 24; i++) {
                float t = float(i) / 24.0;
                float inv = 1.0 - t;
                float2 curr = inv * inv * uStart + 2.0 * inv * t * uControl + t * t * uEnd;

                float2 pa = fragCoord - prev;
                float2 ba = curr - prev;
                float denom = max(dot(ba, ba), 0.0001);
                float h = clamp(dot(pa, ba) / denom, 0.0, 1.0);
                float d = length(pa - ba * h);
                if (d < minDist) {
                    minDist = d;
                    bestT = mix(float(i - 1) / 24.0, t, h);
                }
                prev = curr;
            }

            float core = smoothstep(3.2, 0.6, minDist);
            float halo = exp(-minDist * 0.14) * 0.55;

            // Traveling glowing data packets moving from locked device -> floating screen feed
            float packetA = exp(-pow(fract(bestT - uTime * 0.62) - 0.5, 2.0) * 90.0);
            float packetB = exp(-pow(fract(bestT - uTime * 0.62 + 0.5) - 0.5, 2.0) * 90.0);
            float packets = (packetA + packetB) * exp(-minDist * 0.22);

            // Glowing anchor rings at both ends
            float startRing = smoothstep(2.4, 0.0, abs(length(fragCoord - uStart) - 9.0));
            float endRing = smoothstep(2.4, 0.0, abs(length(fragCoord - uEnd) - 8.0));
            float endpoints = clamp(startRing + endRing, 0.0, 1.0);

            float3 col = mix(uPrimaryColor.rgb, uAccentColor.rgb, clamp(bestT * 0.8 + packets * 0.6, 0.0, 1.0));
            float energy = clamp((core + halo + packets * 1.15 + endpoints) * uIntensity, 0.0, 1.0);
            return half4(half3(col * energy), half(energy));
        }
    """

    const val HOLO_FEED_SCANLINE_AGSL: String = """
        uniform float2 uResolution;
        uniform float uTime;
        uniform float4 uTintColor;

        half4 main(float2 fragCoord) {
            float2 uv = fragCoord / max(uResolution, float2(1.0, 1.0));
            float scan = 0.5 + 0.5 * sin(fragCoord.y * 1.35 - uTime * 5.2);
            float sweepY = fract(uTime * 0.35);
            float sweep = exp(-abs(uv.y - sweepY) * 24.0) * 0.22;
            float edge = smoothstep(0.32, 0.72, length(uv - 0.5));
            float alpha = clamp(scan * 0.055 + sweep + edge * 0.16, 0.0, 0.38);
            return half4(half3(uTintColor.rgb * alpha), half(alpha));
        }
    """
}

/**
 * Renders the procedural tactical reticle + animated glowing Bézier Data Tether using AGSL RuntimeShader
 * on Android 13+ / Android 16 (PICO Space Pro), with a crisp Canvas fallback on API 32.
 */
@Composable
fun OpticsOverlayLayer(
    timeSec: Float,
    targetNormalized: Offset?,
    feedAnchorNormalized: Offset?,
    lockProgress: Float,
    tetherIntensity: Float,
    primaryColor: Color,
    accentColor: Color,
    modifier: Modifier = Modifier,
) {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        OpticsAgslOverlayApi33(
            timeSec = timeSec,
            targetNormalized = targetNormalized,
            feedAnchorNormalized = feedAnchorNormalized,
            lockProgress = lockProgress,
            tetherIntensity = tetherIntensity,
            primaryColor = primaryColor,
            accentColor = accentColor,
            modifier = modifier,
        )
    } else {
        OpticsCanvasFallbackOverlay(
            timeSec = timeSec,
            targetNormalized = targetNormalized,
            feedAnchorNormalized = feedAnchorNormalized,
            lockProgress = lockProgress,
            tetherIntensity = tetherIntensity,
            primaryColor = primaryColor,
            accentColor = accentColor,
            modifier = modifier,
        )
    }
}

@RequiresApi(Build.VERSION_CODES.TIRAMISU)
@Composable
private fun OpticsAgslOverlayApi33(
    timeSec: Float,
    targetNormalized: Offset?,
    feedAnchorNormalized: Offset?,
    lockProgress: Float,
    tetherIntensity: Float,
    primaryColor: Color,
    accentColor: Color,
    modifier: Modifier = Modifier,
) {
    val reticleShader = remember { RuntimeShader(OpticsAgslShaders.RETICLE_OPTICS_AGSL) }
    val tetherShader = remember { RuntimeShader(OpticsAgslShaders.BEZIER_TETHER_AGSL) }

    Canvas(modifier = modifier.fillMaxSize()) {
        if (size.width <= 1f || size.height <= 1f) return@Canvas

        if (targetNormalized != null) {
            val center = Offset(targetNormalized.x * size.width, targetNormalized.y * size.height)
            val baseRadius = (min(size.width, size.height) * 0.115f).coerceIn(44f, 92f)

            reticleShader.setFloatUniform("uResolution", size.width, size.height)
            reticleShader.setFloatUniform("uCenter", center.x, center.y)
            reticleShader.setFloatUniform("uTime", timeSec)
            reticleShader.setFloatUniform("uLockProgress", lockProgress.coerceIn(0f, 1f))
            reticleShader.setFloatUniform("uRadius", baseRadius)
            reticleShader.setFloatUniform(
                "uPrimaryColor",
                primaryColor.red,
                primaryColor.green,
                primaryColor.blue,
                primaryColor.alpha,
            )
            reticleShader.setFloatUniform(
                "uAccentColor",
                accentColor.red,
                accentColor.green,
                accentColor.blue,
                accentColor.alpha,
            )
            drawRect(brush = ShaderBrush(reticleShader), size = size)

            if (feedAnchorNormalized != null && tetherIntensity > 0.02f) {
                val end = Offset(feedAnchorNormalized.x * size.width, feedAnchorNormalized.y * size.height)
                val control = Offset(
                    x = (center.x + end.x) * 0.5f,
                    y = min(center.y, end.y) - size.height * 0.14f,
                )
                tetherShader.setFloatUniform("uResolution", size.width, size.height)
                tetherShader.setFloatUniform("uStart", center.x, center.y)
                tetherShader.setFloatUniform("uControl", control.x, control.y)
                tetherShader.setFloatUniform("uEnd", end.x, end.y)
                tetherShader.setFloatUniform("uTime", timeSec)
                tetherShader.setFloatUniform("uIntensity", tetherIntensity.coerceIn(0f, 1f))
                tetherShader.setFloatUniform(
                    "uPrimaryColor",
                    primaryColor.red,
                    primaryColor.green,
                    primaryColor.blue,
                    primaryColor.alpha,
                )
                tetherShader.setFloatUniform(
                    "uAccentColor",
                    accentColor.red,
                    accentColor.green,
                    accentColor.blue,
                    accentColor.alpha,
                )
                drawRect(brush = ShaderBrush(tetherShader), size = size)
            }
        }
    }
}

@Composable
private fun OpticsCanvasFallbackOverlay(
    timeSec: Float,
    targetNormalized: Offset?,
    feedAnchorNormalized: Offset?,
    lockProgress: Float,
    tetherIntensity: Float,
    primaryColor: Color,
    accentColor: Color,
    modifier: Modifier = Modifier,
) {
    Canvas(modifier = modifier.fillMaxSize()) {
        if (targetNormalized == null) return@Canvas
        val center = Offset(targetNormalized.x * size.width, targetNormalized.y * size.height)
        val radius = (min(size.width, size.height) * 0.115f).coerceIn(44f, 92f)
        val boxHalf = radius * (1.48f - 0.48f * lockProgress.coerceIn(0f, 1f))
        val arm = boxHalf * 0.44f
        val stroke = Stroke(width = 3.2f, cap = StrokeCap.Round)

        val corners = listOf(
            Triple(Offset(center.x - boxHalf, center.y - boxHalf), 1f, 1f),
            Triple(Offset(center.x + boxHalf, center.y - boxHalf), -1f, 1f),
            Triple(Offset(center.x - boxHalf, center.y + boxHalf), 1f, -1f),
            Triple(Offset(center.x + boxHalf, center.y + boxHalf), -1f, -1f),
        )
        corners.forEach { (origin, dx, dy) ->
            drawLine(primaryColor, origin, Offset(origin.x + dx * arm, origin.y), strokeWidth = 3.5f, cap = StrokeCap.Round)
            drawLine(primaryColor, origin, Offset(origin.x, origin.y + dy * arm), strokeWidth = 3.5f, cap = StrokeCap.Round)
        }
        drawCircle(accentColor.copy(alpha = 0.7f), radius = boxHalf * 0.58f, center = center, style = stroke)

        if (feedAnchorNormalized != null && tetherIntensity > 0.02f) {
            val end = Offset(feedAnchorNormalized.x * size.width, feedAnchorNormalized.y * size.height)
            val ctrl = Offset((center.x + end.x) * 0.5f, min(center.y, end.y) - size.height * 0.14f)
            val path = Path().apply {
                moveTo(center.x, center.y)
                quadraticTo(ctrl.x, ctrl.y, end.x, end.y)
            }
            drawPath(
                path = path,
                brush = Brush.linearGradient(listOf(primaryColor, accentColor), start = center, end = end),
                alpha = tetherIntensity,
                style = Stroke(width = 4f, cap = StrokeCap.Round),
            )
            // Animated data packet dot along Bezier curve
            val t = ((timeSec * 0.65f) % 1f + 1f) % 1f
            val inv = 1f - t
            val pkt = Offset(
                x = inv * inv * center.x + 2f * inv * t * ctrl.x + t * t * end.x,
                y = inv * inv * center.y + 2f * inv * t * ctrl.y + t * t * end.y,
            )
            drawCircle(accentColor, radius = 6f, center = pkt, alpha = tetherIntensity)
        }
    }
}

/**
 * Floating Live Screen Feed canvas:
 * - Renders decoded MJPEG ImageBitmap from `netdeck-bridge` when streaming live.
 * - Otherwise renders procedural 60fps virtual display content in SimGrid MR Demo Mode:
 *   Workstation terminal build stream, Media Console audio spectrum, Smart Node telemetry curve,
 *   or Security Feed optical radar — topped with our holographic AGSL scanline layer!
 */
@Composable
fun LiveDeviceFeedCanvas(
    device: DeviceNode,
    liveFrame: ImageBitmap?,
    timeSec: Float,
    audioSpectrum: List<Float>,
    roomPowerHistory: List<Float>,
    cameraAlertLevel: Float,
    primaryColor: Color,
    accentColor: Color,
    surfaceTint: Color,
    modifier: Modifier = Modifier,
) {
    val scanShader = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        remember { RuntimeShader(OpticsAgslShaders.HOLO_FEED_SCANLINE_AGSL) }
    } else {
        null
    }

    Canvas(modifier = modifier.fillMaxSize()) {
        drawRect(color = surfaceTint)

        if (liveFrame != null) {
            drawImage(
                image = liveFrame,
                dstOffset = IntOffset.Zero,
                dstSize = IntSize(size.width.toInt().coerceAtLeast(1), size.height.toInt().coerceAtLeast(1)),
            )
        } else {
            when (device.deviceKind) {
                DeviceKind.WORKSTATION -> drawWorkstationProceduralFeed(
                    timeSec = timeSec,
                    locked = device.status == "locked",
                    dimmed = device.status == "dimmed",
                    primary = primaryColor,
                    accent = accentColor,
                )

                DeviceKind.MEDIA -> drawMediaSpectrumFeed(
                    spectrum = audioSpectrum,
                    playing = device.status != "paused",
                    primary = primaryColor,
                    accent = accentColor,
                )

                DeviceKind.SMART_NODE -> drawSmartNodeTelemetryFeed(
                    history = roomPowerHistory,
                    dimmed = device.status == "dimmed" || device.status == "standby",
                    timeSec = timeSec,
                    primary = primaryColor,
                    accent = accentColor,
                )

                DeviceKind.CAMERA -> drawSecurityCameraFeed(
                    timeSec = timeSec,
                    shuttered = device.status == "shielded" || device.status == "isolated",
                    alertLevel = cameraAlertLevel,
                    primary = primaryColor,
                    accent = accentColor,
                )
            }
        }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && scanShader != null) {
            scanShader.setFloatUniform("uResolution", size.width, size.height)
            scanShader.setFloatUniform("uTime", timeSec)
            scanShader.setFloatUniform(
                "uTintColor",
                primaryColor.red,
                primaryColor.green,
                primaryColor.blue,
                1f,
            )
            drawRect(brush = ShaderBrush(scanShader), size = size)
        }
    }
}

private fun androidx.compose.ui.graphics.drawscope.DrawScope.drawWorkstationProceduralFeed(
    timeSec: Float,
    locked: Boolean,
    dimmed: Boolean,
    primary: Color,
    accent: Color,
) {
    val alphaScale = if (dimmed) 0.45f else 1f
    val padX = size.width * 0.08f
    val topY = size.height * 0.14f
    val lineGap = size.height * 0.085f
    val maxBarW = size.width * 0.80f

    // Simulated terminal build bars + animated progress line
    for (row in 0 until 7) {
        val y = topY + row * lineGap
        val pulse = 0.5f + 0.5f * sin(timeSec * 2.2f + row * 0.9f)
        val widthFrac = if (locked) 0.22f + (row % 2) * 0.12f else (0.28f + 0.58f * pulse)
        val col = when {
            locked -> accent.copy(alpha = 0.45f)
            row == 6 -> accent.copy(alpha = 0.9f * alphaScale)
            row % 3 == 0 -> primary.copy(alpha = 0.85f * alphaScale)
            else -> Color.White.copy(alpha = 0.42f * alphaScale)
        }
        drawRect(
            color = col,
            topLeft = Offset(padX, y),
            size = Size(maxBarW * widthFrac, lineGap * 0.42f),
        )
    }

    // Bottom live CPU/GPU sparkline ribbon
    val ribbonY = size.height * 0.84f
    val path = Path()
    for (i in 0..24) {
        val x = padX + (maxBarW * i / 24f)
        val wave = sin(timeSec * 3.1f + i * 0.55f) * (size.height * 0.055f)
        val y = ribbonY + if (locked) 0f else wave
        if (i == 0) path.moveTo(x, y) else path.lineTo(x, y)
    }
    drawPath(path, color = accent.copy(alpha = 0.9f * alphaScale), style = Stroke(width = 3f, cap = StrokeCap.Round))
}

private fun androidx.compose.ui.graphics.drawscope.DrawScope.drawMediaSpectrumFeed(
    spectrum: List<Float>,
    playing: Boolean,
    primary: Color,
    accent: Color,
) {
    val count = spectrum.size.coerceAtLeast(1)
    val padX = size.width * 0.07f
    val usableW = size.width - padX * 2f
    val barGap = usableW * 0.018f
    val barW = ((usableW - barGap * (count - 1)) / count).coerceAtLeast(4f)
    val bottomY = size.height * 0.88f
    val maxH = size.height * 0.68f

    spectrum.forEachIndexed { idx, value ->
        val h = (value * maxH).coerceAtLeast(6f)
        val x = padX + idx * (barW + barGap)
        val col = if (idx % 3 == 0) accent else primary
        drawRect(
            brush = Brush.verticalGradient(
                colors = listOf(col.copy(alpha = if (playing) 0.95f else 0.35f), col.copy(alpha = 0.22f)),
                startY = bottomY - h,
                endY = bottomY,
            ),
            topLeft = Offset(x, bottomY - h),
            size = Size(barW, h),
        )
        drawRect(
            color = Color.White.copy(alpha = if (playing) 0.85f else 0.25f),
            topLeft = Offset(x, bottomY - h - 4f),
            size = Size(barW, 3f),
        )
    }
}

private fun androidx.compose.ui.graphics.drawscope.DrawScope.drawSmartNodeTelemetryFeed(
    history: List<Float>,
    dimmed: Boolean,
    timeSec: Float,
    primary: Color,
    accent: Color,
) {
    val padX = size.width * 0.08f
    val usableW = size.width - padX * 2f
    val topY = size.height * 0.16f
    val usableH = size.height * 0.68f

    // Horizontal calibration grid
    for (g in 0..3) {
        val y = topY + usableH * (g / 3f)
        drawLine(primary.copy(alpha = 0.18f), Offset(padX, y), Offset(padX + usableW, y), strokeWidth = 1.5f)
    }

    if (history.size >= 2) {
        val curve = Path()
        history.forEachIndexed { idx, v ->
            val x = padX + usableW * (idx.toFloat() / (history.size - 1))
            val y = topY + usableH * (1f - v.coerceIn(0f, 1f))
            if (idx == 0) curve.moveTo(x, y) else curve.lineTo(x, y)
        }
        drawPath(
            path = curve,
            color = if (dimmed) primary.copy(alpha = 0.55f) else accent,
            style = Stroke(width = 3.5f, cap = StrokeCap.Round),
        )
    }

    // Pulsing mesh beacon ring
    val beaconCenter = Offset(size.width * 0.82f, size.height * 0.26f)
    val pulseR = 8f + 12f * ((timeSec * 0.7f) % 1f)
    drawCircle(primary.copy(alpha = 0.45f), radius = pulseR, center = beaconCenter, style = Stroke(width = 2f))
    drawCircle(if (dimmed) primary else accent, radius = 6f, center = beaconCenter)
}

private fun androidx.compose.ui.graphics.drawscope.DrawScope.drawSecurityCameraFeed(
    timeSec: Float,
    shuttered: Boolean,
    alertLevel: Float,
    primary: Color,
    accent: Color,
) {
    val center = Offset(size.width * 0.5f, size.height * 0.52f)
    val radius = min(size.width, size.height) * 0.34f

    if (shuttered) {
        // Privacy diagonal shield bars
        for (i in -4..6) {
            val x0 = i * size.width * 0.16f
            drawLine(
                color = accent.copy(alpha = 0.35f),
                start = Offset(x0, 0f),
                end = Offset(x0 + size.height * 0.5f, size.height),
                strokeWidth = 6f,
            )
        }
        return
    }

    // Concentric optic radar rings + sweeping sector line
    for (ring in listOf(0.4f, 0.72f, 1.0f)) {
        drawCircle(
            color = primary.copy(alpha = 0.32f),
            radius = radius * ring,
            center = center,
            style = Stroke(width = 1.8f),
        )
    }
    drawLine(primary.copy(alpha = 0.24f), Offset(center.x - radius, center.y), Offset(center.x + radius, center.y), 1.5f)
    drawLine(primary.copy(alpha = 0.24f), Offset(center.x, center.y - radius), Offset(center.x, center.y + radius), 1.5f)

    val sweepAngle = (timeSec * 1.4f) % (2f * PI.toFloat())
    val end = Offset(center.x + cos(sweepAngle) * radius, center.y + sin(sweepAngle) * radius)
    drawLine(accent.copy(alpha = 0.9f), center, end, strokeWidth = 3f, cap = StrokeCap.Round)

    // Simulated moving optic target blip
    val blipAngle = 0.7f + sin(timeSec * 0.4f) * 0.5f
    val blipPos = Offset(
        center.x + cos(blipAngle) * radius * 0.58f,
        center.y + sin(blipAngle) * radius * 0.58f,
    )
    drawCircle(accent.copy(alpha = (0.4f + alertLevel).coerceIn(0.3f, 1f)), radius = 6f, center = blipPos)
}
