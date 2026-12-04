package dev.netsight.mr.ui

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PanelPairValidationTest {

    @Test fun localModeHasNoFormIssuesAndCtaAlwaysEnabledWhenIdle() {
        assertNull(pairFormIssue(address = "", code = "", manual = false))
        assertNull(pairFormIssue(address = "anything", code = "12", manual = false))
        assertTrue(pairCtaEnabled(address = "", code = "", manual = false, busy = false))
        // Busy state blocks the CTA even in local one-tap mode.
        assertFalse(pairCtaEnabled(address = "", code = "", manual = false, busy = true))
    }

    @Test fun blankFieldsAreNotFormatIssuesButBlockTheCta() {
        assertNull(pairFormIssue(address = "", code = "", manual = true))
        assertNull(pairFormIssue(address = "   ", code = "", manual = true))
        assertFalse(pairCtaEnabled(address = "", code = "", manual = true, busy = false))
        assertFalse(pairCtaEnabled(address = "   ", code = "123456", manual = true, busy = false))
        assertFalse(pairCtaEnabled(address = "https://pc.example:9477", code = "", manual = true, busy = false))
    }

    @Test fun invalidAddressIsReportedBeforeCodeLength() {
        assertEquals(
            PairFormIssue.AddressInvalid,
            pairFormIssue(address = "not a url", code = "12", manual = true),
        )
        // Explicit cleartext to a non-loopback host is rejected by the scheme table.
        assertEquals(
            PairFormIssue.AddressInvalid,
            pairFormIssue(address = "http://198.51.100.10:9477", code = "123456", manual = true),
        )
        // A valid origin with a short code falls through to the code issue.
        assertEquals(
            PairFormIssue.CodeIncomplete,
            pairFormIssue(address = "https://pc.example:9477", code = "12", manual = true),
        )
    }

    @Test fun validLoopbackAndRemoteOriginsPassAddressCheck() {
        assertNull(pairFormIssue(address = "127.0.0.1:9477", code = "123456", manual = true))
        assertNull(pairFormIssue(address = "localhost:9477", code = "123456", manual = true))
        assertNull(pairFormIssue(address = "https://pc.example:9477", code = "123456", manual = true))
        assertTrue(pairCtaEnabled(address = "https://pc.example:9477", code = "123456", manual = true, busy = false))
        assertTrue(pairCtaEnabled(address = "http://127.0.0.1:9477", code = "000000", manual = true, busy = false))
    }

    @Test fun codeRemainingCountsDigitsLeftAndNeverGoesNegative() {
        assertEquals(6, pairCodeRemaining(""))
        assertEquals(4, pairCodeRemaining("12"))
        assertEquals(0, pairCodeRemaining("123456"))
        // The field filters to six digits, but the helper must be defensive anyway.
        assertEquals(0, pairCodeRemaining("1234567"))
    }

    @Test fun busyBlocksManualCtaEvenWhenFormComplete() {
        assertFalse(pairCtaEnabled(address = "https://pc.example", code = "123456", manual = true, busy = true))
    }
}
