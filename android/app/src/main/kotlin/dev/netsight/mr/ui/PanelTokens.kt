package dev.netsight.mr.ui

import androidx.compose.ui.graphics.Color
import java.net.URI
import kotlin.math.max
import kotlin.math.min

/**
 * Design tokens for the read-only ComputerPanel (T20).
 *
 * The Android panel and the Web `computer.css` token set are aligned by role (ink / secondary /
 * field / forest green / surface / alert); values here are the Android source of truth for the
 * Compose panel. Typography follows the T20 scale: title 24-26/600, section 17/600, body
 * 15-16/400-500, metric value 30-34/600 tabular.
 */
internal object PanelTokens {
    // Surfaces & text — deep ink green instead of near-black (ux.md suggestion 3).
    val ink = Color(0xFF18241D)
    val inkStrong = Color(0xFF0F1A13)
    val secondary = Color(0xFF55605A)
    val separator = Color(0xFFD4DBD5)
    val field = Color(0xFFEFF2EF)
    val fieldBorder = Color(0xFFC4CCC6)
    val surface = Color(0xFFFCFDFB)
    val surfaceTint = Color(0xFFF1F5F1)

    // Primary forest green (deep, not the old near-black/over-saturated family).
    val tint = Color(0xFF2F6B4F)
    val tintPressed = Color(0xFF235039)
    val tintHover = Color(0xFF3C7A5C)
    val onTint = Color(0xFFFFFFFF)

    // Non-primary buttons get a persistent faint pill and a clearly visible light-green hover
    // (review M4: the previous white-alpha hover was invisible on the light surface).
    val ghost = Color(0xFFEDF2EE)
    val ghostHover = Color(0xFFD9E6DC)
    val ghostPressed = Color(0xFFCBDCD0)

    // Alert / offline.
    val alert = Color(0xFF8A3B22)
    val alertSurface = Color(0xFFF8ECE6)
    val offlineDot = Color(0xFF8A938C)
    val warningDot = Color(0xFF9A7B2E)

    // Typography sizes (sp).
    const val TITLE_SIZE = 25
    const val TITLE_LINE = 32
    const val SECTION_SIZE = 17
    const val BODY_SIZE = 16
    const val BODY_LINE = 23
    const val LABEL_SIZE = 15
    const val BUTTON_SIZE = 17
    const val METRIC_VALUE_SIZE = 32
    const val METRIC_LABEL_SIZE = 16
    const val HISTORY_TIME_SIZE = 15
    const val HISTORY_VALUE_SIZE = 16
    const val HISTORY_ROW_MIN_HEIGHT_DP = 46

    /** WCAG relative luminance from an sRGB ARGB color (alpha ignored). */
    fun relativeLuminance(argb: Long): Double {
        val r = channel(argb, 16)
        val g = channel(argb, 8)
        val b = channel(argb, 0)
        fun linear(c: Double): Double =
            if (c <= 0.03928) c / 12.92 else Math.pow((c + 0.055) / 1.055, 2.4)
        return 0.2126 * linear(r) + 0.7152 * linear(g) + 0.0722 * linear(b)
    }

    /** Contrast ratio (1..21) between two opaque ARGB colors. */
    fun contrastRatio(foregroundArgb: Long, backgroundArgb: Long): Double {
        val l1 = relativeLuminance(foregroundArgb)
        val l2 = relativeLuminance(backgroundArgb)
        val lighter = max(l1, l2)
        val darker = min(l1, l2)
        return (lighter + 0.05) / (darker + 0.05)
    }

    private fun channel(argb: Long, shift: Int): Double =
        ((argb shr shift) and 0xFFL).toDouble() / 255.0
}

/**
 * Settings address line shows host:port (T20). Returns the raw value when it cannot be parsed so
 * the UI never crashes on a partially typed address.
 */
internal fun hostPortDisplay(baseUrl: String): String {
    val trimmed = baseUrl.trim()
    if (trimmed.isEmpty()) return ""
    return runCatching {
        val uri = URI(trimmed)
        val host = uri.host?.takeIf { it.isNotBlank() } ?: return@runCatching trimmed
        if (uri.port > 0) "$host:${uri.port}" else host
    }.getOrDefault(trimmed)
}

/**
 * Privacy-masked settings address (T21/DoD14): prefer the companion-reported system name, keep the
 * port for disambiguation; otherwise mask the host so screenshots never expose a LAN address.
 * Loopback is shown as-is because it is the documented tunnel endpoint, not a device identifier.
 */
internal fun maskedHostPort(baseUrl: String, systemName: String?): String {
    val trimmed = baseUrl.trim()
    if (trimmed.isEmpty()) return ""
    val uri = runCatching { URI(trimmed) }.getOrNull() ?: return "***"
    val portPart = if (uri.port > 0) ":${uri.port}" else ""
    val name = systemName?.trim().orEmpty()
    if (name.isNotBlank()) return "$name$portPart"
    val host = uri.host?.takeIf { it.isNotBlank() } ?: return "***$portPart"
    val maskedHost = when {
        host == "127.0.0.1" || host == "localhost" || host == "::1" -> host
        host.contains(':') -> "[***]" // IPv6
        host.matches(Regex("\\d+\\.\\d+\\.\\d+\\.\\d+")) -> {
            val octets = host.split('.')
            "${octets[0]}.${octets[1]}.*.*"
        }
        else -> "***" // DNS hostname
    }
    return "$maskedHost$portPart"
}
