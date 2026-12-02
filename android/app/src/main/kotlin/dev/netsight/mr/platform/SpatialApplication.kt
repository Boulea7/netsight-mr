package dev.netsight.mr.platform

import android.app.Application
import com.pico.spatial.ui.foundation.dsl.launch
import dev.netsight.mr.netSightMainApp
import dev.netsight.mr.ui.NetSightController

class SpatialApplication : Application() {
    override fun onCreate() {
        super.onCreate()
        val controller = NetSightController.getInstance(this)
        launch {
            netSightMainApp(scope = this, controller = controller)
        }
    }
}
