package dev.netsight.mr.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class PanelNavigationTest {

    private fun target(
        page: PanelPage,
        hasSession: Boolean = true,
        changeFormOpen: Boolean = false,
        settingsReturn: PanelPage = PanelPage.Home,
    ) = PanelNavigation.backTarget(page, hasSession, changeFormOpen, settingsReturn)

    @Test fun historyAndNetworkBackReturnHome() {
        assertEquals(PanelBackTarget.GoTo(PanelPage.Home), target(PanelPage.History))
        assertEquals(PanelBackTarget.GoTo(PanelPage.Home), target(PanelPage.Network))
    }

    @Test fun settingsBackReturnsToTheSourcePage() {
        assertEquals(
            PanelBackTarget.GoTo(PanelPage.History),
            target(PanelPage.Settings, settingsReturn = PanelPage.History),
        )
        assertEquals(
            PanelBackTarget.GoTo(PanelPage.Network),
            target(PanelPage.Settings, settingsReturn = PanelPage.Network),
        )
        assertEquals(
            PanelBackTarget.GoTo(PanelPage.Pair),
            target(PanelPage.Settings, hasSession = false, settingsReturn = PanelPage.Pair),
        )
        assertEquals(
            PanelBackTarget.GoTo(PanelPage.Home),
            target(PanelPage.Settings, settingsReturn = PanelPage.Home),
        )
    }

    @Test fun pairWithSessionOrOpenChangeFormReturnsHome() {
        // T21: Cancel/back on the Change-computer form aborts to the live Home panel.
        assertEquals(PanelBackTarget.GoTo(PanelPage.Home), target(PanelPage.Pair, hasSession = true))
        assertEquals(
            PanelBackTarget.GoTo(PanelPage.Home),
            target(PanelPage.Pair, hasSession = true, changeFormOpen = true),
        )
        // The change form can remain open across the effective-page mapping.
        assertEquals(
            PanelBackTarget.GoTo(PanelPage.Home),
            target(PanelPage.Pair, hasSession = false, changeFormOpen = true),
        )
    }

    @Test fun homeAndInitialPairAllowExit() {
        assertEquals(PanelBackTarget.Exit, target(PanelPage.Home, hasSession = true))
        assertEquals(PanelBackTarget.Exit, target(PanelPage.Pair, hasSession = false))
    }

    @Test fun sessionlessHomeAndHistoryRenderAsPairAndAllowExit() {
        assertEquals(PanelPage.Pair, PanelNavigation.effectivePage(PanelPage.Home, hasSession = false))
        assertEquals(PanelPage.Pair, PanelNavigation.effectivePage(PanelPage.History, hasSession = false))
        assertEquals(PanelPage.Home, PanelNavigation.effectivePage(PanelPage.Home, hasSession = true))
        assertEquals(PanelPage.History, PanelNavigation.effectivePage(PanelPage.History, hasSession = true))
        assertEquals(PanelBackTarget.Exit, target(PanelPage.Home, hasSession = false))
        assertEquals(PanelBackTarget.Exit, target(PanelPage.History, hasSession = false))
    }
}
