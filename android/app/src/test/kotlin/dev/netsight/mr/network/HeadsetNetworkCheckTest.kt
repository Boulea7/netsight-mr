package dev.netsight.mr.network

import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody
import okhttp3.ResponseBody.Companion.toResponseBody
import okio.Buffer
import okio.BufferedSource
import org.junit.Assert.*
import org.junit.Test

class HeadsetNetworkCheckTest {
    private val wifi = AppPath(AppTransport.Wifi, 1, 1200)
    private val vpn = AppPath(AppTransport.Vpn, 2)

    private fun client(reply: (Request) -> Response) = PublicNetworkProbe(
        client = OkHttpClient.Builder().addInterceptor { reply(it.request()) }.build(),
    )

    private fun Request.reply(code: Int, body: ResponseBody, range: String? = null): Response =
        Response.Builder().request(this).protocol(Protocol.HTTP_1_1).code(code).message("test").body(body)
            .apply { if (range != null) header("Content-Range", range) }.build()

    @Test fun resolvesSeparatelyAndReadsTwoDistinctPublicServicesWithoutIdentity() = runBlocking {
        val hosts = mutableListOf<String>()
        val probe = client { request ->
            hosts += request.url.host
            assertTrue(request.url.isHttps)
            assertNull(request.header("Cookie"))
            assertNull(request.header("Authorization"))
            assertNull(request.url.query)
            assertEquals("identity", request.header("Accept-Encoding"))
            if (hosts.size == 1) {
                assertNull(request.header("Range"))
                request.reply(200, """{"message":"pong"}""".toResponseBody())
            } else {
                assertEquals("bytes=0-1048575", request.header("Range"))
                request.reply(206, ByteArray(SampleSize).toResponseBody(), "bytes 0-1048575/329016536")
            }
        }
        val reports = mutableListOf<HeadsetCheckResult>()
        runHeadsetCheck({ wifi }, { NetworkReading(12, CheckIssue.Dns) }, probe, reports::add)
        assertEquals(listOf("appstore-cn.picoxr.com", "lf-streaming-archives.picoxr.com"), hosts)
        assertEquals(4, reports.size)
        assertEquals(CheckIssue.Dns, reports.last().dns?.issue)
        assertNull(reports.last().store?.issue)
        assertEquals(SampleSize, reports.last().download?.bytes)
        assertEquals(8.388608, NetworkReading(1000, bytes = SampleSize).megabitsPerSecond!!, 0.000001)
        assertNull(NetworkReading(1000, CheckIssue.Incomplete, bytes = 32768).megabitsPerSecond)
    }

    @Test fun rejectsIgnoredOrIncorrectRangesBeforeTouchingTheBody() = runBlocking {
        for ((status, range) in listOf(200 to null, 206 to null, 206 to "bytes 1-1048576/329016536")) {
            val untouched = object : ResponseBody() {
                override fun contentType() = null
                override fun contentLength() = -1L
                override fun source(): BufferedSource = error("Unexpected body read")
                override fun close() = Unit
            }
            val reading = client { it.reply(status, untouched, range) }.download()
            assertEquals(CheckIssue.Range, reading.issue)
            assertNull(reading.megabitsPerSecond)
        }
    }

    @Test fun acceptsOnlyTheStorePongAndAnEntireDownload() = runBlocking {
        val invalid = client { it.reply(200, "<html>login required</html>".toResponseBody()) }.store()
        assertEquals(CheckIssue.UnexpectedReply, invalid.issue)
        val limited = client { it.reply(429, "".toResponseBody()) }.store()
        assertEquals(429, limited.status)
        assertEquals(CheckIssue.Http, limited.issue)
        val truncated = object : ResponseBody() {
            val data = Buffer().write(ByteArray(75))
            override fun contentType() = null
            override fun contentLength() = -1L
            override fun source(): BufferedSource = data
        }
        val reading = client { it.reply(206, truncated, "bytes 0-1048575/329016536") }.download()
        assertEquals(CheckIssue.Incomplete, reading.issue)
        assertNull(reading.megabitsPerSecond)
    }

    @Test fun doesNotMixResultsAcrossAChangeOfDefaultNetworkOrProxy() = runBlocking {
        for (changed in listOf(vpn, wifi.copy(systemProxy = true), wifi.copy(networkHandle = 7))) {
            val paths = listOf(wifi, wifi, changed).iterator()
            var requests = 0
            val probe = client { requests++; it.reply(200, """{"message":"pong"}""".toResponseBody()) }
            val out = mutableListOf<HeadsetCheckResult>()
            runHeadsetCheck(paths::next, { NetworkReading(1) }, probe, out::add)
            assertEquals(1, requests)
            assertEquals(HeadsetCheckResult(changed, networkChanged = true), out.last())
        }
    }

    @Test fun offlineDoesNotOpenASocketOrStartDns() = runBlocking {
        val offline = AppPath(AppTransport.Offline)
        val out = mutableListOf<HeadsetCheckResult>()
        runHeadsetCheck({ offline }, { error("Unexpected DNS") }, client { error("Unexpected HTTP") }, out::add)
        assertEquals(listOf(HeadsetCheckResult(offline)), out)
    }

    @Test fun missingDefaultRoutePreservesAssociatedRadioAndSkipsEveryNetworkRequest() = runBlocking {
        val link = WifiLinkReading(1, LinkBand.Ghz5, 36, LinkState.Active, 864, 720, true)
        for (transport in listOf(AppTransport.Offline, AppTransport.Unknown)) {
            val path = AppPath(transport, wifiRxMbps = 432, mlo = WifiMloReadings(true, listOf(link)),
                wifiObservation = WifiObservation.Associated, wifiSource = WifiSource.WifiManager)
            val reports = mutableListOf<HeadsetCheckResult>()
            runHeadsetCheck({ path }, { error("No default route for DNS") }, client { error("No default route for HTTP") }, reports::add)
            val result = reports.single()
            assertFalse(result.path.canProbeDefaultRoute)
            assertEquals(listOf(link), result.path.mlo?.links)
            assertEquals(432, result.path.wifiRxMbps)
            assertNull(result.dns)
            assertNull(result.store)
            assertNull(result.download)
        }
    }

    @Test fun aCancelledRunCannotPublishALateSpeedOrStartADownload() = runBlocking {
        val entered = CompletableDeferred<Unit>()
        val release = CountDownLatch(1)
        var requests = 0
        val probe = client {
            requests++
            entered.complete(Unit)
            check(release.await(4, TimeUnit.SECONDS))
            it.reply(200, """{"message":"pong"}""".toResponseBody())
        }
        val out = mutableListOf<HeadsetCheckResult>()
        val job = launch { runHeadsetCheck({ wifi }, { NetworkReading(1) }, probe, out::add) }
        entered.await()
        job.cancel()
        release.countDown()
        job.join()
        assertEquals(1, requests)
        assertNull(out.last().store)
        assertNull(out.last().download)
    }
}
