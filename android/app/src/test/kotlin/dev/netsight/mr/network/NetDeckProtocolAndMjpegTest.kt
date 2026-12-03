package dev.netsight.mr.network

import dev.netsight.mr.model.OnboardingStatus
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NetDeckProtocolAndMjpegTest {

    @Test
    fun parsesV2LiveHealthAutoPairAndDiscoveryScan() {
        val healthJson = """
            {
              "status": "ok",
              "ok": true,
              "service": "netdeck-bridge",
              "version": "0.2.0",
              "mode": "live",
              "pair_required": true,
              "auto_pair_available": true,
              "hostname": "StudioMac",
              "devices_count": 3,
              "live_ready_count": 2,
              "pairing_required_count": 1,
              "ws_path": "/ws/telemetry",
              "discovery_path": "/api/v1/discovery/scan"
            }
        """.trimIndent()
        val health = NetDeckProtocolParser.parseHealth(healthJson)
        assertTrue(health.ok)
        assertEquals("live", health.mode)
        assertTrue(health.autoPairAvailable)
        assertEquals("StudioMac", health.hostName)
        assertEquals(3, health.devicesCount)
        assertEquals(2, health.liveReadyCount)

        val pairJson = """
            {
              "token": "ns-live-session-token",
              "expires_at": "2026-12-04T12:00:00Z",
              "scopes": ["telemetry:read", "stream:read", "actions:execute", "config:write"],
              "session_id": "sess-v2-01",
              "auto_paired": true
            }
        """.trimIndent()
        val pair = NetDeckProtocolParser.parsePairClaim(pairJson)
        assertEquals("ns-live-session-token", pair.token)
        assertTrue(pair.autoPaired)
        assertEquals(4, pair.scopes.size)

        val scanJson = """
            {
              "ok": true,
              "scanned_at": "2026-12-03T12:00:00Z",
              "duration_ms": 1820,
              "counts": {"total": 2, "live_ready": 1, "pairing_required": 1, "configured": 0},
              "devices": [
                {
                  "id": "airplay-livingroom",
                  "name": "客厅",
                  "kind": "media",
                  "onboarding_status": "LIVE_READY",
                  "protocol": "airplay",
                  "ip": "192.0.2.33",
                  "port": 7000,
                  "has_video": false
                },
                {
                  "id": "onvif-front-door",
                  "name": "Front Door CCTV",
                  "kind": "camera",
                  "onboarding_status": "PAIRING_REQUIRED",
                  "pairing_hint": "Provide ONVIF username & password in Stage 2",
                  "protocol": "onvif",
                  "ip": "192.0.2.80",
                  "port": 554,
                  "rtsp_url": "rtsp://192.0.2.80:554/stream1",
                  "has_video": true
                }
              ]
            }
        """.trimIndent()
        val scan = NetDeckProtocolParser.parseDiscoveryScan(scanJson)
        assertEquals(2, scan.devices.size)
        assertEquals(1, scan.liveReadyCount)
        assertEquals(1, scan.pairingRequiredCount)
        assertEquals(OnboardingStatus.LIVE_READY, scan.devices[0].onboardingStatus)
        assertEquals(OnboardingStatus.PAIRING_REQUIRED, scan.devices[1].onboardingStatus)
        assertEquals("rtsp://192.0.2.80:554/stream1", scan.devices[1].rtspUrl)
    }

    @Test
    fun parsesV2WebSocketTelemetryHubsAnchorsAnd428ConfirmResponse() {
        val wsFrame = """
            {
              "type": "telemetry",
              "seq": 42,
              "timestamp": "2026-12-03T12:15:00Z",
              "payload": {
                "mode": "live",
                "host": {
                  "hostname": "StudioMac",
                  "cpu_percent": 28.4,
                  "ram_percent": 54.0,
                  "gpu_available": false,
                  "thermal_available": false,
                  "active_app": "Xcode"
                },
                "ram_budget": {
                  "available": 10.5,
                  "available_int": 10,
                  "max": 12,
                  "recharge_per_sec": 1.0
                },
                "devices": [
                  {
                    "id": "local-mac",
                    "name": "StudioMac",
                    "kind": "workstation",
                    "onboarding_status": "LIVE_READY",
                    "protocol": "macos",
                    "ip": "127.0.0.1",
                    "has_video": true,
                    "stream_url": "/stream/local-mac.mjpeg",
                    "actions": [
                      {
                        "id": "lock-screen",
                        "label": "Lock Screen",
                        "tier": 3,
                        "ram_cost": 6,
                        "cooldown_sec": 8,
                        "requires_confirm": true,
                        "hold_ms": 1500
                      }
                    ]
                  }
                ]
              }
            }
        """.trimIndent()
        val snap = NetDeckProtocolParser.parseTelemetryFrame(wsFrame)
        assertEquals("telemetry", snap.type)
        assertTrue(snap.host.hasLiveTelemetry)
        assertNull(snap.host.gpuPercent)
        assertNull(snap.host.thermalC)
        assertEquals(1500L, snap.devices[0].actions[0].effectiveHoldMs)
        assertTrue(snap.devices[0].actions[0].requiresConfirm)

        val hubsJson = """
            {
              "home_assistant": {"configured": true, "connected": true, "url": "http://ha.local:8123", "entity_count": 18},
              "matter": {"configured": true, "connected": false, "ws_url": "ws://127.0.0.1:5580/ws", "node_count": 0},
              "miio_devices": [{}],
              "onvif_cameras": [{}, {}],
              "smart_tvs": [{}]
            }
        """.trimIndent()
        val hubs = NetDeckProtocolParser.parseHubsSummary(hubsJson)
        assertTrue(hubs.homeAssistantConnected)
        assertEquals(18, hubs.homeAssistantEntities)
        assertEquals(1, hubs.miioCount)
        assertEquals(2, hubs.onvifCount)
        assertEquals(1, hubs.smartTvCount)

        val confirmRequiredBody = """
            {
              "ok": false,
              "error_code": "confirmation_required",
              "confirm_token": "tok-tier3-991",
              "hold_ms": 1500,
              "message": "Hold 1.5s to breach destructive system action"
            }
        """.trimIndent()
        val exec428 = NetDeckProtocolParser.parseActionExecute(confirmRequiredBody, statusCode = 428)
        assertFalse(exec428.ok)
        assertEquals(428, exec428.statusCode)
        assertEquals("confirmation_required", exec428.errorCode)
        assertEquals(1500L, exec428.holdMs)
        assertEquals("tok-tier3-991", exec428.confirmToken)
    }

    @Test
    fun mjpegDecoderExtractsMultipleMultipartFramesWithDynamicBoundary() {
        assertEquals(
            "netsightframe",
            MjpegFrameDecoder.parseBoundaryFromContentType("multipart/x-mixed-replace; boundary=netsightframe"),
        )
        assertEquals(
            "frame",
            MjpegFrameDecoder.parseBoundaryFromContentType("multipart/x-mixed-replace; boundary=\"--frame\""),
        )

        val jpeg1 = byteArrayOf(0xFF.toByte(), 0xD8.toByte(), 0x11, 0x22, 0x33, 0xFF.toByte(), 0xD9.toByte())
        val jpeg2 = byteArrayOf(0xFF.toByte(), 0xD8.toByte(), 0x44, 0x55, 0x66, 0x77, 0xFF.toByte(), 0xD9.toByte())

        val streamBytes = ByteArrayOutputStream().apply {
            write("--netsightframe\r\nContent-Type: image/jpeg\r\nContent-Length: ${jpeg1.size}\r\n\r\n".toByteArray())
            write(jpeg1)
            write("\r\n--netsightframe\r\nContent-Type: image/jpeg\r\n\r\n".toByteArray())
            write(jpeg2)
            write("\r\n--netsightframe--\r\n".toByteArray())
        }.toByteArray()

        val decoded = mutableListOf<ByteArray>()
        MjpegFrameDecoder.readFrames(
            inputStream = ByteArrayInputStream(streamBytes),
            contentType = "multipart/x-mixed-replace; boundary=netsightframe",
        ) { frame ->
            decoded.add(frame)
        }

        assertEquals(2, decoded.size)
        assertArrayEquals(jpeg1, decoded[0])
        assertArrayEquals(jpeg2, decoded[1])
        assertNotNull(decoded.firstOrNull())
    }
}
