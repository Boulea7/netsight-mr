package dev.netsight.mr.ui

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * T31 B-side guard: the Android panel ships every user-facing string in both English
 * (`values/`) and Simplified Chinese (`values-zh-rCN/`), with matching format placeholders,
 * and every `R.string.panel_*` / `R.string.net_*` reference in the B-owned panel sources
 * resolves to a shipped key.
 *
 * The cross-end three-client key table and `scripts/i18n_check.py` are owned by partition E
 * (docs/I18N_KEYS.md); this JVM test is the Android-local half of the same contract and runs
 * with the rest of `:app:testDebugUnitTest` without device or Robolectric.
 */
class PanelI18nParityTest {

    private data class StringEntry(val name: String, val text: String)

    private fun locateResDir(): File {
        val userDir = File(System.getProperty("user.dir"))
        val candidates = mutableListOf(
            File(userDir, "src/main/res"), // Gradle test working dir: android/app
            File(userDir, "app/src/main/res"),
        )
        var dir: File? = userDir
        repeat(8) {
            val current = dir ?: return@repeat
            candidates += File(current, "android/app/src/main/res")
            candidates += File(current, "app/src/main/res")
            dir = current.parentFile
        }
        return candidates.firstOrNull { File(it, "values/host_panel.xml").isFile }
            ?: error("Cannot locate android/app/src/main/res from user.dir=$userDir")
    }

    private val resDir = locateResDir()
    private val kotlinRoot = File(resDir.parentFile, "kotlin/dev/netsight/mr")

    private val stringEntry = Regex("<string\\s+name=\"([^\"]+)\"[^>]*>(.*?)</string>", RegexOption.DOT_MATCHES_ALL)
    private val placeholder = Regex("%(?:\\d+\\$)?[sd]")

    private fun parseStrings(xmlFile: File): Map<String, String> {
        assertTrue("missing ${xmlFile.path}", xmlFile.isFile)
        val text = xmlFile.readText(Charsets.UTF_8)
        return stringEntry.findAll(text).associate { match ->
            val name = match.groupValues[1]
            val raw = match.groupValues[2]
            val unescaped = raw.replace("&lt;", "<").replace("&gt;", ">")
                .replace("&quot;", "\"").replace("&apos;", "'").replace("&amp;", "&")
            name to unescaped
        }
    }

    private fun placeholders(text: String): List<String> =
        placeholder.findAll(text).map { it.value }.toList().sorted()

    @Test fun hostPanelKeysAreIdenticalInEnglishAndChinese() {
        val en = parseStrings(File(resDir, "values/host_panel.xml"))
        val zh = parseStrings(File(resDir, "values-zh-rCN/host_panel.xml"))
        assertEquals("host_panel key sets must match", en.keys, zh.keys)
        assertTrue("host_panel should ship the full panel key set (was 65 before T31 hints)", en.size >= 70)
        // The T31 inline validation keys must exist in both locales.
        listOf(
            "panel_hint_address",
            "panel_hint_address_invalid",
            "panel_hint_code",
            "panel_hint_code_incomplete",
            "panel_hint_cta_need_fields",
        ).forEach { key ->
            assertTrue("missing EN key $key", en.containsKey(key))
            assertTrue("missing ZH key $key", zh.containsKey(key))
        }
    }

    @Test fun headsetNetworkKeysAreIdenticalInEnglishAndChinese() {
        val en = parseStrings(File(resDir, "values/headset_network.xml"))
        val zh = parseStrings(File(resDir, "values-zh-rCN/headset_network.xml"))
        assertEquals("headset_network key sets must match", en.keys, zh.keys)
        assertTrue(en.size >= 50)
    }

    @Test fun settingsEntryUsesNeutralWordingAcrossLocales() {
        // T05: the unpaired first-run header entry must be neutral "Settings", matching the Web
        // panel's t.settings (not "Connection settings", which describes the page content).
        val en = parseStrings(File(resDir, "values/host_panel.xml"))
        val zh = parseStrings(File(resDir, "values-zh-rCN/host_panel.xml"))
        assertEquals("Settings", en["panel_settings"])
        assertEquals("设置", zh["panel_settings"])
    }

    @Test fun noStringValueIsBlankAndFormatPlaceholdersMatchPerKey() {
        listOf(
            File(resDir, "values/host_panel.xml") to parseStrings(File(resDir, "values/host_panel.xml")),
            File(resDir, "values-zh-rCN/host_panel.xml") to parseStrings(File(resDir, "values-zh-rCN/host_panel.xml")),
            File(resDir, "values/headset_network.xml") to parseStrings(File(resDir, "values/headset_network.xml")),
            File(resDir, "values-zh-rCN/headset_network.xml") to parseStrings(File(resDir, "values-zh-rCN/headset_network.xml")),
        ).forEach { (file, entries) ->
            entries.forEach { (name, value) ->
                assertTrue("${file.name}::$name must not be blank", value.isNotBlank())
            }
        }
        val enHost = parseStrings(File(resDir, "values/host_panel.xml"))
        val zhHost = parseStrings(File(resDir, "values-zh-rCN/host_panel.xml"))
        enHost.keys.forEach { key ->
            assertEquals(
                "placeholder mismatch for host_panel::$key",
                placeholders(enHost.getValue(key)),
                placeholders(zhHost.getValue(key)),
            )
        }
        val enNet = parseStrings(File(resDir, "values/headset_network.xml"))
        val zhNet = parseStrings(File(resDir, "values-zh-rCN/headset_network.xml"))
        enNet.keys.forEach { key ->
            assertEquals(
                "placeholder mismatch for headset_network::$key",
                placeholders(enNet.getValue(key)),
                placeholders(zhNet.getValue(key)),
            )
        }
    }

    @Test fun everyPanelStringReferenceResolvesToAShippedKey() {
        val allKeys = buildMap {
            listOf("values/host_panel.xml", "values-zh-rCN/host_panel.xml",
                "values/headset_network.xml", "values-zh-rCN/headset_network.xml",
                "values/strings.xml", "values-zh-rCN/strings.xml").forEach { rel ->
                val file = File(resDir, rel)
                if (file.isFile) putAll(parseStrings(file))
            }
        }
        val panelSources = listOf(
            "ui/ComputerPanel.kt",
            "ui/PanelController.kt",
            "ui/PanelNavigation.kt",
            "ui/PanelTokens.kt",
            "ui/PanelPairValidation.kt",
            "model/NetSightModels.kt",
            "network/HostMonitor.kt",
            "network/HostSample.kt",
            "network/SecureBridgeTokenStore.kt",
        ).map { File(kotlinRoot, it) }
        val reference = Regex("R\\.string\\.([a-z0-9_]+)")
        val missing = mutableSetOf<String>()
        panelSources.forEach { source ->
            assertTrue("missing source ${source.path}", source.isFile)
            reference.findAll(source.readText(Charsets.UTF_8)).forEach { match ->
                val key = match.groupValues[1]
                if (key.startsWith("panel_") || key.startsWith("net_")) {
                    if (!allKeys.containsKey(key)) missing += "$key (in ${source.name})"
                }
            }
        }
        assertTrue("unresolved panel string references: $missing", missing.isEmpty())
    }

    @Test fun everyPanelDrawableReferenceHasAResourceFile() {
        val resourceBaseNames = resDir.walkTopDown()
            .filter { it.isFile && it.parentFile?.name?.startsWith("drawable") == true }
            .map { it.nameWithoutExtension }
            .toSet()
        val panelSource = File(kotlinRoot, "ui/ComputerPanel.kt")
        val reference = Regex("R\\.drawable\\.([a-z0-9_]+)")
        val missing = reference.findAll(panelSource.readText(Charsets.UTF_8))
            .map { it.groupValues[1] }
            .filter { it.startsWith("panel_") || it == "netsight_mark" }
            .filterNot { it in resourceBaseNames }
            .toSet()
        assertTrue("missing drawable resources: $missing", missing.isEmpty())
        assertTrue("panel drawables should include the T21 icons", resourceBaseNames.containsAll(
            listOf("panel_globe", "panel_chevron_right", "panel_settings_2", "netsight_mark"),
        ))
    }
}
