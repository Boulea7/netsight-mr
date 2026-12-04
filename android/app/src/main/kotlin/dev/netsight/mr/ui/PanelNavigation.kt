package dev.netsight.mr.ui

/**
 * Destination of the platform back gesture (PICO controller Y/B, system back, gesture).
 * [Exit] means the panel does not intercept the event and the hosting activity handles it.
 */
internal sealed interface PanelBackTarget {
    data object Exit : PanelBackTarget
    data class GoTo(val page: PanelPage) : PanelBackTarget
}

/**
 * Pure back-navigation dispatch for [ComputerPanel] (review B4 / T04, refined by T21).
 *
 * Rules:
 * - History and Network return to Home.
 * - Settings returns to the page it was opened from ([settingsReturn]).
 * - The Pair screen with a live session (the Change-computer form) aborts back to Home: the
 *   explicit Cancel button and the platform back gesture both leave the change flow and resume
 *   the live panel (T21 corrected the earlier "open Settings" behavior).
 * - The initial unpaired Pair screen and Home allow the activity to finish.
 */
internal object PanelNavigation {

    /** The page actually rendered: without a session, Home/History are redirected to Pair. */
    fun effectivePage(page: PanelPage, hasSession: Boolean): PanelPage =
        if (!hasSession && (page == PanelPage.Home || page == PanelPage.History)) PanelPage.Pair else page

    fun backTarget(
        page: PanelPage,
        hasSession: Boolean,
        changeFormOpen: Boolean,
        settingsReturn: PanelPage = PanelPage.Home,
    ): PanelBackTarget = when (effectivePage(page, hasSession)) {
        PanelPage.History, PanelPage.Network -> PanelBackTarget.GoTo(PanelPage.Home)
        PanelPage.Settings -> PanelBackTarget.GoTo(settingsReturn)
        PanelPage.Pair ->
            if (hasSession || changeFormOpen) PanelBackTarget.GoTo(PanelPage.Home)
            else PanelBackTarget.Exit
        PanelPage.Home -> PanelBackTarget.Exit
    }
}
