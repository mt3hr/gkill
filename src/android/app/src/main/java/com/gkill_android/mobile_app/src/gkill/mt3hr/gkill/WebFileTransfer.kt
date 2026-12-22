package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.net.Uri
import android.util.Base64
import android.util.Log
import android.webkit.JavascriptInterface
import android.webkit.URLUtil
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebView
import android.widget.Toast
import androidx.activity.result.ActivityResultLauncher
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import org.json.JSONObject
import java.io.File
import java.io.FileOutputStream
import java.security.SecureRandom
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

/**
 * WebView とのファイルのやり取り（`<input type="file">` の選択と、`<a download>` の保存）。
 *
 * WebView はデフォルトではどちらもしない。WebChromeClient の onShowFileChooser が無いとファイル選択は
 * 押しても何も起きず、DownloadListener が無いとダウンロードは捨てられる（どちらもエラーは出ない）。
 *
 * ダウンロードを WebView の DownloadListener だけで受けないのは、gkill のダウンロードが
 *  - blob: の URL（クライアントの save_as。クリックの直後に revokeObjectURL するので、後から取りに行けない）
 *  - 同梱サーバの URL（ログインのクッキーと、TLS 有効時は自己署名の証明書が要る。端末の DownloadManager では取れない）
 * のどちらかで、どちらも「ページの中で fetch する」以外に中身を読む方法が無いため。そこでページ読み込みのたびに
 * `<a download>` のクリックを検出するフックを注入し、ページの中で読んだ中身を [Bridge] へ渡して、保存先は
 * 端末の「ファイルを作成」画面（SAF）で利用者に選ばせる。
 *
 * [Bridge] は addJavascriptInterface で WebView の全フレームから見えるので、呼ぶたびにトークンを求める。
 * トークンは注入したスクリプトのクロージャにだけ置き、window には出さない。
 *
 * Activity の onCreate で作ること（registerForActivityResult は STARTED より前にしか呼べない）。
 */
class WebFileTransfer(private val activity: AppCompatActivity) {

    companion object {
        /** addJavascriptInterface に渡す名前。 */
        const val BRIDGE_NAME = "GkillAndroidFileTransfer"

        /** ページの中で1回に渡すバイト数（base64 にする前）。大きいと JS ↔ Java の1呼び出しが重くなる。 */
        const val CHUNK_BYTES = 512 * 1024

        /** 保存の画面へ渡す MIME 型のデフォルト値（ページが型を付けなかったとき）。 */
        const val FALLBACK_MIME_TYPE = "application/octet-stream"

        /** Bridge のトークンを作る乱数源。プロセスで1つを使い回す（呼ぶたびに作り直さない）。 */
        private val secureRandom = SecureRandom()

        /** ページに公開した関数を呼べるのが、アプリの注入したスクリプトだけになるようにするトークン（16進）。 */
        fun newBridgeToken(): String = ByteArray(32).also { secureRandom.nextBytes(it) }
            .joinToString("") { "%02x".format(it) }

        /**
         * ファイル選択の画面から返ってきた結果を、onShowFileChooser のコールバックへ渡す形にする。
         *
         * 取り消し（[resultOk] が false）と、選んだものが1つも無いときは null（WebView の決まりで「取り消し」）。
         * 複数選択は ClipData に入り、data には入らないので、[multiple] を先に見る。
         * android.* に触れずユニットテストから検証するため、型を引数にしている。
         */
        fun <T> chosenFiles(resultOk: Boolean, single: T?, multiple: List<T>): List<T>? {
            if (!resultOk) return null
            if (multiple.isNotEmpty()) return multiple
            return single?.let { listOf(it) }
        }

        /** 「ファイルを作成」画面へ渡す MIME 型。空や `type/subtype` の形でないものはデフォルト値にする。 */
        fun saveMimeTypeOf(mimeType: String?): String {
            val trimmed = mimeType?.substringBefore(';')?.trim().orEmpty()
            return if (Regex("""^[\w.+-]+/[\w.+-]+$""").matches(trimmed)) trimmed else FALLBACK_MIME_TYPE
        }

        /**
         * 保存の画面に出すデフォルトのファイル名。ページが付けた名前（`<a download="...">`）を優先し、
         * 無ければ [guessed]（URL やヘッダから推測した名前）を使う。パスの区切りは取り除く
         * （名前は SAF の EXTRA_TITLE に渡すだけでファイルパスには使わないが、念のため）。
         */
        fun suggestedFileNameOf(pageName: String?, guessed: String): String {
            val name = pageName?.trim().takeUnless { it.isNullOrEmpty() } ?: guessed
            return name.substringAfterLast('/').substringAfterLast('\\').ifEmpty { "download" }
        }

        /**
         * ページへ注入するスクリプト。[token] はクロージャにだけ置く（window に出すと、
         * 同じページの iframe からもトークン付きで Bridge を呼び出せてしまう）。
         *
         * クリックを capture で受け取り、デフォルトの動作（WebView では何も起きない）を止めてから、
         * **同期的に** fetch を始める。save_as は click() の直後に revokeObjectURL するので、
         * await を挟んでから fetch すると blob: の URL がもう解決できない。
         */
        fun downloadHookScript(token: String): String {
            // トークンは16進だけ（引用符で囲むだけで JS の文字列になる。org.json はユニットテストで使えない）
            require(Regex("^[0-9a-f]+$").matches(token)) { "token must be hex" }
            return """
            (function () {
              if (window.__gkillAndroidDownloadHooked) return;
              const bridge = window.$BRIDGE_NAME;
              if (!bridge) return;
              window.__gkillAndroidDownloadHooked = true;
              const token = '$token';
              const CHUNK = $CHUNK_BYTES;
              function save(url, name) {
                const response = fetch(url, { credentials: 'same-origin' });
                (async function () {
                  let id = '';
                  try {
                    const res = await response;
                    if (!res.ok) throw new Error('HTTP ' + res.status);
                    const blob = await res.blob();
                    id = bridge.begin(token, name || '', blob.type || res.headers.get('Content-Type') || '', url);
                    if (!id) return;
                    for (let offset = 0; offset < blob.size; offset += CHUNK) {
                      const bytes = new Uint8Array(await blob.slice(offset, offset + CHUNK).arrayBuffer());
                      let binary = '';
                      for (let i = 0; i < bytes.length; i += 0x8000) {
                        binary += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
                      }
                      if (!bridge.append(token, id, btoa(binary))) return;
                    }
                    bridge.finish(token, id);
                  } catch (e) {
                    bridge.fail(token, id, String(e && e.message || e));
                  }
                })();
              }
              document.addEventListener('click', function (event) {
                const target = event.target;
                const anchor = target && target.closest ? target.closest('a[download]') : null;
                if (!anchor || !anchor.href) return;
                const url = new URL(anchor.href, location.href);
                if (url.protocol !== 'blob:' && url.origin !== location.origin) return;
                event.preventDefault();
                save(anchor.href, anchor.getAttribute('download'));
              }, true);
              // DownloadListener（リンク以外から始まったダウンロード）からも同じ処理を使う
              window.__gkillAndroidSave = save;
            })();
        """.trimIndent()
        }
    }

    // ── ファイル選択 ──
    private var pendingFileChooserCallback: ValueCallback<Array<Uri>>? = null

    private val fileChooserLauncher: ActivityResultLauncher<Intent> =
        activity.registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val callback = pendingFileChooserCallback
            pendingFileChooserCallback = null
            val data = result.data
            val multiple = buildList {
                val clip = data?.clipData ?: return@buildList
                for (i in 0 until clip.itemCount) clip.getItemAt(i).uri?.let { add(it) }
            }
            // 取り消しでも必ず1回呼ぶ。呼ばないと、以後その WebView のファイル選択が二度と反応しない
            callback?.onReceiveValue(
                chosenFiles(result.resultCode == Activity.RESULT_OK, data?.data, multiple)?.toTypedArray()
            )
        }

    /** WebView に渡す WebChromeClient。ファイル選択だけを受け持つ。 */
    val chromeClient: WebChromeClient = object : WebChromeClient() {
        override fun onShowFileChooser(
            webView: WebView,
            filePathCallback: ValueCallback<Array<Uri>>,
            fileChooserParams: FileChooserParams
        ): Boolean {
            // 前の選択が返ってこないまま次が来たら、前のほうは取り消しで閉じる（コールバックを呼ばないまま残さない）
            pendingFileChooserCallback?.onReceiveValue(null)
            pendingFileChooserCallback = filePathCallback
            val intent = fileChooserParams.createIntent()
            if (fileChooserParams.mode == FileChooserParams.MODE_OPEN_MULTIPLE) {
                intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true)
            }
            return try {
                fileChooserLauncher.launch(intent)
                true
            } catch (e: ActivityNotFoundException) {
                // false を返すときはコールバックを呼ばない（WebView が取り消しとして扱う）
                pendingFileChooserCallback = null
                Log.w("gkill", "ファイルを選ぶ画面を開けませんでした (${e.javaClass.simpleName})")
                false
            }
        }
    }

    // ── ダウンロード ──
    private val expectedToken: String = newBridgeToken()

    private class PendingDownload(val file: File, val fileName: String, val mimeType: String)

    /** ページから受け取り中・保存先の選択待ちのダウンロード（id → 一時ファイル）。 */
    private val downloads = ConcurrentHashMap<String, PendingDownload>()

    /** 保存先の選択を待っている順。SAF の画面は1度に1つしか開けないので並べる。 */
    private val saveQueue = ArrayDeque<String>()
    private var savingId: String? = null

    private val saveLauncher: ActivityResultLauncher<Intent> =
        activity.registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
            val id = savingId
            savingId = null
            val download = id?.let { downloads.remove(it) }
            val target = result.data?.data
            if (download != null) {
                if (result.resultCode == Activity.RESULT_OK && target != null) {
                    copyToDocument(download, target)
                } else {
                    download.file.delete()
                }
            }
            launchNextSave()
        }

    private fun downloadDir(): File = File(activity.cacheDir, "downloads").apply { mkdirs() }

    /** 前回の起動で残った一時ファイルを消す（保存先を選ぶ前にアプリが終了すると残る）。 */
    fun clearLeftovers() {
        downloadDir().listFiles()?.forEach { it.delete() }
    }

    /** ページ読み込みのたびに呼ぶ（同梱サーバのページだけ）。 */
    fun installDownloadHook(webView: WebView) {
        webView.evaluateJavascript(downloadHookScript(expectedToken), null)
    }

    /**
     * WebView の DownloadListener から呼ぶ。リンクのクリック以外から始まったダウンロードを、
     * フックと同じ処理（ページの中で fetch → Bridge → 保存の画面）へ渡す。
     */
    fun onDownloadStart(webView: WebView, url: String, contentDisposition: String?, mimeType: String?) {
        val name = URLUtil.guessFileName(url, contentDisposition, mimeType)
        webView.evaluateJavascript(
            "window.__gkillAndroidSave && window.__gkillAndroidSave(${JSONObject.quote(url)}, ${JSONObject.quote(name)});",
            null
        )
    }

    /** addJavascriptInterface に渡すオブジェクト。どの呼び出しもトークンが一致しなければ何もしない。 */
    val bridge = Bridge()

    inner class Bridge {
        @JavascriptInterface
        fun begin(callerToken: String, pageName: String, mimeType: String, url: String): String {
            if (callerToken != expectedToken) return ""
            val id = UUID.randomUUID().toString()
            val file = File(downloadDir(), id)
            file.writeBytes(ByteArray(0))
            val guessed = URLUtil.guessFileName(url, null, mimeType)
            downloads[id] = PendingDownload(file, suggestedFileNameOf(pageName, guessed), saveMimeTypeOf(mimeType))
            return id
        }

        @JavascriptInterface
        fun append(callerToken: String, id: String, base64: String): Boolean {
            if (callerToken != expectedToken) return false
            val download = downloads[id] ?: return false
            return try {
                FileOutputStream(download.file, true).use { it.write(Base64.decode(base64, Base64.DEFAULT)) }
                true
            } catch (e: Exception) {
                Log.w("gkill", "ダウンロードの一時ファイルへ書けませんでした (${e.javaClass.simpleName})")
                downloads.remove(id)?.file?.delete()
                showToast("ダウンロードに失敗しました")
                false
            }
        }

        @JavascriptInterface
        fun finish(callerToken: String, id: String) {
            if (callerToken != expectedToken) return
            if (!downloads.containsKey(id)) return
            activity.runOnUiThread {
                saveQueue.addLast(id)
                launchNextSave()
            }
        }

        @JavascriptInterface
        fun fail(callerToken: String, id: String, message: String) {
            if (callerToken != expectedToken) return
            downloads.remove(id)?.file?.delete()
            // 本文（URL やファイル名が入りうる）は端末ログへ残さない（指摘 F-008 と同じ扱い）
            Log.w("gkill", "ダウンロードの読み取りに失敗しました (${message.length} 文字のメッセージ)")
            showToast("ダウンロードに失敗しました")
        }
    }

    private fun launchNextSave() {
        if (savingId != null) return
        while (saveQueue.isNotEmpty()) {
            val id = saveQueue.removeFirst()
            val download = downloads[id] ?: continue
            val intent = Intent(Intent.ACTION_CREATE_DOCUMENT).apply {
                addCategory(Intent.CATEGORY_OPENABLE)
                type = download.mimeType
                putExtra(Intent.EXTRA_TITLE, download.fileName)
            }
            try {
                savingId = id
                saveLauncher.launch(intent)
                return
            } catch (e: ActivityNotFoundException) {
                savingId = null
                downloads.remove(id)?.file?.delete()
                Log.w("gkill", "保存先を選ぶ画面を開けませんでした (${e.javaClass.simpleName})")
                showToast("保存先を選ぶ画面を開けませんでした")
            }
        }
    }

    private fun copyToDocument(download: PendingDownload, target: Uri) {
        Thread {
            try {
                val output = activity.contentResolver.openOutputStream(target, "w")
                    ?: throw IllegalStateException("出力先を開けません")
                output.use { out -> download.file.inputStream().use { it.copyTo(out) } }
                showToast("保存しました: ${download.fileName}")
            } catch (e: Exception) {
                Log.w("gkill", "ダウンロードを保存できませんでした (${e.javaClass.simpleName})")
                showToast("保存できませんでした")
            } finally {
                download.file.delete()
            }
        }.start()
    }

    private fun showToast(text: String) {
        activity.runOnUiThread { Toast.makeText(activity, text, Toast.LENGTH_LONG).show() }
    }
}
