package dev.netsight.mr.ui

import android.app.ActivityManager
import android.app.UiModeManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.database.ContentObserver
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import com.pico.spatial.ui.foundation.material.backgroundMaterial
import com.pico.spatial.ui.platform.Material

@Composable
internal fun deviceNeedsSolidControls(): Boolean {
    val context = LocalContext.current.applicationContext
    val power = remember { context.getSystemService(PowerManager::class.java) }
    val modes = remember { context.getSystemService(UiModeManager::class.java) }
    val lowRam = remember { context.getSystemService(ActivityManager::class.java)?.isLowRamDevice == true }
    fun solid(): Boolean {
        val highContrast = Settings.Secure.getInt(context.contentResolver, "high_text_contrast_enabled", 0) == 1
        val enhancedContrast = Build.VERSION.SDK_INT >= 34 && (modes?.contrast ?: 0f) > 0f
        return lowRam || highContrast || enhancedContrast || power?.isPowerSaveMode == true
    }
    val value = remember { mutableStateOf(solid()) }
    DisposableEffect(context) {
        val observer = object : ContentObserver(Handler(Looper.getMainLooper())) {
            override fun onChange(selfChange: Boolean) { value.value = solid() }
        }
        val receiver = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) { value.value = solid() }
        }
        val resolver = context.contentResolver
        resolver.registerContentObserver(Settings.Secure.getUriFor("high_text_contrast_enabled"), false, observer)
        ContextCompat.registerReceiver(context, receiver, IntentFilter(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED),
            ContextCompat.RECEIVER_NOT_EXPORTED)
        val removeContrastListener = if (Build.VERSION.SDK_INT >= 34 && modes != null) {
            val listener = UiModeManager.ContrastChangeListener { value.value = solid() }
            modes.addContrastChangeListener(context.mainExecutor, listener)
            val remove: () -> Unit = { modes.removeContrastChangeListener(listener) }
            remove
        } else ({})
        value.value = solid()
        onDispose {
            removeContrastListener()
            resolver.unregisterContentObserver(observer)
            context.unregisterReceiver(receiver)
        }
    }
    return value.value
}

private val ToolbarShape = RoundedCornerShape(28.dp)

internal fun Modifier.toolbarSurface(solid: Boolean): Modifier {
    if (solid) return clip(ToolbarShape).background(Color(0xFFF1F4EF))
    return shadow(6.dp, ToolbarShape, clip = false)
        .clip(ToolbarShape)
        .backgroundMaterial(true, Material.Thin)
        .drawWithCache {
            val facet = Brush.linearGradient(
                0f to Color(0xD2FFFFFF), .32f to Color(0x9BF9FBF7),
                .68f to Color(0x8CE5EDE5), 1f to Color(0xC8F6F8F2),
                start = Offset.Zero, end = Offset(size.width, size.height),
            )
            val glint = Brush.linearGradient(
                0f to Color(0xF0FFFFFF), .24f to Color(0xADFFFFFF),
                .54f to Color.Transparent, .88f to Color.Transparent, 1f to Color(0x86FFFFFF),
                start = Offset.Zero, end = Offset(size.width, size.height),
            )
            val edge = Stroke(width = 1.4.dp.toPx())
            val radius = CornerRadius(28.dp.toPx())
            onDrawBehind {
                drawRect(facet)
                drawRoundRect(glint, cornerRadius = radius, style = edge)
            }
        }
}
