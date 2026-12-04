package dev.netsight.mr.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PanelTokensTest {

    // ARGB hex literals must stay in sync with PanelTokens color values.
    private val ink = 0xFF18241DL
    private val secondary = 0xFF55605AL
    private val surface = 0xFFFCFDFBL
    private val tint = 0xFF2F6B4FL
    private val ghost = 0xFFEDF2EEL
    private val ghostHover = 0xFFD9E6DCL
    private val alert = 0xFF8A3B22L
    private val alertSurface = 0xFFF8ECE6L
    private val white = 0xFFFFFFFFL

    @Test fun keyTextPairsMeetReadableContrast() {
        // Body/title text on the panel surface: well above WCAG AA 4.5.
        assertTrue("ink/surface=${PanelTokens.contrastRatio(ink, surface)}",
            PanelTokens.contrastRatio(ink, surface) >= 4.5)
        assertTrue("secondary/surface=${PanelTokens.contrastRatio(secondary, surface)}",
            PanelTokens.contrastRatio(secondary, surface) >= 4.5)
        // White label on the primary forest-green CTA.
        assertTrue("white/tint=${PanelTokens.contrastRatio(white, tint)}",
            PanelTokens.contrastRatio(white, tint) >= 4.5)
        // Ink labels on the persistent ghost pill and the visible hover fill (M4 fix).
        assertTrue("ink/ghost=${PanelTokens.contrastRatio(ink, ghost)}",
            PanelTokens.contrastRatio(ink, ghost) >= 4.5)
        assertTrue("ink/ghostHover=${PanelTokens.contrastRatio(ink, ghostHover)}",
            PanelTokens.contrastRatio(ink, ghostHover) >= 4.5)
        // Alert text on its soft alert surface.
        assertTrue("alert/alertSurface=${PanelTokens.contrastRatio(alert, alertSurface)}",
            PanelTokens.contrastRatio(alert, alertSurface) >= 4.5)
    }

    @Test fun contrastRatioIsSymmetricAndBounded() {
        val a = PanelTokens.contrastRatio(ink, surface)
        val b = PanelTokens.contrastRatio(surface, ink)
        assertEquals(a, b, 1e-9)
        assertTrue(a in 1.0..21.0)
    }

    @Test fun historyRowTokenSitsInThe44To48DpDensityBand() {
        assertTrue(PanelTokens.HISTORY_ROW_MIN_HEIGHT_DP in 44..48)
        assertTrue(PanelTokens.TITLE_SIZE in 22..26)
        assertEquals(17, PanelTokens.SECTION_SIZE)
        assertTrue(PanelTokens.METRIC_VALUE_SIZE in 30..34)
    }

    @Test fun hostPortDisplayKeepsPortAndHidesScheme() {
        assertEquals("127.0.0.1:9477", hostPortDisplay("http://127.0.0.1:9477"))
        assertEquals("localhost:9477", hostPortDisplay("http://localhost:9477/"))
        assertEquals("desktop.example", hostPortDisplay("https://desktop.example"))
        assertEquals("198.51.100.20:9477", hostPortDisplay("http://198.51.100.20:9477"))
        assertEquals("", hostPortDisplay("   "))
        // Unparseable input is returned verbatim rather than throwing.
        assertEquals("not a url", hostPortDisplay("not a url"))
    }

    @Test fun maskedHostPortPrefersSystemNameAndMasksLanAddresses() {
        // Reported computer name wins; port retained for disambiguation.
        assertEquals("StudioMac:9477", maskedHostPort("http://198.51.100.20:9477", "StudioMac"))
        assertEquals("StudioMac", maskedHostPort("https://studio.example", "StudioMac"))
        // Loopback tunnel endpoint is shown as-is (documented, not device-identifying).
        assertEquals("127.0.0.1:9477", maskedHostPort("http://127.0.0.1:9477", null))
        assertEquals("localhost:9477", maskedHostPort("http://localhost:9477", ""))
        // Documentation-range IPv4 (RFC5737) keeps the first two octets only.
        assertEquals("198.51.*.*:9477", maskedHostPort("http://198.51.100.20:9477", null))
        assertEquals("203.0.*.*", maskedHostPort("http://203.0.113.12", null))
        // DNS hostnames and IPv6 are fully masked.
        assertEquals("***:9477", maskedHostPort("http://desktop.example:9477", null))
        assertEquals("[***]:9477", maskedHostPort("http://[2001:db8::1]:9477", null))
        // Bad input never throws.
        assertEquals("***", maskedHostPort("not a url", null))
        assertEquals("", maskedHostPort("  ", null))
    }
}
