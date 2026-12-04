package dev.netsight.mr

import com.pico.spatial.ui.design.PicoTheme
import com.pico.spatial.ui.foundation.dsl.DefaultWindowContainer
import com.pico.spatial.ui.foundation.dsl.SpatialAppScope
import dev.netsight.mr.ui.ComputerPanel

// Route B (T07): the shipping entry is the read-only paired-computer panel.
// The legacy full HUD / wizard / stage / video-window stack was removed from
// this branch and is preserved in the local archive/legacy-hud branch.
fun netSightMainApp(scope: SpatialAppScope) = with(scope) {
    DefaultWindowContainer {
        PicoTheme { ComputerPanel() }
    }
}
