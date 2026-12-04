package dev.netsight.mr.ui

import dev.netsight.mr.network.computerOrigin

/** Length of the six-digit pairing code shown by the companion. */
internal const val PAIR_CODE_LENGTH = 6

/**
 * Live inline issue for the manual pairing form (T31).
 *
 * The rules mirror the Web panel (`ComputerPanel.tsx` `addressInvalid` / `codeShort`) and the
 * [computerOrigin] scheme table, so the headset and Web clients explain the same constraints.
 * The result is pure and JVM-testable; the Composable only maps it to localized copy.
 */
internal enum class PairFormIssue {
    /** Address text is non-empty but cannot be normalized to a strict companion origin. */
    AddressInvalid,

    /** The code field contains 1..5 digits while the expected code is six digits. */
    CodeIncomplete,
}

/**
 * Returns the single most relevant inline hint for the manual pairing form.
 *
 * Address format is checked first (the field above the code); a blank address or a blank code
 * is not an issue by itself — the field labels and the disabled CTA hint cover the empty state.
 * Local (loopback one-tap) mode has no fields and always returns null.
 */
internal fun pairFormIssue(address: String, code: String, manual: Boolean): PairFormIssue? {
    if (!manual) return null
    if (address.trim().isNotEmpty() && computerOrigin(address) == null) {
        return PairFormIssue.AddressInvalid
    }
    if (code.isNotEmpty() && code.length < PAIR_CODE_LENGTH) {
        return PairFormIssue.CodeIncomplete
    }
    return null
}

/** Remaining digits for the `n/6` counter and the localized "N more to enter" hint. */
internal fun pairCodeRemaining(code: String): Int = (PAIR_CODE_LENGTH - code.length).coerceAtLeast(0)

/**
 * Whether the primary pairing CTA may be tapped.
 *
 * Mirrors the Web `ctaBlocked` gate: busy states block everywhere; manual mode additionally
 * needs a non-blank address and exactly six code digits. Format validity of a non-blank address
 * is explained by the inline address hint and still surfaces the dedicated address error on
 * submit (the same behavior as the Web form).
 */
internal fun pairCtaEnabled(address: String, code: String, manual: Boolean, busy: Boolean): Boolean {
    if (busy) return false
    if (!manual) return true
    return address.trim().isNotEmpty() && code.length == PAIR_CODE_LENGTH
}
