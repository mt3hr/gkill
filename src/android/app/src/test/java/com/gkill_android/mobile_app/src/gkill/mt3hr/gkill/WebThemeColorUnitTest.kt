package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * ページのテーマの色を通知バーへ伝える処理。
 *
 * つながりが切れても、エラーは出ずに通知バーが明るい青のまま残るだけなので、
 * JVM から実行できない接続処理は本文の文字列で検査する（WebFileTransferUnitTest と同じ方針）。
 */
class WebThemeColorUnitTest {

    private val sourceDir = "src/main/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill"

    @Test
    fun parseColor_readsOpaqueColor() {
        assertEquals(0xFF2672ED.toInt(), WebThemeColor.parseColor("#2672ed"))
        assertEquals(0xFF1D3B66.toInt(), WebThemeColor.parseColor(" #1D3B66 "))
    }

    @Test
    fun parseColor_ignoresOtherForms() {
        listOf("", "#fff", "#2672ed80", "2672ed", "red", "rgb(1,2,3)", "#2672eg").forEach {
            assertNull(it, WebThemeColor.parseColor(it))
        }
    }

    @Test
    fun observerScript_keepsTokenInsideClosureAndWatchesMeta() {
        val script = WebThemeColor.observerScript("0a1b")
        assertTrue(script.contains("const token = '0a1b';"))
        assertEquals("トークンを window へ出していない", 1, Regex("0a1b").findAll(script).count())
        assertTrue(script.contains("""meta[name="theme-color"]"""))
        assertTrue("後からの変更も伝える", script.contains("new MutationObserver(report)"))
        assertTrue("ナビゲーションバーの部分に使う背景色も伝える", script.contains("meta.dataset.background"))
        assertThrows(IllegalArgumentException::class.java) { WebThemeColor.observerScript("'; alert(1); '") }
    }

    @Test
    fun bridge_checksTokenFirst() {
        val code = File("$sourceDir/WebThemeColor.kt").readText()
        val entries = Regex("""@JavascriptInterface\s+fun (\w+)\([^)]*\)[^{]*\{\s*([^\n]+)""").findAll(code).toList()
        assertEquals(listOf("report"), entries.map { it.groupValues[1] })
        assertTrue(entries.single().groupValues[2].startsWith("if (callerToken != expectedToken) return"))
    }

    @Test
    fun mainActivity_connectsThemeColorToSystemBars() {
        val code = File("$sourceDir/MainActivity.kt").readText()
        assertTrue(code.contains("webView.addJavascriptInterface(themeColor.bridge, WebThemeColor.BRIDGE_NAME)"))
        assertTrue("ページを読み込むたびに入れ直す", code.contains("themeColor.installObserver(view)"))
        // API 35 以上は背景の View、34 以下はウィンドウの色。どちらかを外すと、そのバージョンの端末だけ色が変わらない
        assertTrue(code.contains("findViewById<View>(R.id.status_bar_background).setBackgroundColor(statusBar)"))
        assertTrue(code.contains("findViewById<View>(R.id.root_layout).setBackgroundColor(background)"))
        assertTrue(code.contains("window.statusBarColor = statusBar"))
        assertTrue(code.contains("window.navigationBarColor = background"))
        assertTrue("次の起動のために保存する", code.contains("saveSystemBarColors(statusBar, background)"))
        val onCreate = code.substringAfter("override fun onCreate(").substringBefore("override fun onResume(")
        assertTrue("起動直後に、保存した色で塗る", onCreate.contains("paintSavedSystemBarColors()"))
    }
}
