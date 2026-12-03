package dev.netsight.mr.network

import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.*
import org.junit.Test

class HostMonitorTest {
    private val origin = "https://desktop.example"
    private val session = StoredBridgeSession(origin, "test-session")
    private val liveHost = """{"host":{"hostname":"test computer","cpu_percent":0,"ram_percent":32}}"""

    private fun monitor(handler: (Request) -> Pair<Int, String>): HostMonitor {
        val client = OkHttpClient.Builder().addInterceptor { chain ->
            val (status, body) = handler(chain.request())
            Response.Builder().request(chain.request()).protocol(Protocol.HTTP_1_1).code(status)
                .message("fixture").body(body.toResponseBody("application/json".toMediaType())).build()
        }.build()
        return HostMonitor(client)
    }

    @Test fun storedOriginCannotContainCredentialsPathsOrInsecureRemoteAddresses() {
        assertEquals(origin, computerOrigin("desktop.example/"))
        assertEquals("http://127.0.0.1:9477", computerOrigin("http://127.0.0.1:9477/"))
        listOf("http://desktop.example", "https://u:p@desktop.example", "$origin/path",
            "$origin?token=x", "$origin/#foo", "file:///tmp/desktop").forEach { assertNull(computerOrigin(it)) }
    }

    @Test fun readsOnlyThePairedHostAndPreservesMissingSensorValues() = runBlocking {
        val requested = mutableListOf<String>()
        val monitor = monitor { req ->
            assertEquals("Bearer test-session", req.header("Authorization"))
            requested += req.url.encodedPath
            200 to liveHost
        }
        val host = monitor.read(session)
        assertEquals(listOf("/api/v1/host"), requested)
        assertEquals(0f, host.cpu!!, 0f)
        assertNull(host.gpu)
        assertNull(host.memoryUsed)
    }

    @Test fun compatibilityFallbackOnlyOnNotFoundAndNeverOnRejectedAuthentication() = runBlocking {
        val requested = mutableListOf<String>()
        val legacy = monitor { req ->
            requested += req.url.encodedPath
            if (req.url.encodedPath == "/api/v1/host") 404 to "{}" else 200 to liveHost
        }
        repeat(2) { legacy.read(session) }
        assertEquals(listOf("/api/v1/host", "/api/v1/devices", "/api/v1/devices"), requested)
        requested.clear()
        val rejected = monitor { req -> requested += req.url.encodedPath; 401 to "{}" }
        assertEquals(401, (runCatching { rejected.read(session) }.exceptionOrNull() as HostHttpException).status)
        assertEquals(listOf("/api/v1/host"), requested)
    }

    @Test fun absentHostIsAnErrorInsteadOfAZeroValuedComputer() {
        assertTrue(runCatching { ComputerReadings.parse("""{"devices":[]}""") }.isFailure)
    }

    @Test fun remotePairingRequiresTheCodeAndRequestsReadOnlyAccess() = runBlocking {
        var requestCount = 0
        val monitor = monitor { request ->
            requestCount++
            assertEquals("/api/v1/pair/claim", request.url.encodedPath)
            val body = okio.Buffer().also { request.body!!.writeTo(it) }.readUtf8()
            assertTrue(body.contains(""""host_only":true"""))
            200 to """{"token":"test-session","scopes":["host:read"]}"""
        }
        assertTrue(runCatching { monitor.pair(origin, null) }.isFailure)
        val paired = monitor.pair(origin, "123456")
        assertEquals(origin, paired.baseUrl)
        assertEquals(1, requestCount)
    }
}
