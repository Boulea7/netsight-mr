package dev.netsight.mr.spatial

import android.content.Context
import com.pico.spatial.core.math.EulerAngles
import com.pico.spatial.core.math.Quat
import com.pico.spatial.core.math.Vector3
import com.pico.spatial.sense.world.WorldTrackingManager
import com.pico.spatial.sense.world.WorldTrackingResult
import com.pico.spatial.tracking.controller.ControllerAction
import com.pico.spatial.tracking.controller.ControllerActionData
import com.pico.spatial.tracking.controller.ControllerTrackingProvider
import com.pico.spatial.tracking.eye.EyeTrackingProvider
import com.pico.spatial.tracking.hand.HandTrackingProvider
import com.pico.spatial.tracking.hmd.HMDTrackingProvider
import dev.netsight.mr.model.DeviceKind
import dev.netsight.mr.model.InputRaySource
import dev.netsight.mr.model.SpatialDeviceAnchor
import java.util.UUID
import kotlin.math.cos
import kotlin.math.sqrt
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

data class RayPose(
    val originX: Float,
    val originY: Float,
    val originZ: Float,
    val dirX: Float,
    val dirY: Float,
    val dirZ: Float,
    val source: InputRaySource,
)

data class SpatialMlDetection(
    val label: String,
    val suggestedKind: DeviceKind,
    val confidence: Float,
    val worldX: Float,
    val worldY: Float,
    val worldZ: Float,
)

/**
 * Extensible SpatialML (RelaxMR / LiteRT NPU) or Camera2 device detector hook.
 * Allows plugging in an on-device `.tflite` monitor/camera/speaker detector without changing HUD code.
 */
interface SpatialDeviceDetectorHook {
    val providerName: String
    val isHardwareBacked: Boolean
    fun pollDetections(): List<SpatialMlDetection>
}

class SpatialMlRelaxMrStubDetector : SpatialDeviceDetectorHook {
    override val providerName: String = "SpatialML LiteRT Hook (Ready)"
    override val isHardwareBacked: Boolean = false

    override fun pollDetections(): List<SpatialMlDetection> = emptyList()
}

data class SpatialTrackingTelemetry(
    val activeSource: InputRaySource = InputRaySource.POINTER,
    val activeRay: RayPose? = null,
    val pinchCommitted: Boolean = false,
    val controllerTriggerPressed: Boolean = false,
    val controllerConnected: Boolean = false,
    val eyeTrackingActive: Boolean = false,
    val hmdTrackingActive: Boolean = false,
    val handTrackingActive: Boolean = false,
    val detectorStatus: String = "SpatialML LiteRT Hook (Ready)",
)

/**
 * Pure 3D ray-to-anchor angular intersection helper (JVM unit-testable!).
 * Finds the closest anchored physical device within [maxAngleDeg] of the user's Space Controller,
 * Eye Gaze, or Head Ray.
 */
object SpatialRayMath {
    fun rotateForward(q: Quat): Vector3 = q.rotateVector(Vector3(0f, 0f, -1f)).normalize()

    fun findRayHitDeviceId(
        ray: RayPose,
        anchors: List<SpatialDeviceAnchor>,
        maxAngleDeg: Float = 14f,
    ): String? {
        val dirLen = sqrt(ray.dirX * ray.dirX + ray.dirY * ray.dirY + ray.dirZ * ray.dirZ)
        if (dirLen < 1e-5f) return null
        val dx = ray.dirX / dirLen
        val dy = ray.dirY / dirLen
        val dz = ray.dirZ / dirLen
        val minDot = cos(Math.toRadians(maxAngleDeg.toDouble())).toFloat()

        var bestId: String? = null
        var bestDot = minDot
        for (anchor in anchors) {
            val vx = anchor.worldX - ray.originX
            val vy = anchor.worldY - ray.originY
            val vz = anchor.worldZ - ray.originZ
            val dist = sqrt(vx * vx + vy * vy + vz * vz)
            if (dist < 0.1f) continue
            val dot = (vx * dx + vy * dy + vz * dz) / dist
            if (dot >= bestDot) {
                bestDot = dot
                bestId = anchor.deviceId
            }
        }
        return bestId
    }

    fun projectAnchorPoint(ray: RayPose, distanceMeters: Float = 1.6f): Triple<Float, Float, Float> {
        val len = sqrt(ray.dirX * ray.dirX + ray.dirY * ray.dirY + ray.dirZ * ray.dirZ).coerceAtLeast(1e-5f)
        return Triple(
            ray.originX + (ray.dirX / len) * distanceMeters,
            ray.originY + (ray.dirY / len) * distanceMeters,
            ray.originZ + (ray.dirZ / len) * distanceMeters,
        )
    }
}

@Serializable
private data class PersistedAnchorRecord(
    val deviceId: String,
    val kindWire: String,
    val label: String,
    val viewportX: Float,
    val viewportY: Float,
    val worldX: Float,
    val worldY: Float,
    val worldZ: Float,
    val worldAnchorUuid: String? = null,
    val pinnedByUser: Boolean = false,
)

/**
 * Persistent physical device anchor repository (bind / unbind / reload across launches).
 */
class DeviceAnchorRepository(
    context: Context? = null,
    initialAnchors: List<SpatialDeviceAnchor> = emptyList(),
) {
    private val prefs = context?.applicationContext?.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    private val json = Json { ignoreUnknownKeys = true }

    private val _anchors = MutableStateFlow(loadInitial(initialAnchors))
    val anchors: StateFlow<List<SpatialDeviceAnchor>> = _anchors.asStateFlow()

    fun bindAnchor(anchor: SpatialDeviceAnchor) {
        val current = _anchors.value.toMutableList()
        val idx = current.indexOfFirst { it.deviceId == anchor.deviceId }
        if (idx >= 0) {
            current[idx] = anchor
        } else {
            current.add(anchor)
        }
        _anchors.value = current
        persist(current)
    }

    fun unbindAnchor(deviceId: String): SpatialDeviceAnchor? {
        val current = _anchors.value.toMutableList()
        val idx = current.indexOfFirst { it.deviceId == deviceId }
        if (idx < 0) return null
        val previous = current[idx]
        current[idx] = previous.copy(worldAnchorUuid = null, pinnedByUser = false)
        _anchors.value = current
        persist(current)
        return previous
    }

    fun resetToDefaults(defaults: List<SpatialDeviceAnchor>) {
        _anchors.value = defaults
        persist(defaults)
    }

    private fun loadInitial(defaults: List<SpatialDeviceAnchor>): List<SpatialDeviceAnchor> {
        val raw = prefs?.getString(KEY_ANCHORS, null) ?: return defaults
        return runCatching {
            val records = json.decodeFromString<List<PersistedAnchorRecord>>(raw)
            if (records.isEmpty()) {
                defaults
            } else {
                records.map {
                    SpatialDeviceAnchor(
                        deviceId = it.deviceId,
                        kind = DeviceKind.fromWire(it.kindWire),
                        label = it.label,
                        viewportX = it.viewportX,
                        viewportY = it.viewportY,
                        worldX = it.worldX,
                        worldY = it.worldY,
                        worldZ = it.worldZ,
                        worldAnchorUuid = it.worldAnchorUuid,
                        pinnedByUser = it.pinnedByUser,
                    )
                }
            }
        }.getOrDefault(defaults)
    }

    private fun persist(list: List<SpatialDeviceAnchor>) {
        val editor = prefs?.edit() ?: return
        val encoded = json.encodeToString(
            list.map {
                PersistedAnchorRecord(
                    deviceId = it.deviceId,
                    kindWire = it.kind.wireKey,
                    label = it.label,
                    viewportX = it.viewportX,
                    viewportY = it.viewportY,
                    worldX = it.worldX,
                    worldY = it.worldY,
                    worldZ = it.worldZ,
                    worldAnchorUuid = it.worldAnchorUuid,
                    pinnedByUser = it.pinnedByUser,
                )
            },
        )
        editor.putString(KEY_ANCHORS, encoded).apply()
    }

    companion object {
        private const val PREFS_NAME = "netsight_device_anchors"
        private const val KEY_ANCHORS = "anchors_v1"
    }
}

/**
 * Unified PICO OS 6 Tracking + WorldAnchor facade:
 * Priority cascade:
 * 1. PICO 6DoF Space Controller (`ControllerTrackingProvider` ray + trigger/A/B actions)
 * 2. Eye Gaze (`EyeTrackingProvider`)
 * 3. Head Ray (`HMDTrackingProvider`)
 * 4. Pointer fallback (emulator / Shared Space planar interaction)
 *
 * All native SDK calls are safely guarded so the APK runs reliably on both PICO Space Pro hardware
 * and standard Android 12+ emulators without crashing.
 */
class SpatialTrackingController(
    private val detectorHook: SpatialDeviceDetectorHook = SpatialMlRelaxMrStubDetector(),
) {
    private val _telemetry = MutableStateFlow(
        SpatialTrackingTelemetry(detectorStatus = detectorHook.providerName),
    )
    val telemetry: StateFlow<SpatialTrackingTelemetry> = _telemetry.asStateFlow()

    private var hmdProvider: HMDTrackingProvider? = null
    private var eyeProvider: EyeTrackingProvider? = null
    private var handProvider: HandTrackingProvider? = null
    private var controllerProvider: ControllerTrackingProvider? = null
    private var collectJob: Job? = null

    private var lastTriggerPressed = false
    private var lastPinchReady = false

    fun start(
        scope: CoroutineScope,
        onPinchOrTriggerCommit: (RayPose?) -> Unit,
    ) {
        stop()
        collectJob = scope.launch {
            val hmd = runCatching { HMDTrackingProvider().also { it.start() } }.getOrNull()
            val eye = runCatching { EyeTrackingProvider().also { it.start() } }.getOrNull()
            val hand = runCatching { HandTrackingProvider().also { it.start() } }.getOrNull()
            val controller = runCatching { ControllerTrackingProvider().also { it.start() } }.getOrNull()

            hmdProvider = hmd
            eyeProvider = eye
            handProvider = hand
            controllerProvider = controller

            _telemetry.value = _telemetry.value.copy(
                hmdTrackingActive = hmd != null,
                eyeTrackingActive = eye != null,
                handTrackingActive = hand != null,
                controllerConnected = controller != null,
                detectorStatus = detectorHook.providerName,
            )

            controller?.let { ctrl ->
                runCatching {
                    ctrl.addControllerActionListener(
                        object : ControllerTrackingProvider.ControllerActionListener {
                            override fun onControllerAction(action: ControllerActionData) {
                                val ctrlAction: ControllerAction? = action.right ?: action.left
                                val pressed = ctrlAction?.triggerPressed == true || (ctrlAction?.triggerValue ?: 0f) > 0.78f
                                val risingEdge = pressed && !lastTriggerPressed
                                lastTriggerPressed = pressed
                                _telemetry.value = _telemetry.value.copy(
                                    controllerConnected = true,
                                    controllerTriggerPressed = pressed,
                                )
                                if (risingEdge) {
                                    onPinchOrTriggerCommit(_telemetry.value.activeRay)
                                }
                            }
                        },
                    )
                }

                launch {
                    runCatching {
                        ctrl.dataFlow.collect { data ->
                            val pose = data.right ?: data.left ?: return@collect
                            val forward = SpatialRayMath.rotateForward(pose.rotation)
                            val ray = RayPose(
                                originX = pose.position.x,
                                originY = pose.position.y,
                                originZ = pose.position.z,
                                dirX = forward.x,
                                dirY = forward.y,
                                dirZ = forward.z,
                                source = InputRaySource.SPACE_CONTROLLER,
                            )
                            _telemetry.value = _telemetry.value.copy(
                                activeSource = InputRaySource.SPACE_CONTROLLER,
                                activeRay = ray,
                                controllerConnected = true,
                            )
                        }
                    }
                }
            }

            eye?.let { eyeTrack ->
                launch {
                    runCatching {
                        eyeTrack.dataFlow.collect { data ->
                            if (_telemetry.value.activeSource == InputRaySource.SPACE_CONTROLLER) return@collect
                            val pose = data.eyePose
                            val forward = SpatialRayMath.rotateForward(pose.rotation)
                            val ray = RayPose(
                                originX = pose.position.x,
                                originY = pose.position.y,
                                originZ = pose.position.z,
                                dirX = forward.x,
                                dirY = forward.y,
                                dirZ = forward.z,
                                source = InputRaySource.EYE_GAZE,
                            )
                            _telemetry.value = _telemetry.value.copy(
                                activeSource = InputRaySource.EYE_GAZE,
                                activeRay = ray,
                                eyeTrackingActive = true,
                            )
                        }
                    }
                }
            }

            hmd?.let { hmdTrack ->
                launch {
                    runCatching {
                        hmdTrack.dataFlow.collect { data ->
                            val src = _telemetry.value.activeSource
                            if (src == InputRaySource.SPACE_CONTROLLER || src == InputRaySource.EYE_GAZE) {
                                return@collect
                            }
                            val pose = data.hmdPose
                            val forward = SpatialRayMath.rotateForward(pose.rotation)
                            val ray = RayPose(
                                originX = pose.position.x,
                                originY = pose.position.y,
                                originZ = pose.position.z,
                                dirX = forward.x,
                                dirY = forward.y,
                                dirZ = forward.z,
                                source = InputRaySource.HEAD_RAY,
                            )
                            _telemetry.value = _telemetry.value.copy(
                                activeSource = InputRaySource.HEAD_RAY,
                                activeRay = ray,
                                hmdTrackingActive = true,
                            )
                        }
                    }
                }
            }

            hand?.let { handTrack ->
                launch {
                    runCatching {
                        handTrack.dataFlow.collect { data ->
                            val rightPinch = data.rightPinch
                            val leftPinch = data.leftPinch
                            val pinched = (rightPinch != null && rightPinch.isReady && rightPinch.pinchValue >= 0.85f) ||
                                (leftPinch != null && leftPinch.isReady && leftPinch.pinchValue >= 0.85f)
                            val risingEdge = pinched && !lastPinchReady
                            lastPinchReady = pinched
                            _telemetry.value = _telemetry.value.copy(
                                handTrackingActive = true,
                                pinchCommitted = pinched,
                            )
                            if (risingEdge) {
                                onPinchOrTriggerCommit(_telemetry.value.activeRay)
                            }
                        }
                    }
                }
            }
        }
    }

    suspend fun createWorldAnchor(
        name: String,
        x: Float,
        y: Float,
        z: Float,
    ): String {
        val nativeUuid = runCatching {
            val result = WorldTrackingManager.createAnchor(
                position = Vector3(x, y, z),
                rotation = EulerAngles(0f, 0f, 0f),
                name = name,
            )
            when (result) {
                is WorldTrackingResult.Success -> result.data?.anchorUUID?.toString()
                else -> null
            }
        }.getOrNull()
        return nativeUuid ?: "local-anchor-${UUID.randomUUID().toString().take(8)}"
    }

    suspend fun removeWorldAnchor(anchorUuid: String?) {
        if (anchorUuid.isNullOrBlank() || anchorUuid.startsWith("local-anchor-")) return
        runCatching {
            WorldTrackingManager.removeAnchor(UUID.fromString(anchorUuid))
        }
    }

    fun stop() {
        collectJob?.cancel()
        collectJob = null
        runCatching { hmdProvider?.stop() }
        runCatching { eyeProvider?.stop() }
        runCatching { handProvider?.stop() }
        runCatching { controllerProvider?.stop() }
        hmdProvider = null
        eyeProvider = null
        handProvider = null
        controllerProvider = null
    }
}
