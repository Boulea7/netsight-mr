package dev.netsight.mr.ui.theme

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import dev.netsight.mr.model.NetSightThemeMode

/**
 * Spatial ergonomics & Cloud Crystal geometry tokens compliant with PICO OS 6 + visionOS guidelines:
 * - >= 60dp hit targets
 * - >= 16dp action gaps
 * - >= 24dp destructive action separation gap
 * - >= 17sp body / >= 14sp metadata Medium+ typography
 * - Concentric corner radii (outer 24dp / inner 16dp / pill 28dp)
 */
object SpatialTokens {
    val MinHitTarget = 60.dp
    val MinGap = 16.dp
    val DestructiveGap = 24.dp
    val OuterRadius = 24.dp
    val InnerRadius = 16.dp
    val PillRadius = 28.dp
    val RailWidth = 92.dp
    val BodyText = 17.sp
    val TitleText = 21.sp
    val MetaText = 14.sp
}

@Immutable
data class NetSightPalette(
    val mode: NetSightThemeMode,
    val glassWindowBg: Color,
    val glassCardBg: Color,
    val glassCardElevated: Color,
    val glassBorder: Color,
    val primaryAccent: Color,
    val secondaryAccent: Color,
    val dangerAccent: Color,
    val successAccent: Color,
    val textPrimary: Color,
    val textSecondary: Color,
    val textOnAccent: Color,
    val viewportBg: Color,
    val viewportGrid: Color,
    val feedSurface: Color,
)

fun paletteFor(mode: NetSightThemeMode): NetSightPalette = when (mode) {
    NetSightThemeMode.CYBER_OPTICS -> NetSightPalette(
        mode = mode,
        glassWindowBg = Color(0xBA09101C),
        glassCardBg = Color(0xCC0E1828),
        glassCardElevated = Color(0xDD142238),
        glassBorder = Color(0x5222E5FF),
        primaryAccent = Color(0xFF22E5FF),     // Tactical Cyan
        secondaryAccent = Color(0xFFFFB300),   // High-contrast Cyber Amber
        dangerAccent = Color(0xFFFF5252),
        successAccent = Color(0xFF34D399),
        textPrimary = Color(0xFFF3F8FF),
        textSecondary = Color(0xFFB3C7DC),
        textOnAccent = Color(0xFF07111E),
        viewportBg = Color(0x99060C16),
        viewportGrid = Color(0x2822E5FF),
        feedSurface = Color(0xCC060D18),
    )

    NetSightThemeMode.CTOS_MINIMAL -> NetSightPalette(
        mode = mode,
        glassWindowBg = Color(0xCCEAF1FA),
        glassCardBg = Color(0xDDF4F8FE),
        glassCardElevated = Color(0xEBFAFCFF),
        glassBorder = Color(0x4D1A6BFF),
        primaryAccent = Color(0xFF1A6BFF),     // ctOS Signal Blue
        secondaryAccent = Color(0xFF0097C7),   // Clean Optical Cyan
        dangerAccent = Color(0xFFD92D20),
        successAccent = Color(0xFF0E9F6E),
        textPrimary = Color(0xFF0C1829),
        textSecondary = Color(0xFF425874),
        textOnAccent = Color(0xFFF8FBFF),
        viewportBg = Color(0xB8DCE7F5),
        viewportGrid = Color(0x2E1A6BFF),
        feedSurface = Color(0xD90E1B2E),
    )
}
