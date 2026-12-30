package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import android.Manifest
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.net.http.SslError
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.Settings
import android.util.Log
import android.view.View
import android.view.ViewGroup
import android.webkit.SslErrorHandler
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.LinearLayout
import android.widget.Toast
import androidx.activity.OnBackPressedCallback
import androidx.appcompat.app.AlertDialog
import androidx.appcompat.app.AppCompatActivity
import androidx.core.app.ActivityCompat
import androidx.core.content.ContextCompat
import androidx.core.content.edit
import androidx.core.graphics.ColorUtils
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.updateLayoutParams
import com.google.android.material.button.MaterialButton
import java.io.File
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.TimeUnit

class MainActivity : AppCompatActivity() {
    // WebViewはonCreateで一度だけ取得して設定を済ませる。
    // 使う場所ごとにfindViewByIdすると、設定漏れのインスタンスが生まれる。
    private lateinit var webView: WebView

    // ファイル選択とダウンロード（WebView はデフォルトではどちらもしない）。onCreate で作る
    private lateinit var fileTransfer: WebFileTransfer

    // ページのテーマの色（ライト・ダーク）を、通知バーとナビゲーションバーの部分へ伝える
    private val themeColor = WebThemeColor { statusBar, background ->
        runOnUiThread {
            paintSystemBars(statusBar, background)
            saveSystemBarColors(statusBar, background)
        }
    }

    private var gkillServerProcess: Process? = null

    /** 出しているあいだの、パスワードを決め直す利用者を選ぶダイアログ。 */
    private var passwordSetupDialog: AlertDialog? = null

    companion object {
        private const val STORAGE_PERMISSION_REQUEST = 1001

        /**
         * gkill のデータの保存先（gkill_server の --gkill_home_dir）。
         *
         * ここには全Kyouのデータベースに加えて、パスワードハッシュとリセットトークンを持つ
         * アカウントDB、ログ、TLSの秘密鍵が入る。共有ストレージなので、全ファイルアクセス権を
         * 持つ他アプリ、USB/MTP接続、ファイラーアプリのいずれからも中身が読める。
         * マニフェストの allowBackup=false もこの保存先には適用されない。
         *
         * 2026-08-03 にアプリ専用領域（filesDir/gkill）へ移したが、2026-09-24 にここへ戻した。
         * 共有ストレージへ書くので、権限が許可されるまでサーバを起動しない。
         */
        const val GKILL_HOME = "/sdcard/gkill"

        /** 2026-08-03〜2026-09-24 のバージョンがデータを置いていたアプリ専用領域（filesDir 配下）の名前。 */
        const val APP_PRIVATE_HOME_NAME = "gkill"

        /** アプリ専用領域から [GKILL_HOME] へ複製するときの一時ディレクトリのサフィックス。 */
        const val MIGRATION_STAGING_SUFFIX = ".migrating"

        /**
         * gkill_server が起動するたびに標準出力へ出す、WebView で開くURLの行のプレフィックス。
         *
         * URL はサーバが ServerConfig（ENABLE_THIS_DEVICE の行の ADDRESS / ENABLE_TLS）から
         * `<http|https>://localhost:<ポート>` の形で組み立てる（close.go の PrintStartedMessage）。
         * ここで取得した URL だけが画面のアドレスになり、
         * Kotlin 側にポートやスキームを持たない。サーバ設定を保存するとサーバは内部で作り直され、
         * この行をもう一度出す。
         */
        const val SERVER_URL_LINE_PREFIX = "Access your record space at : "

        /** 前回取得したサーバURLを保存する SharedPreferences の名前とキー。 */
        private const val PREFS_NAME = "gkill_server"
        private const val PREF_LAST_SERVER_URL = "last_server_url"

        /** 最後に起動したサーバに、パスワードが未設定の利用者がいたか。 */
        private const val PREF_PASSWORD_SETUP_PENDING = "password_setup_pending"

        /** 最後に表示したテーマの通知バーとページの背景の色。ページが表示されるまでの起動画面で使う。 */
        private const val PREF_STATUS_BAR_COLOR = "status_bar_color"
        private const val PREF_PAGE_BACKGROUND_COLOR = "page_background_color"

        /** 既存サーバの応答を確かめる先行プローブの接続タイムアウト(ms)。 */
        const val PROBE_TIMEOUT_MS = 300

        /** 起動待ちループでの1回ぶんのソケット接続タイムアウト(ms)。 */
        const val SERVER_CONNECT_TIMEOUT_MS = 500

        /** 起動待ちループのリトライ間隔(ms)。 */
        const val RETRY_INTERVAL_MS = 500L

        /** 起動待ちループの試行回数（500ms × 60 = 最大30秒）。 */
        const val SERVER_CONNECT_ATTEMPTS = 60

        /** プロセスを起動してから URL の行が出るまで待つ上限(ms)。超えたら知らせる。 */
        const val SERVER_URL_WAIT_MS = 60_000L

        /**
         * gkill_server の起動引数を組み立てる。
         *
         * --address と --disable_tls は渡さない。どちらも設定DBを書き換えない実行時上書きで、
         * 渡すと設定画面の待受アドレスと TLS が Android でだけ反映されなくなる（2026-09-24 まで渡していた）。
         * companion に切り出しているのはユニットテストから引数を検証できるようにするため。
         */
        fun buildGkillServerArgs(binaryPath: String, gkillHomePath: String): List<String> =
            listOf(
                binaryPath,
                "--gkill_home_dir", gkillHomePath,
                "--log", "debug"
            )

        /**
         * サーバを起動する前にデータの形を移行する gkill_server migrate の引数を組み立てる（ADR-0224）。
         *
         * 移行が済んでいないデータではサーバが起動を拒否するので、APK が起動のたびにこれを呼ぶ。
         * やることが無ければ何もせずに成功するので、毎回呼んでよい。
         * --address と --disable_tls は渡さない（サーバの起動引数と同じ理由）。
         */
        fun buildGkillMigrateArgs(binaryPath: String, gkillHomePath: String): List<String> =
            listOf(
                binaryPath,
                "--gkill_home_dir", gkillHomePath,
                "--log", "debug",
                "migrate"
            )

        /**
         * パスワードを決める画面の URL を発行し直す gkill_server reset_password の引数を組み立てる（ADR-1106）。
         *
         * サーバを動かしたまま実行してよい。利用者 ID が `-` で始まってもオプションと取り違えないよう `--` の後に置く。
         * --address と --disable_tls は渡さない（サーバの起動引数と同じ理由）。
         */
        fun buildGkillResetPasswordArgs(binaryPath: String, gkillHomePath: String, userId: String): List<String> =
            listOf(
                binaryPath,
                "--gkill_home_dir", gkillHomePath,
                "--log", "debug",
                "reset_password", "--", userId
            )

        /**
         * migrate を実行している間は true。Activity が作り直されると、新しい Activity の起動経路が
         * killExistingGkillServer で gkill_server の名前を持つプロセスを kill -9 するが、ps の行では
         * migrate とサーバを見分けられない。移行の途中で終了させないよう、終わるまで待たせる。
         * プロセス単位の値なので companion に置く。
         */
        val migrateRunning = AtomicBoolean(false)

        /**
         * 標準出力の1行がサーバURLの行なら、その URL を返す。
         * http / https でループバックのホストを指す URL だけを受け付ける。サーバは常に localhost で
         * 知らせるので、それ以外は使えない行として無視する（例: ADDRESS をポートだけの "9999" にすると
         * サーバは "http://localhost9999" を出す。これを開くと名前解決に失敗するだけで原因が見えない）。
         */
        fun parseServerUrlLine(line: String): String? {
            if (!line.startsWith(SERVER_URL_LINE_PREFIX)) return null
            val url = line.removePrefix(SERVER_URL_LINE_PREFIX).trim()
            val uri = try {
                URI(url)
            } catch (_: Exception) {
                return null
            }
            val scheme = uri.scheme?.lowercase()
            if (scheme != "http" && scheme != "https") return null
            if (!isLoopbackHost(uri.host)) return null
            return url
        }

        /** URL のポート。明示が無ければスキームのデフォルト（http=80 / https=443）。解析できなければ null。 */
        fun serverPortOf(url: String): Int? {
            val uri = try {
                URI(url)
            } catch (_: Exception) {
                return null
            }
            if (uri.port != -1) return uri.port
            return when (uri.scheme?.lowercase()) {
                "http" -> 80
                "https" -> 443
                else -> null
            }
        }

        /**
         * 2つの URL が同じオリジン（スキーム・ホスト・ポート）か。パスは見ない。
         * WebView が開いているページを、同じサーバのURLが再通知されただけで開き直さないために使う。
         */
        fun isSameServerOrigin(current: String?, target: String): Boolean {
            if (current == null) return false
            val a = try {
                URI(current)
            } catch (_: Exception) {
                return false
            }
            val b = try {
                URI(target)
            } catch (_: Exception) {
                return false
            }
            return a.scheme.equals(b.scheme, ignoreCase = true) &&
                a.host.equals(b.host, ignoreCase = true) &&
                serverPortOf(current) == serverPortOf(target)
        }

        /** 同梱サーバとみなすループバックのホスト名か。 */
        fun isLoopbackHost(host: String?): Boolean =
            when (host?.lowercase()) {
                "localhost", "127.0.0.1", "::1", "[::1]" -> true
                else -> false
            }

        /**
         * 証明書のエラーが出た [url] を、検証せずに通してよいか。
         *
         * ServerConfig で TLS を有効にすると、同梱サーバは自己署名の証明書で https を返す。
         * ループバックの同梱サーバに限って通す。ループバックへの http はサーバを認証せずに
         * 受け入れているので、ここで証明書を検証しなくても守りは弱くならない。
         * それ以外（外部のサイト）と、ホストを取り出せない URL は止める。
         *
         * ホストの判定に要るのは scheme://authority だけなので、そこだけ切り出してから解析する
         * （パスやクエリに URI が受け付けない文字が混ざっていても、ホストで判定できるようにするため）。
         * companion に置いているのは android.* に触れずユニットテストから検証するため
         * （WebViewClient の onReceivedSslError はこれを呼ぶだけ）。
         */
        fun shouldProceedOnSslError(url: String?): Boolean {
            if (url.isNullOrEmpty()) return false
            val origin = Regex("""^[^:/?#]+://[^/?#]*""").find(url)?.value ?: return false
            val host = try {
                URI(origin).host
            } catch (_: Exception) {
                return false
            }
            return isLoopbackHost(host)
        }

        /** `ps -A` の1行が gkill_server のプロセスか（同梱の実体は libgkill_server.so なので名前で見分けられる）。 */
        fun isGkillServerProcessLine(line: String): Boolean = line.contains("gkill_server")

        /**
         * `ps -A` の1行から PID を取り出す。列は空白区切りで、1列目が USER・2列目が PID。
         * 列が足りなければ null。
         */
        fun parsePsLinePid(line: String): String? {
            val parts = line.trim().split(Regex("\\s+"))
            return if (parts.size >= 2) parts[1] else null
        }

        /** [decideStorageGate] の結果。[startServerWhenStorageAccessible] がこれに従って動く。 */
        enum class StorageGateDecision {
            /** 起動を始めている。何もしない。 */
            ALREADY_STARTED,

            /** 共有ストレージへ書ける。サーバを起動する。 */
            START_SERVER,

            /** 権限が無く、要求画面はまだ自動で出していない。権限待ちの画面にして要求画面を出す。 */
            REQUEST_ACCESS,

            /** 権限が無く、要求画面は自動で出した後。権限待ちの画面にするだけで、要求画面は出さない。 */
            WAIT_FOR_ACCESS
        }

        /**
         * 共有ストレージの権限を見て、サーバを起動するか・権限を求めるかを決める。
         *
         * 権限なしで起動すると gkill_server がデータの保存先を作れず起動に失敗する。
         * 権限の要求画面は最初の1回だけ自動で出し、以後は画面のボタンから出し直す
         * （[accessRequested] が true なら [StorageGateDecision.WAIT_FOR_ACCESS]）。
         * onResume のたびに出すと、設定画面から許可せずに戻るたびに設定画面へ送り返され、
         * アプリから抜けられなくなる。
         * companion に置いているのは、Activity の状態を持たずにこの判断をユニットテストから検証するため。
         */
        fun decideStorageGate(
            serverStartRequested: Boolean,
            hasStorageAccess: Boolean,
            accessRequested: Boolean
        ): StorageGateDecision =
            when {
                serverStartRequested -> StorageGateDecision.ALREADY_STARTED
                hasStorageAccess -> StorageGateDecision.START_SERVER
                !accessRequested -> StorageGateDecision.REQUEST_ACCESS
                else -> StorageGateDecision.WAIT_FOR_ACCESS
            }

        /** [copyAppPrivateHomeIfNeeded] の結果。 */
        enum class HomeMigrationResult {
            /** アプリ専用領域に中身が無い。何もしていない。 */
            NO_SOURCE,

            /** [GKILL_HOME] に中身がある。そちらを使い、何もしていない（アプリ専用領域は残したまま）。 */
            TARGET_IN_USE,

            /** アプリ専用領域の中身を [GKILL_HOME] へ複製した（複製元は残したまま）。 */
            COPIED
        }

        /**
         * アプリ専用領域にデータを置いていたバージョンから更新した端末のために、
         * [target]（[GKILL_HOME]）が無いか空のときだけ [source] の中身を複製する。
         *
         * [target] に中身があればそちらを使い、何もしない。そのバージョンへ移行したときの
         * 古い複製が [target] に残っている端末では、専用領域にしか無い記録が見えなくなるが、
         * [target] のほうを使う方針なので上書きも退避もしない。複製元はどの場合も消さない。
         *
         * 複製は一時ディレクトリへ行い、終わってから [target] へリネームする。直接複製すると、
         * 途中で失敗した中途半端な [target] が次回の起動で「中身あり」と見なされ、
         * 以後二度と複製されず、そのまま正しいデータとして使われてしまう。一時ディレクトリが前回の失敗で
         * 残っていても、複製元は変わっていないので上書きで続きから埋めればよい。
         *
         * companion に置いているのは android.* に触れずユニットテストから検証するため。
         * 失敗は例外で返す。呼び出し側は、失敗したままサーバを起動してはいけない
         * （gkill_server が空の [target] を作り、次回から TARGET_IN_USE になる）。
         */
        fun copyAppPrivateHomeIfNeeded(source: File, target: File): HomeMigrationResult {
            if (!source.hasEntries()) return HomeMigrationResult.NO_SOURCE
            if (target.hasEntries()) return HomeMigrationResult.TARGET_IN_USE
            if (target.exists() && !target.isDirectory) {
                // 同名のファイルがある。利用者のものかもしれないので消さずに止める
                throw IOException("データ保存先のフォルダと同名のファイルがあります")
            }
            val staging = File(target.path + MIGRATION_STAGING_SUFFIX)
            source.copyRecursively(staging, overwrite = true)
            // ここに来る target は空のディレクトリか存在しないかのどちらか。
            // delete() は空でないディレクトリを消さないので、中身まで消すことはない
            if (target.exists() && !target.delete()) {
                throw IOException("空のデータ保存先を削除できませんでした")
            }
            if (!staging.renameTo(target)) {
                throw IOException("複製したデータのフォルダを保存先の名前へ変更できませんでした")
            }
            return HomeMigrationResult.COPIED
        }

        private fun File.hasEntries(): Boolean = isDirectory && (list()?.isNotEmpty() == true)
    }

    /**
     * gkill_server の起動を始めたか。onResume と権限要求の結果の両方から
     * [startServerWhenStorageAccessible] が呼ばれるので、二重起動を防ぐ。
     */
    private var serverStartRequested = false

    /** この Activity で権限の要求画面を自動で一度出したか。 */
    private var storageAccessRequested = false

    /**
     * アプリ専用領域に以前のバージョンのデータがあれば [GKILL_HOME] へ複製する。
     *
     * 失敗したら false を返す。このときサーバを起動してはいけない（[copyAppPrivateHomeIfNeeded]）。
     * ログにパスと例外の文言を載せないのは F-008 の方針（環境情報を logcat へ出さない）に合わせるため。
     */
    private fun migrateAppPrivateHome(target: File): Boolean {
        return try {
            when (copyAppPrivateHomeIfNeeded(File(filesDir, APP_PRIVATE_HOME_NAME), target)) {
                HomeMigrationResult.NO_SOURCE -> Unit
                HomeMigrationResult.TARGET_IN_USE -> Log.w(
                    "gkill",
                    "アプリ専用領域に旧バージョンのデータが残っていますが、保存先に既存データがあるため、そちらを使用します"
                )
                HomeMigrationResult.COPIED -> Log.i(
                    "gkill",
                    "アプリ専用領域のデータを保存先へ複製しました（複製元は残してあります）"
                )
            }
            true
        } catch (e: Exception) {
            Log.e("gkill", "アプリ専用領域から保存先への複製に失敗しました (${e.javaClass.simpleName})")
            false
        }
    }

    /**
     * サーバが URL の行を出したときに呼ばれる。起動時のほか、画面の設定からサーバ設定を保存して
     * サーバが内部で作り直されたときにも出るので、待受アドレスや TLS を変えればここで新しい URL が届く。
     *
     * 呼ばれるのは標準出力の読み取りスレッドで、そこは出力を読み続けなければならない
     * （止めるとバッファが詰まってサーバが止まる）ので、待受の確認は別スレッドで行う。
     */
    private fun onServerUrlAnnounced(url: String, process: Process) {
        Log.i("gkill", "サーバーURL検出: $url")
        saveLastServerUrl(url)
        Thread { openWhenReachable(url, process) }.start()
    }

    /**
     * [url] のポートが応答するまで待ってから WebView で開く。
     *
     * URL の行は待ち受けを始める前に出るので、行を見つけただけでは開けるとは限らない。
     * [process] が終了したら待つのをやめる（待受に失敗して終了したのに、同じポートの別物を開かないため）。
     * 既に動いているサーバを使い回すときは起動したプロセスが無いので null。
     */
    private fun openWhenReachable(url: String, process: Process?) {
        val port = serverPortOf(url)
        if (port == null) {
            Log.w("gkill", "サーバーURLからポートを取り出せません: $url")
            return
        }
        if (waitForPort(port, process)) {
            runOnUiThread { showServerPage(url) }
            return
        }
        if (process != null && !process.isAlive) return
        runOnUiThread {
            Toast.makeText(this, getString(R.string.toast_server_start_failed), Toast.LENGTH_LONG).show()
        }
    }

    /** [port] が応答するまで待つ。[process] が終了したか、待つ上限を超えたら false。 */
    private fun waitForPort(port: Int, process: Process?): Boolean {
        for (i in 1..SERVER_CONNECT_ATTEMPTS) {
            if (process != null && !process.isAlive) return false
            if (isPortOpen(port, SERVER_CONNECT_TIMEOUT_MS)) return true
            Thread.sleep(RETRY_INTERVAL_MS)
        }
        return false
    }

    /**
     * パスワードが未設定の利用者がいるとサーバが知らせたときに呼ばれる。画面を開けるようになってから、
     * 利用者を選ぶダイアログを出す（ADR-1106）。
     *
     * 標準出力の読み取りスレッドから呼ばれるので、待つのは別スレッドで行う（[onServerUrlAnnounced] と同じ）。
     */
    private fun onPasswordSetupRequired(request: PasswordSetupRequest, process: Process) {
        savePasswordSetupPending(true)
        val port = serverPortOf(request.serverUrl) ?: return
        Thread {
            if (waitForPort(port, process)) {
                runOnUiThread { showPasswordSetupDialog(request) }
            }
        }.start()
    }

    /**
     * パスワードを決め直す利用者を選ぶダイアログを出す。選ぶと、その利用者のパスワードを決める画面を開く。
     * 1人ぶんで閉じる。残りの利用者のぶんは、次に起動したときにサーバがもう一度知らせる。
     */
    private fun showPasswordSetupDialog(request: PasswordSetupRequest) {
        if (isFinishing || isDestroyed) return
        passwordSetupDialog?.dismiss()
        val content = layoutInflater.inflate(R.layout.dialog_password_setup, null)
        val dialog = AlertDialog.Builder(this)
            .setTitle(R.string.password_setup_title)
            .setView(content)
            .setNegativeButton(R.string.password_setup_later, null)
            .create()
        // 外側に触れただけで閉じると、次に起動するまで URL を開く手段が無くなる
        dialog.setCanceledOnTouchOutside(false)
        val accountsLayout = content.findViewById<LinearLayout>(R.id.password_setup_accounts)
        for (account in request.accounts) {
            val button = MaterialButton(this, null, com.google.android.material.R.attr.materialButtonOutlinedStyle)
            button.text = account.userId
            button.setOnClickListener {
                dialog.dismiss()
                openPasswordSetupPage(account, request.serverUrl)
            }
            accountsLayout.addView(
                button,
                LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT)
            )
        }
        passwordSetupDialog = dialog
        dialog.show()
    }

    /** [account] のパスワードを決める画面を開く。URL の期限が切れていれば、発行し直してから開く。 */
    private fun openPasswordSetupPage(account: PasswordSetupAccount, serverUrl: String) {
        if (account.url != null) {
            webView.loadUrl(account.url)
            return
        }
        Thread {
            val url = reissuePasswordSetupUrl(account.userId, serverUrl)
            runOnUiThread {
                if (isFinishing || isDestroyed) return@runOnUiThread
                if (url != null) {
                    webView.loadUrl(url)
                } else {
                    Toast.makeText(this, getString(R.string.toast_password_setup_failed), Toast.LENGTH_LONG).show()
                }
            }
        }.start()
    }

    /**
     * gkill_server reset_password を実行して、パスワードを決める画面の URL を返す。失敗したら null。
     * 出力にはリセットトークンが入るので、失敗しても logcat へ出さない。
     */
    private fun reissuePasswordSetupUrl(userId: String, serverUrl: String): String? {
        return try {
            val pb = ProcessBuilder(buildGkillResetPasswordArgs(serverBinary().absolutePath, GKILL_HOME, userId))
            pb.environment()["HOME"] = serverHomeEnv()
            pb.redirectErrorStream(true)
            val process = pb.start()
            var url: String? = null
            process.inputStream.bufferedReader().forEachLine { line ->
                PasswordSetupLineReader.parseReissuedUrl(line, userId, serverUrl)?.let { url = it }
            }
            val exitCode = process.waitFor()
            if (exitCode != 0 || url == null) {
                Log.e("gkill", "gkill_server reset_password で URL を発行できませんでした (code=$exitCode)")
            }
            if (exitCode == 0) url else null
        } catch (e: Exception) {
            Log.e("gkill", "gkill_server reset_password を起動できませんでした (${e.javaClass.simpleName})")
            null
        }
    }

    /**
     * WebView でサーバの画面を出す。今開いているページと同じオリジンなら開き直さない
     * （サーバ設定を保存しただけで同じ URL がもう一度届くため）。
     * オリジンが変わったとき（ポートや http/https を変えたとき）は新しい URL へ移る。
     * オリジンごとに保存領域が分かれるので、その場合はログインし直しになる。
     */
    private fun showServerPage(url: String) {
        if (isFinishing || isDestroyed) return
        findViewById<View>(R.id.loading_layout).visibility = View.GONE
        // onCreateで設定済みだが、読み込み直前にも明示しておく。
        // 読み込むのは自前サーバだけなので content:// と file:// は禁止する。
        // applyでまとめるとレシーバがラムダ経由になり静的解析が追えないため、
        // onCreate側と同じくwebViewを明示的に書く
        webView.settings.allowContentAccess = false
        webView.settings.allowFileAccess = false
        webView.visibility = View.VISIBLE
        if (!isSameServerOrigin(webView.url, url)) {
            webView.loadUrl(url)
        }
    }

    /**
     * プロセスを起動してもしばらく URL の行が出ないときに知らせる。
     * 知らせないと画面が読み込み中のまま止まって見える。プロセスが先に終了したときは
     * 終了コードの Toast が出るので、ここでは何もしない。
     */
    private fun warnIfServerUrlNotAnnounced(process: Process, announced: CountDownLatch) {
        Thread {
            if (!announced.await(SERVER_URL_WAIT_MS, TimeUnit.MILLISECONDS) && process.isAlive) {
                Log.w("gkill", "gkill_server を起動してから URL の行が出ないまま ${SERVER_URL_WAIT_MS / 1000} 秒たちました")
                runOnUiThread {
                    Toast.makeText(this, getString(R.string.toast_server_start_unconfirmed), Toast.LENGTH_LONG).show()
                }
            }
        }.start()
    }

    /** 前回サーバが出した URL。次の起動で、既に動いているサーバを確かめる先に使う。 */
    private fun loadLastServerUrl(): String? =
        getSharedPreferences(PREFS_NAME, MODE_PRIVATE).getString(PREF_LAST_SERVER_URL, null)

    private fun saveLastServerUrl(url: String) {
        getSharedPreferences(PREFS_NAME, MODE_PRIVATE).edit { putString(PREF_LAST_SERVER_URL, url) }
    }

    private fun isPasswordSetupPending(): Boolean =
        getSharedPreferences(PREFS_NAME, MODE_PRIVATE).getBoolean(PREF_PASSWORD_SETUP_PENDING, false)

    private fun savePasswordSetupPending(pending: Boolean) {
        getSharedPreferences(PREFS_NAME, MODE_PRIVATE).edit { putBoolean(PREF_PASSWORD_SETUP_PENDING, pending) }
    }

    /** 前回のテーマの色で塗る。まだ無ければ何もしない（themes.xml とレイアウトの色のまま）。 */
    private fun paintSavedSystemBarColors() {
        val prefs = getSharedPreferences(PREFS_NAME, MODE_PRIVATE)
        if (prefs.contains(PREF_STATUS_BAR_COLOR) && prefs.contains(PREF_PAGE_BACKGROUND_COLOR)) {
            paintSystemBars(prefs.getInt(PREF_STATUS_BAR_COLOR, 0), prefs.getInt(PREF_PAGE_BACKGROUND_COLOR, 0))
        }
    }

    private fun saveSystemBarColors(statusBar: Int, background: Int) {
        getSharedPreferences(PREFS_NAME, MODE_PRIVATE).edit {
            putInt(PREF_STATUS_BAR_COLOR, statusBar)
            putInt(PREF_PAGE_BACKGROUND_COLOR, background)
        }
    }

    /**
     * 通知バーを [statusBar]、ナビゲーションバーの部分を [background] で塗る。
     *
     * API 35 以上はバーの裏の View、API 34 以下はウィンドウの色が見える（onCreate のコメント参照）。
     * もう一方は見えないだけなので、バージョンで分けずに両方へ付ける。バーのアイコンは地の明るさに合わせる。
     */
    @Suppress("DEPRECATION")
    private fun paintSystemBars(statusBar: Int, background: Int) {
        findViewById<View>(R.id.status_bar_background).setBackgroundColor(statusBar)
        findViewById<View>(R.id.root_layout).setBackgroundColor(background)
        window.statusBarColor = statusBar
        window.navigationBarColor = background
        WindowCompat.getInsetsController(window, window.decorView).apply {
            isAppearanceLightStatusBars = ColorUtils.calculateLuminance(statusBar) > 0.5
            isAppearanceLightNavigationBars = ColorUtils.calculateLuminance(background) > 0.5
        }
    }

    /**
     * gkill_server は jniLibs に libgkill_server.so として同梱し、
     * nativeLibraryDir から直接実行する。
     * targetSdk 29以降、アプリのデータディレクトリ配下のファイルは
     * W^X 制約により execve() できないため、実行可能な nativeLibraryDir を使う。
     */
    private fun serverBinary(): File =
        File(applicationInfo.nativeLibraryDir, "libgkill_server.so")

    /** gkill_server のプロセスへ渡す環境変数 HOME の値。 */
    private fun serverHomeEnv(): String =
        filesDir.parentFile?.absolutePath ?: filesDir.absolutePath

    private fun startGkillServer() {
        Thread {
            try {
                val gkillBinary = serverBinary()

                // 起動診断は値の要らないものだけ残す。絶対パス(バイナリ・HOME・GKILL_HOME・
                // nativeLibraryDir)は logcat へ出さない — Log.d でも release 実行時に出力され、
                // 端末ログ・クラッシュ収集・adb 越しに環境情報が漏れる(指摘 F-008)。
                Log.d(
                    "gkill",
                    "バイナリ診断: size=${gkillBinary.length()} bytes, " +
                        "exec=${gkillBinary.canExecute()}, read=${gkillBinary.canRead()}"
                )

                val homeDir = serverHomeEnv()
                val gkillHomeDir = File(GKILL_HOME)

                if (!migrateAppPrivateHome(gkillHomeDir)) {
                    runOnUiThread {
                        Toast.makeText(
                            this,
                            getString(R.string.toast_copy_old_data_failed, GKILL_HOME),
                            Toast.LENGTH_LONG
                        ).show()
                    }
                    return@Thread
                }
                gkillHomeDir.mkdirs()

                // 起動の前にデータの形を移行する（ADR-0224）。移行が済んでいないデータではサーバが起動を拒否し、
                // 画面はスピナーのまま止まる。旧データの複製より後に置くこと（先に置くと migrate が保存先に
                // ファイルを作り、複製が「中身あり」と見なして旧データを二度と複製しなくなる）。
                if (!runGkillMigrate(gkillBinary, gkillHomeDir, homeDir)) {
                    runOnUiThread {
                        Toast.makeText(
                            this,
                            getString(R.string.toast_migrate_failed),
                            Toast.LENGTH_LONG
                        ).show()
                    }
                    return@Thread
                }
                // 移行の間に Activity が作り直されていたら、新しい Activity が起動を引き継ぐ
                if (isFinishing || isDestroyed) {
                    return@Thread
                }

                // 起動引数は companion の buildGkillServerArgs に切り出してある（テストから検証するため）。
                // 待受アドレスと TLS は ServerConfig に従わせるので、上書きのフラグは渡さない。
                val pb = ProcessBuilder(
                    buildGkillServerArgs(gkillBinary.absolutePath, gkillHomeDir.absolutePath)
                )
                pb.environment()["HOME"] = homeDir
                pb.redirectErrorStream(true)
                val process = pb.start()
                gkillServerProcess = process
                val urlAnnounced = CountDownLatch(1)
                warnIfServerUrlNotAnnounced(process, urlAnnounced)

                // stdoutを別スレッドで読み続ける（バッファフルによるハング防止）
                // サーバーURLを SERVER_URL_LINE_PREFIX の行から検出する。
                // 全行を logcat へ中継しない — サーバ出力には環境情報が混ざりうるうえ、
                // Log.d でも release 実行時に出力される(指摘 F-008)。
                // 異常終了の診断用に直近の行だけメモリに保持し、exitCode != 0 のときに出す。
                // リセットトークンを含む行は、その診断にも出さないよう保持しない。
                val recentServerLines = ArrayDeque<String>()
                val passwordSetupLines = PasswordSetupLineReader()
                Thread {
                    try {
                        process.inputStream.bufferedReader().forEachLine { line ->
                            if (!PasswordSetupLineReader.containsResetToken(line)) {
                                synchronized(recentServerLines) {
                                    recentServerLines.addLast(line)
                                    if (recentServerLines.size > 20) recentServerLines.removeFirst()
                                }
                            }
                            parseServerUrlLine(line)?.let { url ->
                                urlAnnounced.countDown()
                                // 未設定の利用者がいれば、この後に続く行で true に戻る
                                savePasswordSetupPending(false)
                                onServerUrlAnnounced(url, process)
                            }
                            passwordSetupLines.read(line)?.let { onPasswordSetupRequired(it, process) }
                        }
                    } catch (e: Exception) {
                        // 例外を記録せずに無視すると、ここが止まったときにサーバURLの検出も止まるのに
                        // 何も残らない（画面は真っ白のまま待ち続ける）。
                        Log.e("gkill", "gkill_server の標準出力の読み取りが止まりました", e)
                    }
                }.start()

                val exitCode = process.waitFor()
                // 正常終了(0)まで ERROR で出していた。すぐ下の Toast は exitCode で
                // 出し分けているのに、ログだけ揃っていなかった。
                if (exitCode != 0) {
                    Log.e("gkill", "プロセス終了コード: $exitCode")
                    val tail = synchronized(recentServerLines) { recentServerLines.joinToString("\n") }
                    if (tail.isNotEmpty()) {
                        Log.e("gkill_server_stdout", tail)
                    }
                } else {
                    Log.i("gkill", "gkill_server が正常終了しました")
                }
                runOnUiThread {
                    if (exitCode != 0) {
                        Toast.makeText(this, getString(R.string.toast_server_exited, exitCode), Toast.LENGTH_LONG).show()
                    }
                }
            } catch (e: Exception) {
                runOnUiThread {
                    Toast.makeText(this, getString(R.string.toast_server_start_error, e.message ?: e.javaClass.simpleName), Toast.LENGTH_LONG).show()
                    Log.e("gkill", "起動に失敗しました", e)
                }
            }
        }.start()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.activity_main)

        // targetSdk 35以降は edge-to-edge が強制されるため、
        // システムバーぶんの余白を自前で確保して従来の見た目を維持する。
        // その環境ではテーマの android:statusBarColor が適用されず、ステータスバーには裏の画面が透けるので、
        // ステータスバーの高さぶんの領域（gkill のテーマ色）を敷く。
        // edge-to-edge でない API 34 以下では、ステータスバーの色はテーマの android:statusBarColor が付ける。
        val statusBarBackground = findViewById<View>(R.id.status_bar_background)
        val contentContainer = findViewById<View>(R.id.content_container)
        ViewCompat.setOnApplyWindowInsetsListener(findViewById(R.id.root_layout)) { _, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars())
            statusBarBackground.updateLayoutParams { height = bars.top }
            contentContainer.updateLayoutParams<ViewGroup.MarginLayoutParams> {
                setMargins(bars.left, bars.top, bars.right, bars.bottom)
            }
            insets
        }
        // ページが表示されるまでの間も、前回のテーマの色にしておく
        paintSavedSystemBarColors()

        webView = findViewById(R.id.webview)
        webView.visibility = View.GONE
        // gkillのクライアントはVue SPAなのでJavaScriptは必須
        webView.settings.javaScriptEnabled = true
        webView.settings.domStorageEnabled = true
        // 読み込むのは自前サーバ(127.0.0.1)だけなので、
        // content:// と file:// 経由の他アプリ・ローカルファイルへのアクセスは禁止する
        webView.settings.allowContentAccess = false
        webView.settings.allowFileAccess = false
        // WebChromeClient が無いと <input type="file"> は押しても何も起きない。
        // DownloadListener が無いと <a download> は捨てられる。どちらもエラーは出ない
        fileTransfer = WebFileTransfer(this)
        fileTransfer.clearLeftovers()
        webView.webChromeClient = fileTransfer.chromeClient
        webView.addJavascriptInterface(fileTransfer.bridge, WebFileTransfer.BRIDGE_NAME)
        webView.addJavascriptInterface(themeColor.bridge, WebThemeColor.BRIDGE_NAME)
        webView.setDownloadListener { url, _, contentDisposition, mimeType, _ ->
            if (url.startsWith("blob:") || isLocalServerUrl(Uri.parse(url))) {
                fileTransfer.onDownloadStart(webView, url, contentDisposition, mimeType)
            } else {
                // 自前サーバ以外のダウンロードは端末のブラウザに任せる（リンクと同じ扱い）
                try {
                    startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
                } catch (e: ActivityNotFoundException) {
                    Log.w("gkill", "外部URLのダウンロードを開けませんでした (${e.javaClass.simpleName})")
                }
            }
        }
        webView.webViewClient = object : WebViewClient() {
            override fun onPageFinished(view: WebView, url: String?) {
                super.onPageFinished(view, url)
                // 注入したスクリプトは読み込みで消えるので、ページを読み込むたびに入れ直す
                // （<a download> のクリックの検出と、テーマの色の検出）
                if (url != null && isLocalServerUrl(Uri.parse(url))) {
                    fileTransfer.installDownloadHook(view)
                    themeColor.installObserver(view)
                }
            }

            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val url = request.url
                if (isLocalServerUrl(url)) {
                    view.loadUrl(url.toString())
                    return true  // 外部に飛ばさずWebView内で処理
                }
                // 自前サーバ以外へのリンクはWebView内で開かず、端末のブラウザに任せる
                return try {
                    startActivity(Intent(Intent.ACTION_VIEW, url))
                    true
                } catch (e: Exception) {
                    // URL と例外本体は載せない(ActivityNotFoundException の文言に URL が入る。
                    // 利用者が開いたブックマーク先が端末ログへ残る。指摘 F-008)
                    Log.w("gkill", "外部URLを開けませんでした (${e.javaClass.simpleName})")
                    true
                }
            }

            override fun onReceivedSslError(view: WebView, handler: SslErrorHandler, error: SslError) {
                // 通すのはループバックの同梱サーバの自己署名証明書だけ。判定は companion の
                // shouldProceedOnSslError に切り出してある（テストから検証するため）。
                // この本文の形（判定が true なら proceed、それ以外は cancel）も MainActivityUnitTest が
                // 文字列で検査している。無条件の proceed() にするとテストが失敗する。
                if (shouldProceedOnSslError(error.url)) {
                    handler.proceed()
                } else {
                    handler.cancel()
                }
            }
        }

        // 戻るボタン: WebView に履歴があれば1つ戻り、無ければデフォルト動作（アプリ終了）へ委譲する。
        // configChanges で回転を自前処理するようにしたので、Activity が作り直されず
        // WebView の履歴が保持され、ここでの canGoBack が意味を持つ。
        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                if (webView.canGoBack()) {
                    webView.goBack()
                } else {
                    // 自分を無効化してからデフォルトのバック処理を呼び直す（そのまま終了する）
                    isEnabled = false
                    onBackPressedDispatcher.onBackPressed()
                }
            }
        })

        findViewById<View>(R.id.grant_storage_access_button).setOnClickListener {
            requestSharedStorageAccess()
        }

        // 起動は onResume の startServerWhenStorageAccessible が行う
        // （設定画面で権限を許可して戻ってきたときの再判定も同じ入口にするため）
    }

    override fun onResume() {
        super.onResume()
        startServerWhenStorageAccessible()
    }

    /**
     * [GKILL_HOME]（共有ストレージ）へ書ける権限があればサーバを起動する。無ければ起動しない。
     *
     * 判断は companion の [decideStorageGate] に切り出してあり（理由もそちら）、ここは決まった
     * 動きに沿って Activity の状態と画面を変えるだけ。起動済みでも [hasSharedStorageAccess] を毎回
     * 呼ぶが、副作用の無い照会なので構わない。
     *
     * 要求したこと・起動したことをフラグに残す代入は、判断表のテストからは見えないので
     * MainActivityUnitTest が本文の文字列で検査している（消すと onResume のたびに設定画面へ送り返す）。
     */
    private fun startServerWhenStorageAccessible() {
        val decision = decideStorageGate(
            serverStartRequested = serverStartRequested,
            hasStorageAccess = hasSharedStorageAccess(),
            accessRequested = storageAccessRequested
        )
        when (decision) {
            StorageGateDecision.ALREADY_STARTED -> Unit
            StorageGateDecision.START_SERVER -> {
                serverStartRequested = true
                showStorageAccessMissing(false)
                startServerAndOpen()
            }
            StorageGateDecision.WAIT_FOR_ACCESS -> showStorageAccessMissing(true)
            StorageGateDecision.REQUEST_ACCESS -> {
                showStorageAccessMissing(true)
                storageAccessRequested = true
                requestSharedStorageAccess()
            }
        }
    }

    /**
     * 共有ストレージへ書けるか。
     * Android 11+ は MANAGE_EXTERNAL_STORAGE（全ファイルアクセス）、10 以下は WRITE_EXTERNAL_STORAGE。
     * Go サーバは SAF の content:// を扱えず実パスでしか読み書きできないので、細かい権限では足りない。
     */
    private fun hasSharedStorageAccess(): Boolean =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            Environment.isExternalStorageManager()
        } else {
            ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.WRITE_EXTERNAL_STORAGE
            ) == PackageManager.PERMISSION_GRANTED
        }

    /**
     * 共有ストレージへの権限を求める。許可されたかどうかの判定は、Android 11+ は設定画面から
     * 戻ったときの onResume、10 以下は onRequestPermissionsResult で行う。
     */
    private fun requestSharedStorageAccess() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.R) {
            ActivityCompat.requestPermissions(
                this,
                arrayOf(Manifest.permission.WRITE_EXTERNAL_STORAGE),
                STORAGE_PERMISSION_REQUEST
            )
            return
        }
        try {
            startActivity(
                Intent(
                    Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION,
                    Uri.parse("package:$packageName")
                )
            )
        } catch (_: ActivityNotFoundException) {
            // アプリ単位の画面を持たない端末がある。アプリ一覧の画面を代わりに開く
            try {
                startActivity(Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION))
            } catch (e: ActivityNotFoundException) {
                Log.w("gkill", "全ファイルアクセスの設定画面を開けませんでした (${e.javaClass.simpleName})")
                Toast.makeText(
                    this,
                    getString(R.string.toast_allow_all_files_access),
                    Toast.LENGTH_LONG
                ).show()
            }
        }
    }

    /** 起動待ちの画面を、権限待ち（説明文と許可ボタン）と起動中（スピナー）で切り替える。 */
    private fun showStorageAccessMissing(missing: Boolean) {
        val (whenMissing, whenStarting) = if (missing) View.VISIBLE to View.GONE else View.GONE to View.VISIBLE
        findViewById<View>(R.id.loading_progress).visibility = whenStarting
        findViewById<View>(R.id.loading_message).visibility = whenStarting
        findViewById<View>(R.id.storage_access_message).visibility = whenMissing
        findViewById<View>(R.id.grant_storage_access_button).visibility = whenMissing
    }

    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == STORAGE_PERMISSION_REQUEST) {
            startServerWhenStorageAccessible()
        }
    }

    private fun startServerAndOpen() {
        // 先行プローブ: 前回サーバが出した URL のポートが応答すれば kill/start を丸ごと飛ばす。
        // Activity が作り直されても、動いているサーバを止めて起動し直さないため。
        // ポートは ServerConfig で変わるので、固定値ではなく前回取得した URL から取る。
        // ソケット接続はメインスレッドで行えないので別スレッドで行う。
        // パスワードが未設定の利用者がいたときは使い回さない。利用者の一覧はサーバの起動時にしか出ないので、
        // 使い回すと、パスワードを決める画面を開く手段が無いままになる（ADR-1106）。
        Thread {
            val lastUrl = loadLastServerUrl()
            val lastPort = lastUrl?.let { serverPortOf(it) }
            if (lastUrl != null && lastPort != null && !isPasswordSetupPending() && isPortOpen(lastPort, PROBE_TIMEOUT_MS)) {
                Log.i("gkill", "既存の gkill_server が応答したので起動処理を省略します")
                openWhenReachable(lastUrl, null)
            } else {
                // 応答が無いときだけ従来経路。応答しなくなったプロセスの終了も兼ねる。
                // URL はサーバが起動行で知らせてくる（onServerUrlAnnounced）。
                killExistingGkillServer()
                startGkillServer()
            }
        }.start()
    }

    override fun onDestroy() {
        super.onDestroy()
        passwordSetupDialog?.dismiss()
        passwordSetupDialog = null
        gkillServerProcess?.destroy()
        gkillServerProcess = null
    }

    /**
     * WebView内で開いてよいURLかどうか。
     * このアプリが表示するのは同梱のgkill_serverだけなので、ループバックに限定する。
     */
    private fun isLocalServerUrl(url: Uri): Boolean {
        val scheme = url.scheme?.lowercase()
        if (scheme != "http" && scheme != "https") {
            return false
        }
        return isLoopbackHost(url.host)
    }

    /**
     * gkill_server migrate を実行して終わるまで待つ。終了コードが 0 なら true。
     * 出力は全行を logcat へ中継しない（指摘 F-008）。失敗したときだけ直近の行を出す。
     */
    private fun runGkillMigrate(gkillBinary: File, gkillHomeDir: File, homeDir: String): Boolean {
        migrateRunning.set(true)
        try {
            val pb = ProcessBuilder(buildGkillMigrateArgs(gkillBinary.absolutePath, gkillHomeDir.absolutePath))
            pb.environment()["HOME"] = homeDir
            pb.redirectErrorStream(true)
            val process = pb.start()
            val recentLines = ArrayDeque<String>()
            process.inputStream.bufferedReader().forEachLine { line ->
                recentLines.addLast(line)
                if (recentLines.size > 20) recentLines.removeFirst()
            }
            val exitCode = process.waitFor()
            if (exitCode != 0) {
                Log.e("gkill", "gkill_server migrate の終了コード: $exitCode")
                Log.e("gkill_migrate_stdout", recentLines.joinToString("\n"))
                return false
            }
            return true
        } catch (e: Exception) {
            Log.e("gkill", "gkill_server migrate を起動できませんでした", e)
            return false
        } finally {
            migrateRunning.set(false)
        }
    }

    private fun killExistingGkillServer() {
        // migrate の途中なら終わるまで待つ（ps の行では migrate とサーバを見分けられず、移行を kill -9 してしまう）
        while (migrateRunning.get()) {
            Thread.sleep(200)
        }
        try {
            gkillServerProcess?.destroy()
            gkillServerProcess = null
        } catch (e: Exception) {
            Log.w("gkill", "保存していたプロセスのkillに失敗しました", e)
        }
        try {
            // PATHを差し替えられても別バイナリが動かないよう絶対パスで呼び出す
            val ps = Runtime.getRuntime().exec(arrayOf("/system/bin/ps", "-A"))
            ps.inputStream.bufferedReader().useLines { lines ->
                // 行の判定と PID の取り出しは companion に切り出してある（テストから検証するため）。
                // ここで独自の条件に書き替えないこと（このアプリ自身を kill -9 しうる。テストが文字列で検査している）
                lines.filter { isGkillServerProcessLine(it) }.forEach { line ->
                    parsePsLinePid(line)?.let { pid ->
                        Runtime.getRuntime().exec(arrayOf("/system/bin/kill", "-9", pid)).waitFor()
                        Log.d("gkill", "Killed gkill_server pid=$pid")
                    }
                }
            }
        } catch (e: Exception) {
            Log.w("gkill", "ps-based killに失敗しました", e)
        }
    }

    /**
     * ループバックの指定ポートに接続できるか（＝サーバが応答するか）を1回だけ確かめる。
     */
    private fun isPortOpen(port: Int, timeoutMs: Int): Boolean {
        return try {
            Socket().use { socket ->
                socket.connect(InetSocketAddress("localhost", port), timeoutMs)
            }
            true
        } catch (_: Exception) {
            false
        }
    }
}
