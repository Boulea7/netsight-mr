package dev.netsight.mr

import com.pico.spatial.ui.design.PicoTheme
import com.pico.spatial.ui.foundation.dsl.DefaultWindowContainer
import com.pico.spatial.ui.foundation.dsl.SpatialAppScope
import dev.netsight.mr.ui.ComputerPanel

const val VIDEO_STREAM_WINDOW_ID = "NetSightVideoStream"
const val NETSIGHT_MR_STAGE_ID = "NetSightMRStage"

fun netSightMainApp(scope: SpatialAppScope) = with(scope) {
    DefaultWindowContainer {
        PicoTheme { ComputerPanel() }
    }
}
