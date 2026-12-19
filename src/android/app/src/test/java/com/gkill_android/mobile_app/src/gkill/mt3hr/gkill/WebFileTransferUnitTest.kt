package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

/**
 * WebView とのファイルのやり取り（ファイル選択・ダウンロード）の判定と接続処理。
 *
 * WebChromeClient / DownloadListener が無いと、ファイル選択もダウンロードも
 * 何も起きず、エラーも出ない。接続処理は JVM から実行できないので本文の文字列で検査する
 * （MainActivityUnitTest と同じ方針）。
 */
class WebFileTransferUnitTest {

    // ── ファイル選択の結果 ──

    @Test
    fun chosenFiles_cancelIsNull() {
        assertNull(WebFileTransfer.chosenFiles(false, "content://a", listOf("content://b")))
    }

    @Test
    fun chosenFiles_prefersMultipleSelection() {
        assertEquals(
            listOf("content://b", "content://c"),
            WebFileTransfer.chosenFiles(true, "content://a", listOf("content://b", "content://c"))
        )
    }

    @Test
    fun chosenFiles_singleSelection() {
        assertEquals(listOf("content://a"), WebFileTransfer.chosenFiles(true, "content://a", emptyList()))
    }

    @Test
    fun chosenFiles_nothingChosenIsNull() {
        assertNull(WebFileTransfer.chosenFiles<String>(true, null, emptyList()))
    }

    // ── 保存の画面へ渡す値 ──

    @Test
    fun saveMimeType_keepsTypeAndDropsParameters() {
        assertEquals("application/zip", WebFileTransfer.saveMimeTypeOf("application/zip"))
        assertEquals("text/html", WebFileTransfer.saveMimeTypeOf("text/html; charset=utf-8"))
    }

    @Test
    fun saveMimeType_fallsBackWhenMissingOrMalformed() {
        listOf(null, "", "  ", "zip", "text/", "/html").forEach {
            assertEquals("$it", WebFileTransfer.FALLBACK_MIME_TYPE, WebFileTransfer.saveMimeTypeOf(it))
        }
    }

    @Test
    fun suggestedFileName_prefersPageName() {
        assertEquals("export.zip", WebFileTransfer.suggestedFileNameOf("export.zip", "guessed.bin"))
        assertEquals("guessed.bin", WebFileTransfer.suggestedFileNameOf("  ", "guessed.bin"))
        assertEquals("guessed.bin", WebFileTransfer.suggestedFileNameOf(null, "guessed.bin"))
    }

    @Test
    fun suggestedFileName_dropsPathSeparators() {
        assertEquals("a.txt", WebFileTransfer.suggestedFileNameOf("../../a.txt", "x"))
        assertEquals("b.txt", WebFileTransfer.suggestedFileNameOf("dir\\b.txt", "x"))
        assertEquals("download", WebFileTransfer.suggestedFileNameOf("dir/", "x"))
    }

    // ── 注入するスクリプト ──

    @Test
    fun hookScript_keepsTokenInClosureOnly() {
        val script = WebFileTransfer.downloadHookScript("0123abcd")
        assertTrue(script.contains("const token = '0123abcd';"))
        // window へ出すと、同じページの iframe からもトークン付きで Bridge を呼び出せる
        assertFalse(Regex("""window\.\w+\s*=\s*token""").containsMatchIn(script))
    }

    @Test(expected = IllegalArgumentException::class)
    fun hookScript_rejectsNonHexToken() {
        WebFileTransfer.downloadHookScript("x'; alert(1); '")
    }

    /**
     * クライアントの save_as は click() の直後に revokeObjectURL する。fetch を await の後に始めると
     * blob: の URL がもう解決できず、ダウンロードが必ず失敗する（エラーはトーストだけ）。
     */
    @Test
    fun hookScript_startsFetchBeforeAnyAwait() {
        val script = WebFileTransfer.downloadHookScript("ab")
        val save = script.substring(script.indexOf("function save("))
        val fetchAt = save.indexOf("fetch(url")
        val awaitAt = save.indexOf("await ")
        assertTrue("save の中に fetch が無い", fetchAt >= 0)
        assertTrue("fetch は最初の await より前に同期的に始めること", fetchAt < awaitAt)
    }

    @Test
    fun hookScript_capturesDownloadLinksAndPreventsDefault() {
        val script = WebFileTransfer.downloadHookScript("ab")
        assertTrue(script.contains("closest('a[download]')"))
        assertTrue(script.contains("event.preventDefault()"))
        assertTrue("capture で受け取ること（中の要素の stopPropagation に負けない）", script.contains("}, true);"))
    }

    // ── 接続処理 ──

    /** JavaScript から呼べるメソッドは、どれも最初にトークンを確かめる。 */
    @Test
    fun bridge_everyEntryChecksTokenFirst() {
        val code = codeOf(webFileTransferPath)
        val entries = Regex("""@JavascriptInterface\s+fun (\w+)\([^)]*\)[^{]*\{\s*([^\n]*)""").findAll(code).toList()
        assertEquals("begin / append / finish / fail の4つ", 4, entries.size)
        for (entry in entries) {
            assertTrue(
                "${entry.groupValues[1]} の先頭でトークンを確かめること",
                entry.groupValues[2].startsWith("if (callerToken != expectedToken) return")
            )
        }
    }

    /** 取り消しでもコールバックを呼ぶ。呼ばないと以後ファイル選択が二度と反応しない。 */
    @Test
    fun fileChooser_alwaysAnswersCallback() {
        val code = codeOf(webFileTransferPath)
        assertTrue(code.contains("callback?.onReceiveValue("))
        assertTrue("次の選択が来たら前のほうを取り消しで閉じること", code.contains("pendingFileChooserCallback?.onReceiveValue(null)"))
    }

    @Test
    fun mainActivity_wiresChromeClientDownloadListenerAndHook() {
        val code = codeOf(mainActivityPath)
        assertTrue(code.contains("webView.webChromeClient = fileTransfer.chromeClient"))
        assertTrue(code.contains("webView.addJavascriptInterface(fileTransfer.bridge, WebFileTransfer.BRIDGE_NAME)"))
        assertTrue(code.contains("fileTransfer.onDownloadStart(webView, url, contentDisposition, mimeType)"))
        assertTrue(code.contains("fileTransfer.installDownloadHook(view)"))
    }

    private val mainActivityPath = "src/main/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/MainActivity.kt"
    private val webFileTransferPath = "src/main/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/WebFileTransfer.kt"

    /** コメントを除いた本文（Gradle のユニットテストは作業ディレクトリがモジュールのディレクトリ）。 */
    private fun codeOf(path: String): String {
        val file = File(path)
        assertTrue("見つからない: ${file.absolutePath}", file.isFile)
        return file.readText()
            .replace(Regex("""/\*.*?\*/""", RegexOption.DOT_MATCHES_ALL), "")
            .replace(Regex("""(?m)(^|\s)//.*$"""), "")
    }
}
