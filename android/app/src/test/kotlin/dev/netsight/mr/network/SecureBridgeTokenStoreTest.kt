package dev.netsight.mr.network

import android.content.SharedPreferences
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * In-memory [SharedPreferences] fake for pure-JVM store tests. The production store uses
 * EncryptedSharedPreferences on device; the constructor's prefs override lets the state and
 * validation logic be exercised without Android keystore.
 */
private class FakeSharedPreferences : SharedPreferences {
    val values = mutableMapOf<String, Any?>()

    override fun getAll(): MutableMap<String, *> = values.toMutableMap()

    override fun getString(key: String, defValue: String?): String? = values[key] as? String ?: defValue

    override fun getStringSet(key: String, defValues: MutableSet<String>?): MutableSet<String>? =
        @Suppress("UNCHECKED_CAST")
        (values[key] as? Set<String>)?.toMutableSet() ?: defValues?.toMutableSet()

    override fun getInt(key: String, defValue: Int): Int = values[key] as? Int ?: defValue
    override fun getLong(key: String, defValue: Long): Long = values[key] as? Long ?: defValue
    override fun getFloat(key: String, defValue: Float): Float = values[key] as? Float ?: defValue
    override fun getBoolean(key: String, defValue: Boolean): Boolean = values[key] as? Boolean ?: defValue
    override fun contains(key: String): Boolean = values.containsKey(key)
    override fun edit(): SharedPreferences.Editor = FakeEditor(this)
    override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
    override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}

    private class FakeEditor(private val prefs: FakeSharedPreferences) : SharedPreferences.Editor {
        private val pending = mutableMapOf<String, Any?>()
        private var cleared = false

        override fun putString(key: String, value: String?): SharedPreferences.Editor {
            pending[key] = value; return this
        }

        override fun putStringSet(key: String, values: MutableSet<String>?): SharedPreferences.Editor {
            pending[key] = values?.toSet(); return this
        }

        override fun putInt(key: String, value: Int): SharedPreferences.Editor { pending[key] = value; return this }
        override fun putLong(key: String, value: Long): SharedPreferences.Editor { pending[key] = value; return this }
        override fun putFloat(key: String, value: Float): SharedPreferences.Editor { pending[key] = value; return this }
        override fun putBoolean(key: String, value: Boolean): SharedPreferences.Editor { pending[key] = value; return this }
        override fun remove(key: String): SharedPreferences.Editor { pending.remove(key); return this }
        override fun clear(): SharedPreferences.Editor { cleared = true; return this }

        override fun commit(): Boolean {
            applyChanges()
            return true
        }

        override fun apply() = applyChanges()

        private fun applyChanges() {
            if (cleared) prefs.values.clear()
            prefs.values.putAll(pending)
        }
    }
}

class SecureBridgeTokenStoreTest {

    @Test fun savesAndLoadsSessionWithScopes() {
        val prefs = FakeSharedPreferences()
        val store = SecureBridgeTokenStore(context = null, prefsOverride = prefs)
        val session = StoredBridgeSession(
            baseUrl = "http://127.0.0.1:9477",
            token = "secret-token",
            sessionId = "session-7",
            expiresAt = "2026-12-11T00:00:00Z",
            scopes = listOf("telemetry:read", "host:read"),
        )
        store.save(session)

        // A fresh store instance reads through the prefs override (no memory cache).
        val reloaded = SecureBridgeTokenStore(context = null, prefsOverride = prefs).load()
        assertEquals(session.baseUrl, reloaded?.baseUrl)
        assertEquals(session.token, reloaded?.token)
        assertEquals("session-7", reloaded?.sessionId)
        assertEquals("2026-12-11T00:00:00Z", reloaded?.expiresAt)
        assertEquals(listOf("host:read", "telemetry:read"), reloaded?.scopes)
        assertTrue(prefs.values.containsKey("bridge_session_scopes"))
    }

    @Test fun legacySessionWithoutScopesLoadsAsEmptyScopeList() {
        val prefs = FakeSharedPreferences()
        prefs.values["bridge_base_url"] = "http://127.0.0.1:9477"
        prefs.values["bridge_session_token"] = "legacy-token"
        val reloaded = SecureBridgeTokenStore(context = null, prefsOverride = prefs).load()
        assertEquals("legacy-token", reloaded?.token)
        assertTrue(reloaded?.scopes?.isEmpty() == true)
    }

    @Test fun persistedOriginThatFailsTheContractIsDroppedWithoutThrowing() {
        val prefs = FakeSharedPreferences()
        // Explicit cleartext to a non-loopback host is rejected by computerOrigin.
        prefs.values["bridge_base_url"] = "http://lan-companion.example:9477"
        prefs.values["bridge_session_token"] = "bad-origin-token"
        val store = SecureBridgeTokenStore(context = null, prefsOverride = prefs)

        assertNull(store.load())
        // The corrupt entry is wiped so the next launch starts from the pairing page.
        assertNull(prefs.values["bridge_session_token"])
        assertNull(SecureBridgeTokenStore(context = null, prefsOverride = prefs).load())
    }

    @Test fun persistedOriginWithCredentialsIsDropped() {
        val prefs = FakeSharedPreferences()
        prefs.values["bridge_base_url"] = "https://user:pass@desktop.example"
        prefs.values["bridge_session_token"] = "cred-token"
        assertNull(SecureBridgeTokenStore(context = null, prefsOverride = prefs).load())
    }

    @Test fun clearRemovesPersistedSession() {
        val prefs = FakeSharedPreferences()
        val store = SecureBridgeTokenStore(context = null, prefsOverride = prefs)
        store.save(StoredBridgeSession("http://127.0.0.1:9477", "tok"))
        store.clear()
        assertNull(SecureBridgeTokenStore(context = null, prefsOverride = prefs).load())
    }
}
