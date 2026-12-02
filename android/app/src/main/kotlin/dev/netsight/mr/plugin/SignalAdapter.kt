package dev.netsight.mr.plugin

import dev.netsight.mr.core.SimGridEngine
import dev.netsight.mr.model.ActionExecuteResult
import dev.netsight.mr.model.DeviceNode
import dev.netsight.mr.model.SignalActionSpec
import dev.netsight.mr.network.NetDeckBridgeClient

/**
 * Open-source extensibility hook: external developers can register custom SignalAdapters
 * (Home Assistant, MQTT, ONVIF-RTSP, SSH, OBS) without modifying NetSight MR's spatial HUD.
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

class SimGridSignalAdapter(
    private val engine: SimGridEngine,
) : SignalAdapter {
    override val adapterId: String = "simgrid-local"
    override val displayName: String = "SimGrid Zero-Backend Engine"

    override fun supports(device: DeviceNode, action: SignalActionSpec): Boolean = true

    override suspend fun execute(
        device: DeviceNode,
        action: SignalActionSpec,
        confirmToken: String?,
    ): ActionExecuteResult = engine.executeAction(
        deviceId = device.id,
        actionId = action.id,
        confirmToken = confirmToken,
    )
}

class NetDeckBridgeSignalAdapter(
    private val client: NetDeckBridgeClient,
    private val baseUrlProvider: () -> String,
    private val tokenProvider: () -> String?,
) : SignalAdapter {
    override val adapterId: String = "netdeck-bridge-v1"
    override val displayName: String = "netdeck-bridge REST/WS"

    override fun supports(device: DeviceNode, action: SignalActionSpec): Boolean =
        baseUrlProvider().isNotBlank()

    override suspend fun execute(
        device: DeviceNode,
        action: SignalActionSpec,
        confirmToken: String?,
    ): ActionExecuteResult {
        val res = client.executeAction(
            baseUrl = baseUrlProvider(),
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
                output = err.message ?: "Bridge transport error",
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
