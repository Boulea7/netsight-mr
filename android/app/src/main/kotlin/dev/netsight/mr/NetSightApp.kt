package dev.netsight.mr

import androidx.compose.ui.unit.dp
import com.pico.spatial.ui.design.PicoTheme
import com.pico.spatial.ui.foundation.dsl.DefaultWindowContainer
import com.pico.spatial.ui.foundation.dsl.Form
import com.pico.spatial.ui.foundation.dsl.Immersion
import com.pico.spatial.ui.foundation.dsl.SpatialAppScope
import com.pico.spatial.ui.foundation.dsl.Stage
import com.pico.spatial.ui.foundation.dsl.WindowContainer
import com.pico.spatial.ui.foundation.dsl.WindowContainerSize
import com.pico.spatial.ui.foundation.dsl.WorldScale
import com.pico.spatial.ui.platform.resize.ContainerResizeType
import dev.netsight.mr.ui.NetSightController
import dev.netsight.mr.ui.NetSightHudScreen
import dev.netsight.mr.ui.NetSightStageScreen
import dev.netsight.mr.ui.VideoStreamWindowScreen

const val VIDEO_STREAM_WINDOW_ID = "NetSightVideoStream"
const val NETSIGHT_MR_STAGE_ID = "NetSightMRStage"

/**
 * Multi-Window + Full Space Stage entrypoint for PICO OS 6 Spatial Compose 6.3.4:
 * 1. DefaultWindowContainer (`NetSightOpticsDeck`): Primary Shared Space Tactical Optics HUD + Signal Deck.
 * 2. WindowContainer (`NetSightVideoStream`): Detached multi-window live MJPEG / SimGrid VideoStreamWindow.
 * 3. Stage (`NetSightMRStage`): Full Space Mixed Reality Stage hosting WorldAnchor, Eye/Hand/Head/Controller tracking.
 */
fun netSightMainApp(
    scope: SpatialAppScope,
    controller: NetSightController,
) = with(scope) {
    DefaultWindowContainer {
        PicoTheme {
            NetSightHudScreen(controller = controller)
        }
    }

    WindowContainer(
        id = VIDEO_STREAM_WINDOW_ID,
        resizeType = ContainerResizeType.Automatic,
        defaultSize = WindowContainerSize(width = 720.dp, height = 460.dp, depth = 0.dp),
        form = Form.Planar,
        worldScale = WorldScale.Dynamic,
        enableMaterialBackground = true,
    ) {
        PicoTheme {
            VideoStreamWindowScreen(controller = controller)
        }
    }

    Stage(
        id = NETSIGHT_MR_STAGE_ID,
        immersion = Immersion(0, 0, 100),
    ) {
        PicoTheme {
            NetSightStageScreen(controller = controller)
        }
    }
}
