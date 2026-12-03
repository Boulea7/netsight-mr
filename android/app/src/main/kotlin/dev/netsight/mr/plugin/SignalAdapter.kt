package dev.netsight.mr.plugin

import dev.netsight.mr.model.ActionExecuteResult
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.network.NetDeckBridgeClient

/**
 * Open-source extensibility hook for routing Kiroshi quickhack actions to live protocol backends
 * (netdeck-bridge, Home Assistant, Matter, Mi Home, ONVIF, SSH/ADB/WoL) without coupling the HUD.
 */
interface SignalAdapter {
    val adapterId: String
    val displayName: String

    fun supports(device: DeviceNode, action: SignalActionSpec): Boolean

    suspend fun execute(
        device: DeviceNode,
        action: SignalActionSpec,
        confirmToken: String?,
    ): ActionExecuteResult
}

class NetDeckBridgeSignalAdapter(
    private val client: NetDeckBridgeClient,
    private val baseUrlProvider: () -> String,
    private val tokenProvider: () -> String?,
) : SignalAdapter {
    override val adapterId: String = "netdeck-bridge-v2"
    override val displayName: String = "netdeck-bridge Live REST/WS"

    override fun supports(device: DeviceNode, action: SignalActionSpec): Boolean =
        baseUrlProvider().isNotBlank()

    override suspend fun execute(
        device: DeviceNode,
        action: SignalActionSpec,
        confirmToken: String?,
    ): ActionExecuteResult {
        val baseUrl = baseUrlProvider()
        if (baseUrl.isBlank()) {
            return ActionExecuteResult(
                ok = false,
                statusCode = 503,
                deviceId = device.id,
                actionId = action.id,
                label = action.label,
                errorCode = "bridge_unpaired",
                output = "",
            )
        }
        val res = client.executeAction(
            baseUrl = baseUrl,
            token = tokenProvider(),
            deviceId = device.id,
            actionId = action.id,
            confirmToken = confirmToken,
        )
        return res.getOrElse { err ->
            ActionExecuteResult(
                ok = false,
                statusCode = 503,
                deviceId = device.id,
                actionId = action.id,
                label = action.label,
                errorCode = "bridge_unreachable",
                output = err.message.orEmpty(),
            )
        }
    }
}

class SignalAdapterRegistry {
    private val adapters = mutableListOf<SignalAdapter>()

    fun register(adapter: SignalAdapter) {
        adapters.removeAll { it.adapterId == adapter.adapterId }
        adapters.add(0, adapter)
    }

    fun resolve(device: DeviceNode, action: SignalActionSpec): SignalAdapter? =
        adapters.firstOrNull { it.supports(device, action) }

    fun listAdapters(): List<SignalAdapter> = adapters.toList()
}
