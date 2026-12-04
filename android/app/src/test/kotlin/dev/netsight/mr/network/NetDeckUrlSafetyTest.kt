package dev.netsight.mr.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

/**
 * T25/M10 guard: the legacy media and WebSocket URL builders must never embed
 * the long-lived pairing token in the query string. Authentication travels via
 * the Authorization header (OkHttp) or, for header-less browser endpoints,
 * the future short-lived one-time ticket from bridge T13.
 */
class NetDeckUrlSafetyTest {

    private val client = NetDeckBridgeClient()
    private val secret = "tok-long-lived-secret"

    @Test
    fun mediaUrlNeverEmbedsTokenInQuery() {
        val url = client.buildAuthedMediaUrl("http://127.0.0.1:9477", "/stream/mac-studio.mjpeg", secret)
        assertEquals("http://127.0.0.1:9477/stream/mac-studio.mjpeg", url)
        assertFalse("URL must not contain a token query key: $url", url.contains("token"))
        assertFalse("URL must not leak the token: $url", url.contains(secret))
    }

    @Test
    fun mediaUrlWithExistingQueryKeepsQueryAndNeverAppendsToken() {
        val url = client.buildAuthedMediaUrl("http://127.0.0.1:9477/", "/stream/x.mjpeg?fps=15", secret)
        assertEquals("http://127.0.0.1:9477/stream/x.mjpeg?fps=15", url)
        assertFalse(url.contains(secret))
        assertFalse(url.contains("token="))
    }

    @Test
    fun absoluteHttpAndRtspUrlsAreReturnedUntouched() {
        assertEquals(
            "https://media.example.test/a.m3u8",
            client.buildAuthedMediaUrl("http://127.0.0.1:9477", "https://media.example.test/a.m3u8", secret),
        )
        assertEquals(
            "rtsp://192.0.2.10:554/stream1",
            client.buildAuthedMediaUrl("http://127.0.0.1:9477", "rtsp://192.0.2.10:554/stream1", secret),
        )
    }

    @Test
    fun missingLeadingSlashAndBlankTokenStillBuildPlainUrl() {
        assertEquals(
            "http://127.0.0.1:9477/stream/cam.mjpeg",
            client.buildAuthedMediaUrl("http://127.0.0.1:9477", "stream/cam.mjpeg", null),
        )
    }

    @Test
    fun wsUrlUsesWsSchemeAndHasNoTokenQuery() {
        assertEquals("ws://127.0.0.1:9477/ws/telemetry", client.buildWsUrl("http://127.0.0.1:9477/", "/ws/telemetry"))
        assertEquals("wss://bridge.example.test/ws/telemetry", client.buildWsUrl("https://bridge.example.test", "ws/telemetry"))
        val url = client.buildWsUrl("http://127.0.0.1:9477", "/ws/telemetry")
        assertFalse(url.contains("token"))
    }
}
