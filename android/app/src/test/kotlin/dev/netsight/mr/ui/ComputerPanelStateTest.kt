package dev.netsight.mr.ui

import dev.netsight.mr.network.HostHttpException
import dev.netsight.mr.network.PairScopeRejectedException
import dev.netsight.mr.network.StoredBridgeSession
import dev.netsight.mr.model.PairScopePolicy
import dev.netsight.mr.model.PairScopeStatus
import java.io.IOException
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ComputerPanelStateTest {

    private val session = StoredBridgeSession(
        baseUrl = "http://127.0.0.1:9477",
        token = "tok",
        sessionId = "s1",
        scopes = listOf("host:read"),
    )

    @Test fun pairScopePolicyDistinguishesGrantedLegacyAndMismatch() {
        assertEquals(PairScopeStatus.HostRead, PairScopePolicy.classify(listOf("host:read")))
        assertEquals(
            PairScopeStatus.HostRead,
            PairScopePolicy.classify(listOf("telemetry:read", "host:read")),
        )
        // A response without scopes (older companion) is a legacy wide grant, not a rejection.
        assertEquals(PairScopeStatus.LegacyWide, PairScopePolicy.classify(emptyList()))
        assertEquals(PairScopeStatus.LegacyWide, PairScopePolicy.classify(emptyList()))
        // Present scopes that omit host:read must be rejected by the panel.
        assertEquals(PairScopeStatus.MissingHostRead, PairScopePolicy.classify(listOf("telemetry:read")))
        assertEquals(
            PairScopeStatus.MissingHostRead,
            PairScopePolicy.classify(listOf("stream:read", "actions:execute")),
        )
        assertTrue(PairScopePolicy.hasHostRead(listOf("host:read")))
        assertFalse(PairScopePolicy.hasHostRead(emptyList()))
    }

    @Test fun only401MeansSessionExpiredAndEvery403KeepsTheSession() {
        assertEquals(PanelAuthKind.SessionExpired, classifyAuthError(HostHttpException(401)))
        assertEquals(
            PanelAuthKind.ScopeMismatch,
            classifyAuthError(HostHttpException(403, "insufficient_scope")),
        )
        assertEquals(PanelAuthKind.Forbidden, classifyAuthError(HostHttpException(403)))
        assertEquals(
            PanelAuthKind.ScopeMismatch,
            classifyAuthError(PairScopeRejectedException(listOf("telemetry:read"))),
        )
        // Rate limit, server errors and transport failures are not auth state transitions.
        assertNull(classifyAuthError(HostHttpException(429, "rate_limited")))
        assertNull(classifyAuthError(HostHttpException(500)))
        assertNull(classifyAuthError(IOException("connection refused")))
    }

    @Test fun forgetRevokesBestEffortThenAlwaysClearsLocalSession() = runBlocking {
        val events = mutableListOf<String>()
        forgetPanelSession(
            session = session,
            revoke = {
                events += "revoke"
                true
            },
            clearLocal = { events += "clear" },
        )
        assertEquals(listOf("revoke", "clear"), events)
    }

    @Test fun forgetStillClearsWhenRevokeReportsFailure() = runBlocking {
        var cleared = false
        forgetPanelSession(
            session = session,
            revoke = { false },
            clearLocal = { cleared = true },
        )
        assertTrue(cleared)
    }

    @Test fun forgetStillClearsWhenRevokeThrows() = runBlocking {
        var cleared = false
        forgetPanelSession(
            session = session,
            revoke = { throw IOException("timeout") },
            clearLocal = { cleared = true },
        )
        assertTrue(cleared)
    }

    @Test fun transportFailureClassifierExcludesHttpAndScopeErrors() {
        assertTrue(isTransportFailure(IOException("reset")))
        assertFalse(isTransportFailure(HostHttpException(502)))
        assertFalse(isTransportFailure(PairScopeRejectedException(emptyList())))
    }

    @Test fun liquidGlassSwitchCheckedIsInverseOfSolidPreference() {
        // Stored pref solid_controls=true means opaque/reduced -> glass switch off.
        assertFalse(liquidGlassChecked(solidControls = true))
        // Default (no solid override) -> glass on.
        assertTrue(liquidGlassChecked(solidControls = false))
    }
}
