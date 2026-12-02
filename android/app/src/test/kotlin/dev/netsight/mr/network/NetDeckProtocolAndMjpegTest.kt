package dev.netsight.mr.network

import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NetDeckProtocolAndMjpegTest {

    @Test
    fun parsesCanonicalBridgeHealthAndPairClaim() {
        val healthJson = """
            {
              "status": "ok",
              "service": "netdeck-bridge",
              "version": "0.1.0",
              "mode": "demo",
              "pair_required": true,
              "demo_pair_code": "482910",
              "devices_count": 4,
              "ws_path": "/ws/telemetry"
            }
        """.trimIndent()
        val health = NetDeckProtocolParser.parseHealth(healthJson)
        assertTrue(health.ok)
        assertEquals("demo", health.mode)
        assertEquals("482910", health.demoPairCode)
        assertEquals(4, health.devicesCount)

        val pairJson = """
            {
              "token": "ns-session-demo-token",
              "expires_at": "2026-12-03T12:00:00Z",
              "scopes": ["telemetry:read", "stream:read", "actions:execute"],
              "session_id": "sess-001"
            }
        """.trimIndent()
        val pair = NetDeckProtocolParser.parsePairClaim(pairJson)
        assertEquals("ns-session-demo-token", pair.token)
        assertEquals(3, pair.scopes.size)
        assertEquals("sess-001", pair.sessionId)
    }

    @Test
    fun parsesCanonicalWebSocketTelemetryEnvelopeAnd428ConfirmResponse() {
        val wsFrame = """
            {
              "type": "telemetry",
              "seq": 42,
              "timestamp": "2026-12-03T04:00:00Z",
              "payload": {
                "mode": "demo",
                "host": {
                  "cpu_percent": 34.5,
                  "ram_percent": 61.2,
                  "gpu_percent": 22.0,
                  "thermal_c": 51.4,
                  "active_app": "Spatial Studio",
                  "active_track": "Neon Horizon",
                  "media_playing": true
                },
                "ram_budget": {
                  "available": 10.5,
                  "available_int": 10,
                  "max": 12,
                  "recharge_per_sec": 1.0
                },
                "devices": [
                  {
                    "id": "workstation-mac",
                    "name": "Workstation",
                    "kind": "workstation",
                    "status": "online",
                    "signal_strength": 97,
                    "latency_ms": 8,
                    "stream_url": "/stream/workstation-mac.mjpeg",
                    "metrics": {"cpu": "34%"},
                    "actions": [
                      {
                        "id": "isolate-node",
                        "label": "Isolate Node",
                        "tier": 3,
                        "ram_cost": 6,
                        "cooldown_sec": 8,
                        "requires_confirm": true
                      }
                    ]
                  }
                ]
              }
            }
        """.trimIndent()
        val snap = NetDeckProtocolParser.parseTelemetryFrame(wsFrame)
        assertEquals("telemetry", snap.type)
        assertEquals(42L, snap.seq)
        assertEquals(34.5f, snap.host.cpuPercent, 0.01f)
        assertEquals(10, snap.ramBudget.availableInt)
        assertEquals(1, snap.devices.size)
        assertEquals("workstation-mac", snap.devices[0].id)
        assertTrue(snap.devices[0].actions[0].requiresConfirm)

        val confirmRequiredBody = """
            {
              "ok": false,
              "error_code": "confirmation_required",
              "confirm_token": "tok-tier3-991",
              "message": "Hold to confirm destructive system signal"
            }
        """.trimIndent()
        val exec428 = NetDeckProtocolParser.parseActionExecute(confirmRequiredBody, statusCode = 428)
        assertFalse(exec428.ok)
        assertEquals(428, exec428.statusCode)
        assertEquals("confirmation_required", exec428.errorCode)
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
