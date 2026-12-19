package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import org.junit.Assert.*
import org.junit.Test
import org.w3c.dom.Element
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory

/**
 * `src/main/res/values`（デフォルト = 日本語）と `values-xx` の `strings.xml` の7言語セットが揃っていることの検査。
 * Android のリソース解決はキーが欠けても例外を出さず気づかないうちにデフォルト言語の文言になるので、ここでしか防げない。
 *
 * Wear OS の phone_companion / watch_app にも同じ形のテストがある（Gradle のプロジェクトが別なので共有はしない）。
 * 以前は起動待ちの画面とトーストの文字が Kotlin とレイアウトに日本語で直書きで、どの言語の端末でも日本語が出ていた。
 */
class StringsParityTest {

    private data class Entry(val value: String, val translatable: Boolean)

    private companion object {
        /** デフォルト values/（ja）以外に置く翻訳。gkill 本体の src/locales と同じ7言語。 */
        val EXPECTED_LOCALES = setOf("en", "zh", "ko", "es", "fr", "de")

        /** 言語修飾子のディレクトリ。values-night 等の非言語修飾子は対象外。 */
        val LANG_DIR = Regex("""^values-([a-z]{2})(-r[A-Z]{2})?$""")

        /** `%1$s` / `%s` / `%d` 等。`%%` は別扱い。 */
        val PLACEHOLDER = Regex("""%(\d+\$)?[sd]""")

        /** 日本語の文字（ひらがな・カタカナ・漢字）。訳のファイルに残っていれば訳し漏れ。 */
        val JAPANESE = Regex("""[\u3040-\u30FF\u4E00-\u9FFF]""")
    }

    /** Gradle の単体テストはモジュールのディレクトリで実行されるので相対パスで届く。念のため親からも探す。 */
    private val resDir: File by lazy {
        val candidates = listOf("src/main/res", "app/src/main/res")
        candidates.map { File(it) }.firstOrNull { File(it, "values/strings.xml").isFile }
            ?: throw AssertionError("strings.xml not found from user.dir=${System.getProperty("user.dir")}")
    }

    private val defaultStrings: Map<String, Entry> by lazy { load(File(resDir, "values/strings.xml")) }

    private val localeStrings: Map<String, Map<String, Entry>> by lazy {
        resDir.listFiles()!!
            .filter { it.isDirectory && LANG_DIR.matches(it.name) }
            .associate { dir -> dir.name.removePrefix("values-") to load(File(dir, "strings.xml")) }
    }

    private fun load(file: File): Map<String, Entry> {
        assertTrue("missing ${file.path}", file.isFile)
        val doc = DocumentBuilderFactory.newInstance().newDocumentBuilder().parse(file)
        val nodes = doc.getElementsByTagName("string")
        val out = LinkedHashMap<String, Entry>()
        for (i in 0 until nodes.length) {
            val el = nodes.item(i) as Element
            val name = el.getAttribute("name")
            assertFalse("duplicate key '$name' in ${file.path}", out.containsKey(name))
            out[name] = Entry(el.textContent, el.getAttribute("translatable") != "false")
        }
        return out
    }

    private fun translatableKeys(m: Map<String, Entry>): Set<String> =
        m.filterValues { it.translatable }.keys

    @Test
    fun localeDirectories_areExactlyTheSixTranslations() {
        assertEquals(EXPECTED_LOCALES, localeStrings.keys)
    }

    @Test
    fun everyLocale_hasExactlyTheTranslatableKeysOfDefault() {
        val expected = translatableKeys(defaultStrings)
        assertTrue("default strings.xml has no translatable keys", expected.isNotEmpty())
        for ((locale, strings) in localeStrings) {
            val missing = expected - strings.keys
            val extra = strings.keys - expected
            assertTrue("values-$locale: missing=$missing extra=$extra", missing.isEmpty() && extra.isEmpty())
        }
    }

    @Test
    fun nonTranslatableKeys_areNotRepeatedInLocales() {
        val fixed = defaultStrings.filterValues { !it.translatable }.keys
        assertTrue("expected app_name to be translatable=false", "app_name" in fixed)
        for ((locale, strings) in localeStrings) {
            val leaked = fixed.intersect(strings.keys)
            assertTrue("values-$locale repeats non-translatable keys $leaked", leaked.isEmpty())
        }
    }

    @Test
    fun noValueIsBlank() {
        val all = mapOf("values" to defaultStrings) + localeStrings.mapKeys { "values-${it.key}" }
        for ((dir, strings) in all) {
            for ((key, entry) in strings) {
                assertTrue("$dir/$key is blank", entry.value.isNotBlank())
            }
        }
    }

    @Test
    fun translations_haveNoJapaneseLeftOver() {
        // 中国語は漢字を使うので外す（ひらがな・カタカナだけを見ても、日本語の文のコピーは検出できる）
        val kana = Regex("""[\u3040-\u30FF]""")
        for ((locale, strings) in localeStrings) {
            val pattern = if (locale == "zh") kana else JAPANESE
            for ((key, entry) in strings) {
                assertFalse("values-$locale/$key still has Japanese: ${entry.value}", pattern.containsMatchIn(entry.value))
            }
        }
    }

    @Test
    fun placeholders_matchDefaultInEveryLocale() {
        for ((locale, strings) in localeStrings) {
            for ((key, entry) in strings) {
                val expected = PLACEHOLDER.findAll(defaultStrings.getValue(key).value).map { it.value }.sorted().toList()
                val actual = PLACEHOLDER.findAll(entry.value).map { it.value }.sorted().toList()
                assertEquals("values-$locale/$key placeholders differ from default", expected, actual)
                // 位置指定なしの %s が2つ以上あると aapt2 が拒否する
                val unpositioned = actual.count { !it.contains("$") }
                assertTrue("values-$locale/$key has $unpositioned unpositioned placeholders", unpositioned <= 1)
            }
        }
    }

    @Test
    fun values_haveNoUnescapedQuotesOrLonePercent() {
        // aapt2 は assemble でしか実行されず test ではエラーにならないので、ここで先に検出する。
        val all = mapOf("values" to defaultStrings) + localeStrings.mapKeys { "values-${it.key}" }
        val unescapedApos = Regex("""(?<!\\)'""")
        val unescapedQuote = Regex("""(?<!\\)"""")
        val lonePercent = Regex("""(?<!%)%(?![\d%sd])""")
        for ((dir, strings) in all) {
            for ((key, entry) in strings) {
                val v = entry.value
                val wrapped = v.length >= 2 && v.startsWith("\"") && v.endsWith("\"")
                if (!wrapped) {
                    assertFalse("$dir/$key has unescaped ' (write \\')", unescapedApos.containsMatchIn(v))
                    assertFalse("$dir/$key has unescaped \" (write \\\")", unescapedQuote.containsMatchIn(v))
                }
                assertFalse("$dir/$key has a lone % (write %% or a placeholder)", lonePercent.containsMatchIn(v))
            }
        }
    }

    @Test
    fun layoutsAndActivity_doNotHardCodeJapanese() {
        // 画面に出る文字を直書きに戻さない。ログ（Log.x）とコメントの日本語は対象外。
        val main = resDir.parentFile!!
        val layouts = listOf("res/layout/activity_main.xml", "res/layout-sw600dp/activity_main.xml")
        for (path in layouts) {
            val text = File(main, path).readText()
            val hardCoded = Regex("""android:text="([^"@]*)"""").findAll(text).map { it.groupValues[1] }
                .filter { JAPANESE.containsMatchIn(it) }.toList()
            assertTrue("$path has hard-coded Japanese text: $hardCoded", hardCoded.isEmpty())
        }
        val activity = File(main, "java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/MainActivity.kt").readText()
        val toastWithLiteral = Regex("""Toast\.makeText\(\s*this,\s*"([^"]*)"""").findAll(activity)
            .map { it.groupValues[1] }.filter { JAPANESE.containsMatchIn(it) }.toList()
        assertTrue("MainActivity shows Japanese toasts directly: $toastWithLiteral", toastWithLiteral.isEmpty())
    }
}
