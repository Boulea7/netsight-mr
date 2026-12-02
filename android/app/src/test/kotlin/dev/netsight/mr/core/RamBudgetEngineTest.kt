package dev.netsight.mr.core

import dev.netsight.mr.model.RamBudget
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RamBudgetEngineTest {

    @Test
    fun deductsRamEnforcesCooldownAndRechargesContinuously() {
        val engine = RamBudgetEngine(maxRam = 12, rechargePerSec = 1.0f)

        val r1 = engine.trySpend("workstation-mac", "trigger-dim", ramCost = 4, cooldownMs = 5000L, nowMs = 1000L)
        assertTrue(r1 is RamSpendResult.Approved)
        assertEquals(8, engine.snapshot().availableInt)

        // Immediate retry hits cooldown before RAM check
        val rCooldown = engine.trySpend("workstation-mac", "trigger-dim", ramCost = 4, cooldownMs = 5000L, nowMs = 3000L)
        assertTrue(rCooldown is RamSpendResult.CooldownActive)
        assertEquals(3000L, (rCooldown as RamSpendResult.CooldownActive).remainingMs)

        // Spend another 6 RAM on a different action -> 2 RAM remaining
        val r2 = engine.trySpend("workstation-mac", "lock-terminal", ramCost = 6, cooldownMs = 8000L, nowMs = 3000L)
        assertTrue(r2 is RamSpendResult.Approved)
        assertEquals(2, engine.snapshot().availableInt)

        // Cannot afford 4 RAM action when only 2 RAM available
        val rInsufficient = engine.trySpend("console-deck", "route-audio", ramCost = 4, cooldownMs = 4000L, nowMs = 3000L)
        assertTrue(rInsufficient is RamSpendResult.InsufficientRam)
        val ins = rInsufficient as RamSpendResult.InsufficientRam
        assertEquals(4, ins.required)
        assertEquals(2, ins.available)

        // Advance 3.5 seconds at 1.0 RAM/s -> 5.5 RAM (availableInt == 5)
        val afterRecharge = engine.tick(deltaMs = 3500L, nowMs = 6500L)
        assertEquals(5, afterRecharge.availableInt)
        assertEquals(5.5f, afterRecharge.available, 0.01f)
        // First cooldown (expiry 6000ms) is now cleared
        assertEquals(0L, engine.remainingCooldownMs("workstation-mac", "trigger-dim", nowMs = 6500L))

        // Long idle caps cleanly at maxRam == 12
        val capped = engine.tick(deltaMs = 30_000L, nowMs = 36_500L)
        assertEquals(12, capped.availableInt)
        assertEquals(12f, capped.available, 0.001f)
    }

    @Test
    fun syncFromRemoteOverwritesBudgetAndCooldowns() {
        val engine = RamBudgetEngine(maxRam = 12, rechargePerSec = 1.0f)
        engine.syncFromRemote(
            remote = RamBudget(available = 7.4f, availableInt = 7, max = 12, rechargePerSec = 1.0f),
            remoteCooldowns = mapOf("camera-uplink:snapshot" to 2500L),
            nowMs = 10_000L,
        )
        assertEquals(7, engine.snapshot().availableInt)
        assertEquals(2500L, engine.remainingCooldownMs("camera-uplink", "snapshot", nowMs = 10_000L))
    }
}
