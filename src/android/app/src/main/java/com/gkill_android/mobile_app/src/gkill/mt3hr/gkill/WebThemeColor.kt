package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import android.webkit.JavascriptInterface
import android.webkit.WebView

/**
 * ページの `<meta name="theme-color">` の色（通知バー用）と、その data-background の色
 * （ページの背景。ナビゲーションバーの部分用）を受け取り、変わるたびに [onColors] へ渡す。
 *
 * ブラウザや PWA はこの meta を見て通知バーの色を変えるが、WebView は見ない。そのため gkill の設定で
 * ダークテーマにしても通知バーだけ明るい青のまま残る。端末のダークモードに従う values-night も、
 * gkill の設定とは連動しない。そこでページ読み込みのたびに meta の変化を検出するスクリプトを注入する。
 * 色の値はページ側（src/client/classes/theme-color.ts）だけが持ち、Kotlin には書かない。
 *
 * [Bridge] は addJavascriptInterface で WebView の全フレーム（プラグイン本文の iframe を含む）から
 * 見えるので、[WebFileTransfer] と同じく呼ぶたびにトークンを求める。
 */
class WebThemeColor(private val onColors: (statusBar: Int, background: Int) -> Unit) {

    companion object {
        /** addJavascriptInterface に渡す名前。 */
        const val BRIDGE_NAME = "GkillAndroidThemeColor"

        /** `#rrggbb` を不透明な色の値にする。ほかの形は null（色を変えない）。 */
        fun parseColor(text: String): Int? {
            val hex = Regex("^#([0-9A-Fa-f]{6})$").find(text.trim())?.groupValues?.get(1) ?: return null
            return hex.toInt(16) or (0xFF shl 24)
        }

        /** ページへ注入するスクリプト。[token] はクロージャにだけ置く（window に出さない）。 */
        fun observerScript(token: String): String {
            require(Regex("^[0-9a-f]+$").matches(token)) { "token must be hex" }
            return """
            (function () {
              if (window.__gkillAndroidThemeColorHooked) return;
              const bridge = window.$BRIDGE_NAME;
              if (!bridge) return;
              window.__gkillAndroidThemeColorHooked = true;
              const token = '$token';
              let last = '';
              function report() {
                const meta = document.querySelector('meta[name="theme-color"]');
                const color = meta ? meta.content : '';
                const background = (meta && meta.dataset.background) || '';
                if (!color || !background || color + background === last) return;
                last = color + background;
                bridge.report(token, color, background);
              }
              new MutationObserver(report).observe(document.head, {
                subtree: true, childList: true, attributes: true, attributeFilter: ['content', 'data-background']
              });
              report();
            })();
        """.trimIndent()
        }
    }

    private val expectedToken: String = WebFileTransfer.newBridgeToken()

    /** ページ読み込みのたびに呼ぶ（同梱サーバのページだけ）。 */
    fun installObserver(webView: WebView) {
        webView.evaluateJavascript(observerScript(expectedToken), null)
    }

    /** addJavascriptInterface に渡すオブジェクト。トークンが一致しなければ何もしない。 */
    val bridge = Bridge()

    inner class Bridge {
        /** JavaBridge のスレッドで呼ばれる。画面を触る側（[onColors]）がメインスレッドへ移すこと。 */
        @JavascriptInterface
        fun report(callerToken: String, color: String, background: String) {
            if (callerToken != expectedToken) return
            onColors(parseColor(color) ?: return, parseColor(background) ?: return)
        }
    }
}
