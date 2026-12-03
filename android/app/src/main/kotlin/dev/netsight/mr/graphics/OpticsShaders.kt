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
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.sin

/**
 * Original copyright-clean AGSL RuntimeShaders (Android 13 / API 33+ through Android 16 on Space Pro):
 * 1. RETICLE_OPTICS_AGSL: Kiroshi-inspired 4-corner contracting tactical brackets + segmented optical lock ring.
 * 2. BEZIER_TETHER_AGSL: Glowing animated quadratic Bézier data tether with traveling telemetry packets.
 * 3. HOLO_FEED_SCANLINE_AGSL: Subtle optical scanline overlay applied strictly over REAL decoded video feeds.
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

            // Corner brackets snap smoothly inward as gaze acquisition converges to 1.0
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

            float glowH = exp(-dy * 0.24) * inArmX;
            float glowV = exp(-dx * 0.24) * inArmY;
            float bracketGlow = clamp(glowH + glowV, 0.0, 1.0) * 0.42;

            // Segmented Kiroshi optical ring & radial lock progress sweep
            float dist = length(p);
            float ringR = boxHalf * 0.62;
            float ringMask = smoothstep(2.0, 0.0, abs(dist - ringR));
            float angle = atan(p.y, p.x);
            float normAngle = (angle + 3.14159265) / 6.2831853;
            float sweep = step(normAngle, max(0.06, uLockProgress));
            float ticks = step(0.18, fract(normAngle * 12.0));
            float ring = ringMask * mix(0.28, 0.95, sweep) * ticks;

            // Subtle internal scanline pulse
            float insideBox = step(ap.x, boxHalf) * step(ap.y, boxHalf);
            float scanPhase = fract(uTime * 0.55) * 2.0 - 1.0;
            float scanY = (p.y / max(boxHalf, 1.0)) - scanPhase;
            float scanBeam = exp(-abs(scanY) * 18.0) * insideBox * (0.26 + 0.22 * uLockProgress);
            float fineLines = (0.5 + 0.5 * sin(fragCoord.y * 0.9 - uTime * 4.0)) * insideBox * 0.05;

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

            float packetA = exp(-pow(fract(bestT - uTime * 0.62) - 0.5, 2.0) * 90.0);
            float packetB = exp(-pow(fract(bestT - uTime * 0.62 + 0.5) - 0.5, 2.0) * 90.0);
            float packets = (packetA + packetB) * exp(-minDist * 0.22);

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
            float sweep = exp(-abs(uv.y - sweepY) * 24.0) * 0.16;
            float edge = smoothstep(0.36, 0.76, length(uv - 0.5));
            float alpha = clamp(scan * 0.035 + sweep + edge * 0.12, 0.0, 0.26);
            return half4(half3(uTintColor.rgb * alpha), half(alpha));
        }
    """
}

/**
 * Renders the Kiroshi targeting reticle + animated glowing Bézier Data Tether using AGSL RuntimeShader
 * on Android 13+ / Android 16 (PICO Space Pro), with a crisp vector Canvas fallback on API 32.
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
 * Renders ONLY real decoded MJPEG frames topped with a subtle Kiroshi scanline shader.
 * Never renders procedural or simulated device imagery.
 */
@Composable
fun RealMjpegFrameSurface(
    liveFrame: ImageBitmap,
    timeSec: Float,
    tintColor: Color,
    modifier: Modifier = Modifier,
) {
    val scanShader = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        remember { RuntimeShader(OpticsAgslShaders.HOLO_FEED_SCANLINE_AGSL) }
    } else {
        null
    }

    Canvas(modifier = modifier.fillMaxSize()) {
        drawImage(
            image = liveFrame,
            dstOffset = IntOffset.Zero,
            dstSize = IntSize(size.width.toInt().coerceAtLeast(1), size.height.toInt().coerceAtLeast(1)),
        )
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && scanShader != null) {
            scanShader.setFloatUniform("uResolution", size.width, size.height)
            scanShader.setFloatUniform("uTime", timeSec)
            scanShader.setFloatUniform(
                "uTintColor",
                tintColor.red,
                tintColor.green,
                tintColor.blue,
                1f,
            )
            drawRect(brush = ShaderBrush(scanShader), size = size)
        }
    }
}

/**
 * Crisp Kiroshi / ctOS tactical radar background sweep for the live optics viewport & Stage 0 radar.
 * Visualizes scanning state and real discovered LAN nodes without fabricating telemetry.
 */
@Composable
fun KiroshiRadarBackdrop(
    timeSec: Float,
    gridColor: Color,
    primaryColor: Color,
    accentColor: Color,
    scanningActive: Boolean,
    modifier: Modifier = Modifier,
) {
    Canvas(modifier = modifier.fillMaxSize()) {
        val center = Offset(size.width * 0.5f, size.height * 0.54f)
        val maxR = min(size.width, size.height) * 0.44f

        // Subtle perspective azimuth rings
        listOf(0.32f, 0.62f, 0.92f).forEachIndexed { idx, ratio ->
            drawCircle(
                color = gridColor.copy(alpha = if (idx == 2) 0.5f else 0.34f),
                radius = maxR * ratio,
                center = center,
                style = Stroke(width = 1.4f),
            )
        }

        // Crosshair axes + Kiroshi outer ticks
        drawLine(
            color = gridColor.copy(alpha = 0.4f),
            start = Offset(center.x - maxR, center.y),
            end = Offset(center.x + maxR, center.y),
            strokeWidth = 1.2f,
        )
        drawLine(
            color = gridColor.copy(alpha = 0.4f),
            start = Offset(center.x, center.y - maxR),
            end = Offset(center.x, center.y + maxR),
            strokeWidth = 1.2f,
        )

        for (i in 0 until 24) {
            val ang = (i * 15.0) * PI / 180.0
            val inner = maxR * if (i % 3 == 0) 0.87f else 0.90f
            val outer = maxR * 0.95f
            drawLine(
                color = primaryColor.copy(alpha = if (i % 3 == 0) 0.45f else 0.22f),
                start = Offset(center.x + (cos(ang) * inner).toFloat(), center.y + (sin(ang) * inner).toFloat()),
                end = Offset(center.x + (cos(ang) * outer).toFloat(), center.y + (sin(ang) * outer).toFloat()),
                strokeWidth = if (i % 3 == 0) 2f else 1.2f,
            )
        }

        if (scanningActive) {
            val sweepDeg = (timeSec * 68f) % 360f
            drawArc(
                brush = Brush.sweepGradient(
                    0f to Color.Transparent,
                    0.78f to Color.Transparent,
                    0.96f to primaryColor.copy(alpha = 0.22f),
                    1f to accentColor.copy(alpha = 0.52f),
                    center = center,
                ),
                startAngle = sweepDeg,
                sweepAngle = 72f,
                useCenter = true,
                topLeft = Offset(center.x - maxR, center.y - maxR),
                size = Size(maxR * 2f, maxR * 2f),
            )
            val rad = Math.toRadians((sweepDeg + 72f).toDouble())
            drawLine(
                color = accentColor.copy(alpha = 0.72f),
                start = center,
                end = Offset(center.x + (cos(rad) * maxR).toFloat(), center.y + (sin(rad) * maxR).toFloat()),
                strokeWidth = 2.2f,
                cap = StrokeCap.Round,
            )
        }
    }
}

/**
 * Animated 1.5s Kiroshi Hold-to-Breach confirmation ring for confirm-tier quickhacks.
 */
@Composable
fun HoldToBreachRing(
    progress: Float,
    active: Boolean,
    accentColor: Color,
    dangerColor: Color,
    trackColor: Color,
    modifier: Modifier = Modifier,
) {
    val clamped = progress.coerceIn(0f, 1f)
    Canvas(modifier = modifier) {
        val strokeW = 7f
        val inset = strokeW * 1.4f
        val diameter = min(size.width, size.height) - inset * 2f
        val topLeft = Offset((size.width - diameter) / 2f, (size.height - diameter) / 2f)
        val arcSize = Size(diameter, diameter)
        val center = Offset(size.width / 2f, size.height / 2f)

        // Outer segmented track ticks
        val tickOuter = diameter * 0.54f
        val tickInner = diameter * 0.48f
        for (i in 0 until 16) {
            val rad = Math.toRadians(i * 22.5 - 90.0)
            val lit = (i.toFloat() / 16f) <= clamped
            drawLine(
                color = if (lit) dangerColor else trackColor.copy(alpha = 0.45f),
                start = Offset(center.x + (cos(rad) * tickInner).toFloat(), center.y + (sin(rad) * tickInner).toFloat()),
                end = Offset(center.x + (cos(rad) * tickOuter).toFloat(), center.y + (sin(rad) * tickOuter).toFloat()),
                strokeWidth = if (lit) 3f else 1.8f,
                cap = StrokeCap.Round,
            )
        }

        drawArc(
            color = trackColor.copy(alpha = 0.35f),
            startAngle = -90f,
            sweepAngle = 360f,
            useCenter = false,
            topLeft = topLeft,
            size = arcSize,
            style = Stroke(width = strokeW, cap = StrokeCap.Round),
        )

        if (clamped > 0.005f) {
            drawArc(
                brush = Brush.sweepGradient(
                    colors = listOf(accentColor, dangerColor, dangerColor),
                    center = center,
                ),
                startAngle = -90f,
                sweepAngle = 360f * clamped,
                useCenter = false,
                topLeft = topLeft,
                size = arcSize,
                style = Stroke(width = strokeW + if (active) 2f else 0f, cap = StrokeCap.Round),
            )
        }
    }
}
