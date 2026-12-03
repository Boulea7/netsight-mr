package dev.netsight.mr.network

import android.content.Context
import android.content.SharedPreferences
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey

data class StoredBridgeSession(
    val baseUrl: String,
    val token: String,
    val sessionId: String = "",
    val expiresAt: String = "",
) {
    override fun toString(): String =
        "StoredBridgeSession(baseUrl=$baseUrl, sessionId=$sessionId, expiresAt=$expiresAt, token=<redacted>)"
}

/**
 * Hardware-backed encrypted credential store for paired netdeck-bridge sessions.
 * Uses AndroidX EncryptedSharedPreferences (AES256-GCM MasterKey) on device and safely falls back
 * to in-memory storage when instantiated without an Android Context in pure JVM unit tests.
 */
class SecureBridgeTokenStore(
    context: Context? = null,
    private val prefsOverride: SharedPreferences? = null,
) {
    private var memoryCache: StoredBridgeSession? = null

    private val encryptedPrefs: SharedPreferences? by lazy {
        if (prefsOverride != null) return@lazy prefsOverride
        val appCtx = context?.applicationContext ?: return@lazy null
        runCatching {
            val masterKey = MasterKey.Builder(appCtx)
                .setKeyScheme(MasterKey.KeyScheme.AES256_GCM)
                .build()
            EncryptedSharedPreferences.create(
                appCtx,
                FILE_NAME,
                masterKey,
                EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
                EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
            )
        }.getOrNull()
    }

    fun load(): StoredBridgeSession? {
        memoryCache?.let { return it }
        val prefs = encryptedPrefs ?: return null
        val url = prefs.getString(KEY_BASE_URL, null)?.trim().orEmpty()
        val token = prefs.getString(KEY_SESSION_TOKEN, null)?.trim().orEmpty()
        if (url.isBlank() || token.isBlank()) return null
        return StoredBridgeSession(
            baseUrl = url,
            token = token,
            sessionId = prefs.getString(KEY_SESSION_ID, "").orEmpty(),
            expiresAt = prefs.getString(KEY_EXPIRES_AT, "").orEmpty(),
        ).also { memoryCache = it }
    }

    fun save(session: StoredBridgeSession) {
        memoryCache = session
        val prefs = encryptedPrefs ?: return
        prefs.edit()
            .putString(KEY_BASE_URL, session.baseUrl.trim())
            .putString(KEY_SESSION_TOKEN, session.token.trim())
            .putString(KEY_SESSION_ID, session.sessionId)
            .putString(KEY_EXPIRES_AT, session.expiresAt)
            .apply()
    }

    fun clear() {
        memoryCache = null
        encryptedPrefs?.edit()?.clear()?.apply()
    }

    companion object {
        private const val FILE_NAME = "netsight_bridge_secure_prefs"
        private const val KEY_BASE_URL = "bridge_base_url"
        private const val KEY_SESSION_TOKEN = "bridge_session_token"
        private const val KEY_SESSION_ID = "bridge_session_id"
        private const val KEY_EXPIRES_AT = "bridge_token_expires_at"
    }
}
