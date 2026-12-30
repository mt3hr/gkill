package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import java.net.URI
import java.net.URLDecoder

/**
 * パスワードを決める必要がある利用者1人。
 *
 * [url] はパスワードを決める画面の URL（リセットトークンを含む秘密の値。ログに出さないこと）。
 * URL の期限が切れていれば null で、開く前に `gkill_server reset_password` で発行し直す。
 */
data class PasswordSetupAccount(val userId: String, val url: String?) {
    // data class の toString は全項目を並べるので、うっかりログに渡したときに URL が出てしまう
    override fun toString(): String = "PasswordSetupAccount(expired=${url == null})"
}

/** 利用者を選べるようになった時点の、サーバの URL と利用者の一覧。 */
data class PasswordSetupRequest(val serverUrl: String, val accounts: List<PasswordSetupAccount>)

/**
 * gkill_server の標準出力から、パスワードが未設定の利用者の一覧を読み取る。
 *
 * v1.1.6 以前のデータを移行すると全員のパスワードが無効になり、決め直す画面の URL はサーバの標準出力にしか出ない
 * （close.go の printInitialSetupURLs）。APK の利用者は標準出力を見られないので、アプリが読み取って画面に出す（ADR-1106）。
 *
 * サーバの出力は次の形で、必ず起動行（[MainActivity.SERVER_URL_LINE_PREFIX]）の後に出る。
 * ```
 * ----------------------------------------------------------------
 * パスワードが未設定のアカウントがあります。
 * （説明の行）
 *   testuser : http://localhost:9999/set_new_password?user_id=testuser&reset_token=...
 *   testuser2 : リセットトークンの期限切れ (`gkill_server reset_password testuser2` で再発行)
 * ----------------------------------------------------------------
 * ```
 * 初回起動（admin だけ）のときは見出しが別の文言になる。そのときはトップを開けば登録画面へ進むので対象にしない。
 * admin のパスワードだけを決めると、最初のアカウントを登録する画面へ進めなくなる。
 *
 * android.* に触れないので、ユニットテストからそのまま検証できる。
 */
class PasswordSetupLineReader {
    private var serverUrl: String? = null

    /** 見出しから終わりの罫線までの間だけ null でない。 */
    private var accounts: MutableList<PasswordSetupAccount>? = null

    /** 標準出力の1行を渡す。一覧が終わった行で、利用者が1人以上いればその一覧を返す。 */
    fun read(line: String): PasswordSetupRequest? {
        MainActivity.parseServerUrlLine(line)?.let { url ->
            serverUrl = url
            accounts = null
            return null
        }
        val currentServerUrl = serverUrl ?: return null
        if (line == HEADER_LINE) {
            accounts = mutableListOf()
            return null
        }
        val current = accounts ?: return null
        if (line.startsWith(RULE_PREFIX)) {
            accounts = null
            return if (current.isEmpty()) null else PasswordSetupRequest(currentServerUrl, current)
        }
        parseAccountLine(line, currentServerUrl)?.let { current.add(it) }
        return null
    }

    companion object {
        /** 一覧の見出し。初回起動のときは別の文言が出る。 */
        const val HEADER_LINE = "パスワードが未設定のアカウントがあります。"

        /** 一覧の終わりの罫線。 */
        const val RULE_PREFIX = "----"

        /** 期限切れの利用者の行で、利用者 ID の後に続く部分。 */
        const val EXPIRED_MARKER = " : リセットトークンの期限切れ ("

        /** パスワードを決める画面のパス。 */
        const val SET_NEW_PASSWORD_PATH = "/set_new_password"

        private const val ACCOUNT_LINE_INDENT = "  "
        private const val SEPARATOR = " : "

        /** 一覧の中の1行を利用者に直す。利用者の行でなければ null。 */
        fun parseAccountLine(line: String, serverUrl: String): PasswordSetupAccount? {
            if (!line.startsWith(ACCOUNT_LINE_INDENT)) return null
            val body = line.removePrefix(ACCOUNT_LINE_INDENT)
            val expiredAt = body.lastIndexOf(EXPIRED_MARKER)
            if (expiredAt > 0) return PasswordSetupAccount(body.substring(0, expiredAt), null)
            // 利用者 ID に " : " が入っていても、URL はエスケープ済みで空白を含まないので最後の区切りで分けられる
            val url = body.substringAfterLast(SEPARATOR, "")
            val userId = passwordSetupUserId(url, serverUrl) ?: return null
            return PasswordSetupAccount(userId, url)
        }

        /**
         * `gkill_server reset_password` の出力の1行から、パスワードを決める画面の URL を作る。
         * 出力にはホストが無くパスだけなので、[serverUrl] を前に付ける。[userId] の行でなければ null。
         */
        fun parseReissuedUrl(line: String, userId: String, serverUrl: String): String? {
            if (!line.startsWith(ACCOUNT_LINE_INDENT)) return null
            val path = line.substringAfterLast(SEPARATOR, "")
            if (!path.startsWith("$SET_NEW_PASSWORD_PATH?")) return null
            val url = serverUrl.trimEnd('/') + path
            return if (passwordSetupUserId(url, serverUrl) == userId) url else null
        }

        /**
         * [url] が、起動したサーバ（[serverUrl]）のパスワードを決める画面なら、その利用者 ID を返す。
         * それ以外（別のホストやポート・ほかの画面・リセットトークンが無い）は null。
         */
        private fun passwordSetupUserId(url: String, serverUrl: String): String? {
            val uri = try {
                URI(url)
            } catch (_: Exception) {
                return null
            }
            if (!MainActivity.isLoopbackHost(uri.host) || !MainActivity.isSameServerOrigin(serverUrl, url)) return null
            if (uri.path != SET_NEW_PASSWORD_PATH) return null
            val params = (uri.rawQuery ?: return null).split("&").associate {
                it.substringBefore("=") to it.substringAfter("=", "")
            }
            if (params["reset_token"].isNullOrEmpty()) return null
            val userId = params["user_id"]?.takeIf { it.isNotEmpty() } ?: return null
            return try {
                URLDecoder.decode(userId, "UTF-8")
            } catch (_: IllegalArgumentException) {
                null
            }
        }

        /** リセットトークンを含む行か。含む行は、異常終了の診断でもログに出してはいけない。 */
        fun containsResetToken(line: String): Boolean = line.contains("reset_token=")
    }
}
