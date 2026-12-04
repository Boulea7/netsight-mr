package dev.netsight.mr.network

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.launch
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

    @Test fun cancelledReadDoesNotReportALateAuthorizationErrorToThePanel() = runBlocking {
        val started = CompletableDeferred<Unit>()
        val release = CountDownLatch(1)
        val observed = CompletableDeferred<Throwable?>()
        val reader = monitor {
            started.complete(Unit)
            check(release.await(5, TimeUnit.SECONDS))
            401 to "{}"
        }.reader(session)
        val first = launch {
            observed.complete(runCatching { reader.read() }.exceptionOrNull())
        }
        started.await()
        first.cancel()
        release.countDown()
        first.join()
        assertTrue(observed.await() is CancellationException)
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
        val host = monitor.reader(session).read()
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
        val legacySession = legacy.reader(session)
        repeat(2) { legacySession.read() }
        assertEquals(listOf("/api/v1/host", "/api/v1/devices", "/api/v1/devices"), requested)
        requested.clear()
        val rejected = monitor { req -> requested += req.url.encodedPath; 401 to "{}" }
        assertEquals(401, (runCatching { rejected.reader(session).read() }.exceptionOrNull() as HostHttpException).status)
        assertEquals(listOf("/api/v1/host"), requested)
    }

    @Test fun newPairingAtTheSameAddressProbesHostBeforeUsingItsNewGrant() = runBlocking {
        val calls = mutableListOf<String>()
        val monitor = monitor { request ->
            calls += request.url.encodedPath
            when (request.url.encodedPath) {
                "/api/v1/pair/claim" -> 200 to """{"token":"new-test-session","scopes":["host:read"]}"""
                "/api/v1/host" -> if (request.header("Authorization") == "Bearer new-test-session") 200 to liveHost else 404 to "{}"
                "/api/v1/devices" -> 200 to liveHost
                else -> error("Unexpected endpoint")
            }
        }
        monitor.reader(session).read()
        val pairedAgain = monitor.pair(origin, "123456")
        monitor.reader(pairedAgain).read()
        assertEquals(listOf("/api/v1/host", "/api/v1/devices", "/api/v1/pair/claim", "/api/v1/host"), calls)
    }

    @Test fun cachedLegacyRouteCanBeReplacedWithoutDiscardingAWorkingGrant() = runBlocking {
        var upgraded = false
        val calls = mutableListOf<String>()
        val monitor = monitor { request ->
            calls += request.url.encodedPath
            if (request.url.encodedPath == "/api/v1/host") {
                if (upgraded) 200 to liveHost else 404 to "{}"
            } else {
                if (upgraded) 403 to "{}" else 200 to liveHost
            }
        }
        val reader = monitor.reader(session)
        reader.read()
        upgraded = true
        repeat(2) { reader.read() }
        assertEquals(listOf("/api/v1/host", "/api/v1/devices", "/api/v1/devices", "/api/v1/host", "/api/v1/host"), calls)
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

    @Test fun pairRejectsScopesThatOmitHostReadInsteadOfStoringTheToken() = runBlocking {
        val monitor = monitor { request ->
            assertEquals("/api/v1/pair/claim", request.url.encodedPath)
            200 to """{"token":"wide-token","scopes":["telemetry:read","stream:read"],"session_id":"s"}"""
        }
        val failure = runCatching { monitor.pair(origin, "123456") }.exceptionOrNull()
        assertTrue(failure is PairScopeRejectedException)
        assertEquals(listOf("telemetry:read", "stream:read"), (failure as PairScopeRejectedException).grantedScopes)
    }

    @Test fun pairWithoutScopesIsAcceptedAsLegacyWideGrantAndMarked() = runBlocking {
        val monitor = monitor {
            200 to """{"token":"legacy-token","session_id":"legacy-session","expires_at":""}"""
        }
        val paired = monitor.pair(origin, "123456")
        assertEquals("legacy-token", paired.token)
        assertEquals("legacy-session", paired.sessionId)
        assertTrue(paired.scopes.isEmpty())
    }

    @Test fun pairCarriesTheGrantedHostReadScopesIntoTheStoredSession() = runBlocking {
        val monitor = monitor {
            200 to """{"token":"scoped-token","scopes":["host:read"],"session_id":"s2"}"""
        }
        val paired = monitor.pair(origin, "123456")
        assertEquals(listOf("host:read"), paired.scopes)
    }

    @Test fun revokePostsTheBearerTokenToTheRevokeRouteAndReportsSuccess() = runBlocking {
        val seen = mutableListOf<Triple<String, String, String>>()
        val monitor = monitor { request ->
            seen += Triple(request.method, request.url.encodedPath, request.header("Authorization").orEmpty())
            200 to """{"ok":true}"""
        }
        assertTrue(monitor.revokePairing(session))
        assertEquals(listOf(Triple("POST", "/api/v1/pair/revoke", "Bearer test-session")), seen)
    }

    @Test fun revokeReturnsFalseOnHttpErrorAndTransportFailureWithoutThrowing() = runBlocking {
        val rejected = monitor { 401 to """{"ok":false,"error":"unauthorized"}""" }
        assertFalse(rejected.revokePairing(session))

        val broken = monitor { throw java.io.IOException("connection refused") }
        assertFalse(broken.revokePairing(session))

        val badOrigin = session.copy(baseUrl = "http://desktop.example")
        assertFalse(monitor { 200 to "{}" }.revokePairing(badOrigin))
    }

    @Test fun insufficientScopeErrorCodeIsParsedAndSurfacedOnRead() = runBlocking {
        val monitor = monitor { request ->
            if (request.url.encodedPath == "/api/v1/host") {
                403 to """{"ok":false,"error":"insufficient_scope","message":"lacks host:read"}"""
            } else {
                200 to liveHost
            }
        }
        val error = runCatching { monitor.reader(session).read() }.exceptionOrNull()
        assertTrue(error is HostHttpException)
        assertEquals(403, (error as HostHttpException).status)
        assertEquals("insufficient_scope", error.errorCode)
        assertEquals("insufficient_scope", HostMonitor.parseErrorCode("""{"error":"insufficient_scope"}"""))
        assertNull(HostMonitor.parseErrorCode("not json"))
        assertNull(HostMonitor.parseErrorCode("""{"message":"boom"}"""))
    }

    @Test fun originSchemeTableInfersHttpForLoopbackAndHttpsForRemote() {
        // Bare loopback tokens get cleartext http (the reverse-tunnel channel).
        assertEquals("http://127.0.0.1:9477", computerOrigin("127.0.0.1:9477"))
        assertEquals("http://localhost:9477", computerOrigin("localhost:9477"))
        assertEquals("http://[::1]:9477", computerOrigin("[::1]:9477"))
        assertEquals("http://127.0.0.1", computerOrigin("127.0.0.1"))
        // Bare remote hosts get https.
        assertEquals("https://desktop.example:9477", computerOrigin("desktop.example:9477"))
        assertEquals("https://198.51.100.20:9477", computerOrigin("198.51.100.20:9477"))
        assertEquals("https://desktop.example", computerOrigin("desktop.example/"))
        // Explicit schemes are honored.
        assertEquals("http://127.0.0.1:9477", computerOrigin("http://127.0.0.1:9477/"))
        assertEquals("https://desktop.example", computerOrigin("https://desktop.example"))
        // Explicit cleartext to a non-loopback host stays rejected (LAN plaintext product decision).
        assertNull(computerOrigin("http://198.51.100.20:9477"))
        assertNull(computerOrigin("http://desktop.example"))
        // Empty input.
        assertNull(computerOrigin("   "))
        // Scheme inference helper itself.
        assertEquals("http", inferredScheme("127.0.0.1:9477"))
        assertEquals("http", inferredScheme("[::1]:9477"))
        assertEquals("https", inferredScheme("desktop.example:9477"))
    }

    @Test fun channelProbeReportsReachableHealthAndClassifiesFailures() = runBlocking {
        val ok = monitor { request ->
            assertEquals("/api/v1/health", request.url.encodedPath)
            200 to """{"status":"ok","version":"0.3.0"}"""
        }
        assertEquals(ChannelProbeResult.Reachable, ok.probeChannel("http://127.0.0.1:9477"))

        val refused = monitor { throw java.io.IOException("connect failed") }
        val result = refused.probeChannel("http://127.0.0.1:9477")
        assertTrue(result is ChannelProbeResult.Unreachable)
        assertEquals(ChannelFailure.Connect, (result as ChannelProbeResult.Unreachable).reason)

        val httpError = monitor { 503 to "{}" }
        assertEquals(
            ChannelProbeResult.Unreachable(ChannelFailure.Http),
            httpError.probeChannel("http://127.0.0.1:9477"),
        )

        val badOrigin = monitor { 200 to "{}" }
        assertEquals(
            ChannelProbeResult.Unreachable(ChannelFailure.InvalidOrigin),
            badOrigin.probeChannel("http://198.51.100.20:9477"),
        )

        assertEquals(ChannelFailure.Dns, classifyChannelFailure(java.net.UnknownHostException("x")))
        assertEquals(ChannelFailure.Tls, classifyChannelFailure(javax.net.ssl.SSLException("x")))
        assertEquals(ChannelFailure.Timeout, classifyChannelFailure(java.net.SocketTimeoutException("x")))
        assertEquals(ChannelFailure.Connect, classifyChannelFailure(java.io.IOException("reset")))
    }
}
