package dev.netsight.mr.ui

import dev.netsight.mr.network.HostHttpException
import dev.netsight.mr.network.PairScopeRejectedException
import dev.netsight.mr.network.StoredBridgeSession
import java.io.IOException

/** Top-level pages of the read-only computer panel. */
internal enum class PanelPage { Home, Settings, Pair, History, Network }

/**
 * Why an authenticated read failed with an authorization-class HTTP status.
 *
 * The panel must never clear the saved pairing on a 403: only a 401 means the stored token is
 * invalid. `insufficient_scope` gets the dedicated version/permission mismatch presentation.
 */
internal enum class PanelAuthKind { SessionExpired, ScopeMismatch, Forbidden }

/** Classifies a read/pair exception into the panel's authorization state machine. */
internal fun classifyAuthError(error: Throwable): PanelAuthKind? = when (error) {
    is HostHttpException -> when (error.status) {
        401 -> PanelAuthKind.SessionExpired
        403 -> if (error.errorCode == "insufficient_scope") {
            PanelAuthKind.ScopeMismatch
        } else {
            PanelAuthKind.Forbidden
        }
        else -> null
    }
    is PairScopeRejectedException -> PanelAuthKind.ScopeMismatch
    else -> null
}

/**
 * Removes a pairing: first ask the bridge to revoke the token (best effort), then always clear the
 * local session. A revocation failure or a throwing revoke lambda must not block the local clear,
 * because the user's explicit unpair action must take effect on the device.
 */
internal suspend fun forgetPanelSession(
    session: StoredBridgeSession,
    revoke: suspend (StoredBridgeSession) -> Boolean,
    clearLocal: () -> Unit,
) {
    runCatching { revoke(session) }
    clearLocal()
}

/** True when a failure is a transport-level problem worth the channel/help guidance. */
internal fun isTransportFailure(error: Throwable): Boolean =
    error is IOException && error !is HostHttpException && error !is PairScopeRejectedException

/**
 * The transparency preference is stored as "solid controls" (true = reduced/opaque). The T21
 * Settings switch is labeled "Liquid glass" with checked = glass enabled, so the checked state is
 * the inverse of the solid flag. When the device forces solid controls the switch is disabled and
 * shows the system-note.
 */
internal fun liquidGlassChecked(solidControls: Boolean): Boolean = !solidControls
