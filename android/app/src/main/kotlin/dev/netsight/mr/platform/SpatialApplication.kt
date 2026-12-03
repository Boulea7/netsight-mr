package dev.netsight.mr.platform

import android.app.Application
import com.pico.spatial.ui.foundation.dsl.launch
import dev.netsight.mr.netSightMainApp

class SpatialApplication : Application() {
    override fun onCreate() {
        super.onCreate()
        launch { netSightMainApp(this) }
    }
}
