package dev.netsight.mr.network

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.net.wifi.WifiManager
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.DiscoveredBridge
import dev.netsight.mr.model.OnboardingStatus
import java.util.Locale
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.coroutines.resume

sealed class LanRadarEvent {
    data class BridgeFound(val bridge: DiscoveredBridge) : LanRadarEvent()
    data class DeviceFound(val device: DeviceNode) : LanRadarEvent()
    data class DeviceLost(val deviceId: String) : LanRadarEvent()
}

/**
 * Pure JVM helper classifying real mDNS/DNS-SD records into truthful Cyber Optics DeviceNodes
 * without fabricating telemetry or fake capabilities.
 */
object LanServiceClassifier {
    val MONITORED_SERVICE_TYPES: List<String> = listOf(
        "_netsight._tcp.",
        "_home-assistant._tcp.",
        "_matter._tcp.",
        "_airplay._tcp.",
        "_googlecast._tcp.",
        "_rtsp._tcp.",
        "_ssh._tcp.",
        "_adb-tls-connect._tcp.",
        "_gazedrop._tcp.",
    )

    fun toDeviceNode(
        serviceType: String,
        serviceName: String,
        host: String,
        port: Int,
        txtAttributes: Map<String, String> = emptyMap(),
    ): DeviceNode? {
        val normType = serviceType.lowercase(Locale.US).trimEnd('.')
        val cleanName = serviceName.trim().ifBlank { host }
        val safeHost = host.trim()
        if (safeHost.isBlank()) return null

        val stableId = "lan-${normType.removePrefix("_").substringBefore('.')}-${safeHost.replace(':', '_')}-$port"

        return when {
            normType.startsWith("_gazedrop._tcp") -> {
                val peerName = txtAttributes["name"]?.takeIf { it.isNotBlank() } ?: cleanName
                val peerKind = txtAttributes["kind"]?.takeIf { it.isNotBlank() } ?: "gazedrop_peer"
                val peerId = txtAttributes["id"]?.takeIf { it.isNotBlank() } ?: stableId
                val agents = txtAttributes["agents"].orEmpty()
                DeviceNode(
                    id = peerId,
                    name = peerName,
                    kind = "gazedrop_peer",
                    subtitle = if (agents.isNotBlank()) "GazeDrop XR · $agents" else "GazeDrop XR · $safeHost:$port",
                    status = "online",
                    onboardingStatusWire = OnboardingStatus.LIVE_READY.name,
                    protocol = "gazedrop",
                    host = safeHost,
                    port = port,
                    source = "lan_nsd",
                    metrics = buildMap {
                        put("ip", safeHost)
                        put("peer_kind", peerKind)
                        if (agents.isNotBlank()) put("agents", agents)
                    },
                )
            }

            normType.startsWith("_googlecast._tcp") -> {
                val friendly = txtAttributes["fn"]?.takeIf { it.isNotBlank() } ?: cleanName
                val model = txtAttributes["md"].orEmpty()
                DeviceNode(
                    id = stableId,
                    name = friendly,
                    kind = "media",
                    subtitle = listOfNotNull("Google Cast", model.takeIf { it.isNotBlank() }, safeHost).joinToString(" · "),
                    status = "online",
                    onboardingStatusWire = OnboardingStatus.LIVE_READY.name,
                    protocol = "chromecast",
                    host = safeHost,
                    port = port,
                    vendor = model,
                    source = "lan_nsd",
                    metrics = buildMap {
                        put("ip", safeHost)
                        put("port", port.toString())
                        if (model.isNotBlank()) put("model", model)
                    },
                )
            }

            normType.startsWith("_airplay._tcp") -> {
                val model = txtAttributes["model"].orEmpty()
                val kind = if (model.contains("AppleTV", ignoreCase = true) || model.contains("TV", ignoreCase = true)) {
                    "display"
                } else {
                    "media"
                }
                DeviceNode(
                    id = stableId,
                    name = cleanName,
                    kind = kind,
                    subtitle = listOfNotNull("AirPlay", model.takeIf { it.isNotBlank() }, safeHost).joinToString(" · "),
                    status = "online",
                    onboardingStatusWire = OnboardingStatus.LIVE_READY.name,
                    protocol = "airplay",
                    host = safeHost,
                    port = port,
                    vendor = model,
                    source = "lan_nsd",
                    metrics = buildMap {
                        put("ip", safeHost)
                        put("port", port.toString())
                        if (model.isNotBlank()) put("model", model)
                    },
                )
            }

            normType.startsWith("_home-assistant._tcp") -> DeviceNode(
                id = stableId,
                name = cleanName,
                kind = "smart_node",
                subtitle = "Home Assistant · $safeHost:$port",
                status = "online",
                onboardingStatusWire = OnboardingStatus.PAIRING_REQUIRED.name,
                protocol = "homeassistant",
                host = safeHost,
                port = port,
                source = "lan_nsd",
                metrics = mapOf("ip" to safeHost, "port" to port.toString(), "protocol" to "Home Assistant"),
            )

            normType.startsWith("_matter._tcp") -> DeviceNode(
                id = stableId,
                name = cleanName,
                kind = "smart_node",
                subtitle = "Matter · $safeHost:$port",
                status = "online",
                onboardingStatusWire = OnboardingStatus.PAIRING_REQUIRED.name,
                protocol = "matter",
                host = safeHost,
                port = port,
                source = "lan_nsd",
                metrics = mapOf("ip" to safeHost, "port" to port.toString(), "protocol" to "Matter"),
            )

            normType.startsWith("_rtsp._tcp") -> DeviceNode(
                id = stableId,
                name = cleanName,
                kind = "camera",
                subtitle = "RTSP · $safeHost:$port",
                status = "online",
                onboardingStatusWire = OnboardingStatus.PAIRING_REQUIRED.name,
                protocol = "rtsp",
                host = safeHost,
                port = port,
                rtspUrl = "rtsp://$safeHost:$port/",
                hasVideo = true,
                source = "lan_nsd",
                metrics = mapOf("ip" to safeHost, "port" to port.toString(), "protocol" to "RTSP"),
            )

            normType.startsWith("_ssh._tcp") -> DeviceNode(
                id = stableId,
                name = cleanName,
                kind = "workstation",
                subtitle = "SSH · $safeHost:$port",
                status = "online",
                onboardingStatusWire = OnboardingStatus.PAIRING_REQUIRED.name,
                protocol = "ssh",
                host = safeHost,
                port = port,
                source = "lan_nsd",
                metrics = mapOf("ip" to safeHost, "port" to port.toString(), "protocol" to "SSH"),
            )

            normType.startsWith("_adb-tls-connect._tcp") -> DeviceNode(
                id = stableId,
                name = cleanName,
                kind = "compute",
                subtitle = "ADB · $safeHost:$port",
                status = "online",
                onboardingStatusWire = OnboardingStatus.PAIRING_REQUIRED.name,
                protocol = "adb",
                host = safeHost,
                port = port,
                source = "lan_nsd",
                metrics = mapOf("ip" to safeHost, "port" to port.toString(), "protocol" to "ADB"),
            )

            else -> null
        }
    }
}

/**
 * Instant Stage-0 on-device LAN radar powered by Android NsdManager.
 * Serializes NsdManager.resolveService calls through a bounded Channel so Android never drops
 * concurrent services with FAILURE_ALREADY_ACTIVE.
 */
class LanRadarDiscovery {
    fun scanLan(context: Context): Flow<LanRadarEvent> = callbackFlow {
        val appCtx = context.applicationContext
        val nsdManager = appCtx.getSystemService(Context.NSD_SERVICE) as? NsdManager
        if (nsdManager == null) {
            close()
            return@callbackFlow
        }

        val wifiManager = appCtx.getSystemService(Context.WIFI_SERVICE) as? WifiManager
        val multicastLock = runCatching {
            wifiManager?.createMulticastLock("netsight-lan-radar")?.apply {
                setReferenceCounted(false)
                acquire()
            }
        }.getOrNull()

        val resolveQueue = Channel<NsdServiceInfo>(capacity = 64)
        val activeListeners = mutableListOf<NsdManager.DiscoveryListener>()

        val resolverJob = launch {
            for (info in resolveQueue) {
                val resolved = resolveSingleService(nsdManager, info) ?: continue
                @Suppress("DEPRECATION")
                val host = resolved.host?.hostAddress ?: continue
                val port = resolved.port
                if (port <= 0) continue

                val svcType = resolved.serviceType.orEmpty()
                if (svcType.contains("_netsight._tcp", ignoreCase = true)) {
                    trySend(
                        LanRadarEvent.BridgeFound(
                            DiscoveredBridge(
                                serviceName = resolved.serviceName.orEmpty().ifBlank { "netdeck-bridge" },
                                host = host,
                                port = port,
                                isLoopback = host == "127.0.0.1" || host == "::1",
                            ),
                        ),
                    )
                } else {
                    val txtMap = resolved.attributes.mapValues { (_, bytes) ->
                        bytes?.decodeToString()?.trim().orEmpty()
                    }
                    val device = LanServiceClassifier.toDeviceNode(
                        serviceType = svcType,
                        serviceName = resolved.serviceName.orEmpty(),
                        host = host,
                        port = port,
                        txtAttributes = txtMap,
                    )
                    if (device != null) {
                        trySend(LanRadarEvent.DeviceFound(device))
                    }
                }
            }
        }

        for (serviceType in LanServiceClassifier.MONITORED_SERVICE_TYPES) {
            val listener = object : NsdManager.DiscoveryListener {
                override fun onDiscoveryStarted(regType: String) = Unit
                override fun onDiscoveryStopped(svcType: String) = Unit
                override fun onStartDiscoveryFailed(svcType: String, errorCode: Int) = Unit
                override fun onStopDiscoveryFailed(svcType: String, errorCode: Int) = Unit

                override fun onServiceFound(serviceInfo: NsdServiceInfo) {
                    resolveQueue.trySend(serviceInfo)
                }

                override fun onServiceLost(serviceInfo: NsdServiceInfo) = Unit
            }
            val started = runCatching {
                nsdManager.discoverServices(serviceType, NsdManager.PROTOCOL_DNS_SD, listener)
            }.isSuccess
            if (started) {
                activeListeners.add(listener)
            }
        }

        awaitClose {
            resolverJob.cancel()
            resolveQueue.close()
            activeListeners.forEach { listener ->
                runCatching { nsdManager.stopServiceDiscovery(listener) }
            }
            runCatching {
                if (multicastLock?.isHeld == true) {
                    multicastLock.release()
                }
            }
        }
    }

    @Suppress("DEPRECATION")
    private suspend fun resolveSingleService(
        nsdManager: NsdManager,
        serviceInfo: NsdServiceInfo,
    ): NsdServiceInfo? = withTimeoutOrNull(2_500L) {
        suspendCancellableCoroutine { cont ->
            runCatching {
                nsdManager.resolveService(
                    serviceInfo,
                    object : NsdManager.ResolveListener {
                        override fun onResolveFailed(info: NsdServiceInfo, errorCode: Int) {
                            if (cont.isActive) cont.resume(null)
                        }

                        override fun onServiceResolved(info: NsdServiceInfo) {
                            if (cont.isActive) cont.resume(info)
                        }
                    },
                )
            }.onFailure {
                if (cont.isActive) cont.resume(null)
            }
        }
    }
}
