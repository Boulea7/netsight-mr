package dev.netsight.mr.platform

import android.os.Build
import android.os.Bundle
import android.window.OnBackInvokedCallback
import android.window.OnBackInvokedDispatcher
import com.pico.spatial.ui.platform.stub.SpatialLaunchActivity
import dev.netsight.mr.ui.NetSightController

/**
 * Spatial entry activity wiring Android 13+ OnBackInvokedCallback so pressing Y / B Back
 * on PICO 6DoF Space Controllers dismisses active Hold-to-Breach gates, Signal Decks, or
 * detached video windows cleanly instead of terminating the MR session.
 */
class LaunchActivity : SpatialLaunchActivity() {
    private var backCallback: OnBackInvokedCallback? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val cb = OnBackInvokedCallback {
                val handled = NetSightController.getInstance(applicationContext).handleBackPress()
                if (!handled) {
                    finish()
                }
            }
            backCallback = cb
            onBackInvokedDispatcher.registerOnBackInvokedCallback(
                OnBackInvokedDispatcher.PRIORITY_DEFAULT,
                cb,
            )
        }
    }

    @Suppress("DEPRECATION")
    @Deprecated("Fallback for API 32 devices")
    override fun onBackPressed() {
        val handled = NetSightController.getInstance(applicationContext).handleBackPress()
        if (!handled) {
            super.onBackPressed()
        }
    }

    override fun onDestroy() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            backCallback?.let { cb ->
                runCatching { onBackInvokedDispatcher.unregisterOnBackInvokedCallback(cb) }
            }
            backCallback = null
        }
        super.onDestroy()
    }
}
