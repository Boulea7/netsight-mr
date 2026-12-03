package dev.netsight.mr.core

import dev.netsight.mr.model.RamBudget
import kotlin.math.floor

sealed class RamSpendResult {
    data class Approved(val budget: RamBudget) : RamSpendResult()
    data class InsufficientRam(val required: Int, val available: Int) : RamSpendResult()
    data class CooldownActive(val remainingMs: Long) : RamSpendResult()
}

/**
 * Deterministic tactical RAM budget and per-(device, action) cooldown tracker.
 * Mirrors netdeck-bridge's 12-RAM / 1.0 RAM/sec recharge model for smooth local interpolation between WS frames.
 */
class RamBudgetEngine(
    val maxRam: Int = 12,
    val rechargePerSec: Float = 1.0f,
    initialRam: Float = maxRam.toFloat(),
) {
    private var availableRam: Float = initialRam.coerceIn(0f, maxRam.toFloat())
    private val cooldownExpiryMs = mutableMapOf<String, Long>()

    fun tick(deltaMs: Long, nowMs: Long): RamBudget {
        if (deltaMs > 0L && availableRam < maxRam.toFloat()) {
            val gained = (deltaMs / 1000f) * rechargePerSec
            availableRam = (availableRam + gained).coerceAtMost(maxRam.toFloat())
        }
        purgeExpiredCooldowns(nowMs)
        return snapshot()
    }

    fun snapshot(): RamBudget {
        val clamped = availableRam.coerceIn(0f, maxRam.toFloat())
        return RamBudget(
            available = clamped,
            availableInt = floor(clamped.toDouble()).toInt().coerceIn(0, maxRam),
            max = maxRam,
            rechargePerSec = rechargePerSec,
        )
    }

    fun remainingCooldownMs(deviceId: String, actionId: String, nowMs: Long): Long {
        val expiry = cooldownExpiryMs[cooldownKey(deviceId, actionId)] ?: return 0L
        return (expiry - nowMs).coerceAtLeast(0L)
    }

    fun activeCooldowns(nowMs: Long): Map<String, Long> {
        purgeExpiredCooldowns(nowMs)
        return cooldownExpiryMs.mapValues { (_, expiry) -> (expiry - nowMs).coerceAtLeast(0L) }
    }

    fun trySpend(
        deviceId: String,
        actionId: String,
        ramCost: Int,
        cooldownMs: Long,
        nowMs: Long,
    ): RamSpendResult {
        purgeExpiredCooldowns(nowMs)
        val cooldownRem = remainingCooldownMs(deviceId, actionId, nowMs)
        if (cooldownRem > 0L) {
            return RamSpendResult.CooldownActive(cooldownRem)
        }
        val cost = ramCost.coerceAtLeast(0)
        val availableInt = floor(availableRam.toDouble()).toInt()
        if (availableInt < cost) {
            return RamSpendResult.InsufficientRam(required = cost, available = availableInt)
        }
        availableRam = (availableRam - cost).coerceAtLeast(0f)
        if (cooldownMs > 0L) {
            cooldownExpiryMs[cooldownKey(deviceId, actionId)] = nowMs + cooldownMs
        }
        return RamSpendResult.Approved(snapshot())
    }

    fun syncFromRemote(remote: RamBudget, remoteCooldowns: Map<String, Long>, nowMs: Long) {
        availableRam = remote.available.coerceIn(0f, maxRam.toFloat())
        cooldownExpiryMs.clear()
        remoteCooldowns.forEach { (key, remainingMs) ->
            if (remainingMs > 0L) {
                cooldownExpiryMs[key] = nowMs + remainingMs
            }
        }
    }

    fun reset() {
        availableRam = maxRam.toFloat()
        cooldownExpiryMs.clear()
    }

    private fun purgeExpiredCooldowns(nowMs: Long) {
        val it = cooldownExpiryMs.entries.iterator()
        while (it.hasNext()) {
            if (it.next().value <= nowMs) {
                it.remove()
            }
        }
    }

    companion object {
        fun cooldownKey(deviceId: String, actionId: String): String = "$deviceId:$actionId"
    }
}
