package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill.wear.companion

// Message paths (must match watch_app GkillWearClient)
internal const val PATH_GET_TEMPLATES = "/gkill/get_templates"
internal const val PATH_TEMPLATES = "/gkill/templates"
internal const val PATH_SUBMIT = "/gkill/submit"
internal const val PATH_SUBMIT_FORCE = "/gkill/submit_force"
internal const val PATH_SUBMIT_RESULT = "/gkill/submit_result"
internal const val PATH_GET_PLAYING_TIMEIS = "/gkill/get_playing_timeis"
internal const val PATH_PLAYING_TIMEIS = "/gkill/playing_timeis"
internal const val PATH_END_TIMEIS = "/gkill/end_timeis"
internal const val PATH_END_TIMEIS_RESULT = "/gkill/end_timeis_result"

/** ワーカーがディスパッチするリクエストパス（時計→スマホ）。 */
internal val KNOWN_REQUEST_PATHS = setOf(
    PATH_GET_TEMPLATES,
    PATH_SUBMIT,
    PATH_SUBMIT_FORCE,
    PATH_GET_PLAYING_TIMEIS,
    PATH_END_TIMEIS,
)

// ─── 時計へ返す応答の種類 ───────────────────────────────────────────────────
// ハンドラ → ワーカーの間では、失敗は `ERROR:` + 下の ASCII コードで表す（日本語を書かない）。
// 時計に見せる文言への変換は WearRequestWorker が送信直前に GkillErrorText で行う。
// コードを足したら GkillErrorText の対応付けと strings.xml の7言語にも足すこと
// （GkillErrorTextTest が WIRE_ERROR_CODES を全件調べて訳漏れを検出する）。
internal const val WIRE_OK = "OK"
internal const val WIRE_DUPLICATE = "DUPLICATE"
internal const val WIRE_ERROR_PREFIX = "ERROR:"

/** セッションが取れなかった（ログイン失敗・資格情報未設定）。 */
internal const val WIRE_ERR_LOGIN_FAILED = "login_failed"
/** get_application_config が失敗した。 */
internal const val WIRE_ERR_GET_CONFIG_FAILED = "get_config_failed"
/** 実行中 TimeIs の取得が失敗した。 */
internal const val WIRE_ERR_GET_PLAYING_TIMEIS_FAILED = "get_playing_timeis_failed"
/** 終了要求に TimeIs の ID が無い。 */
internal const val WIRE_ERR_EMPTY_TIMEIS_ID = "empty_timeis_id"
/** サーバーが 2xx なのに本文が空だった。 */
internal const val WIRE_ERR_EMPTY_RESPONSE = "empty_response"
/** ログイン応答にセッションIDが無かった。 */
internal const val WIRE_ERR_EMPTY_SESSION_ID = "empty_session_id"
/** 例外にメッセージが無かった。 */
internal const val WIRE_ERR_UNKNOWN = "unknown_error"
/** get_timeis がエラーを返した（error_message も無い）。 */
internal const val WIRE_ERR_GET_TIMEIS_FAILED = "get_timeis_failed"
/** get_timeis の履歴が空だった。 */
internal const val WIRE_ERR_TIMEIS_NOT_FOUND = "timeis_not_found"
/** update_timeis がエラーを返した（error_message も無い）。 */
internal const val WIRE_ERR_UPDATE_TIMEIS_FAILED = "update_timeis_failed"

/** companion 自身が生成しうるエラーコードの全件。GkillErrorText の訳漏れ検査に使う。 */
internal val WIRE_ERROR_CODES = listOf(
    WIRE_ERR_LOGIN_FAILED,
    WIRE_ERR_GET_CONFIG_FAILED,
    WIRE_ERR_GET_PLAYING_TIMEIS_FAILED,
    WIRE_ERR_EMPTY_TIMEIS_ID,
    WIRE_ERR_EMPTY_RESPONSE,
    WIRE_ERR_EMPTY_SESSION_ID,
    WIRE_ERR_UNKNOWN,
    WIRE_ERR_GET_TIMEIS_FAILED,
    WIRE_ERR_TIMEIS_NOT_FOUND,
    WIRE_ERR_UPDATE_TIMEIS_FAILED,
)

/**
 * 時計から届いた1件の要求を gkill サーバーAPIへ変換し、返すべき応答（パスとバイト列）を組み立てる。
 *
 * Android フレームワークに依存しない普通のクラスにしてあるので、[GkillApiClient] を MockWebServer で
 * 差し替えれば JVM 単体テストできる（[GkillWearableListenerService] / [WearRequestWorker] は
 * 破棄やプロセス死を跨ぐが、ここは純粋なロジックに保つ）。
 *
 * @param sessionProvider 有効なセッションIDを返す。失敗時は null（→ `ERROR:` + [WIRE_ERR_LOGIN_FAILED]）。
 *   実運用ではキャッシュセッションの検証と再ログインを行うワーカー側の関数を渡す。
 * @param submitLedger 直近成功した KFTL テキストの送信履歴。重複送信を検出する。null なら無効。
 * @param idempotencyKey KFTL 送信に付けるサーバー側の重複登録防止キー。ワーカー再送で同じ値を送ると
 *   サーバーが1回の登録にまとめる（結果だけ届かなかった場合の二重登録を防ぐ）。null なら付けない。
 */
class WearRequestHandler(
    private val apiClient: GkillApiClient,
    private val sessionProvider: () -> String?,
    private val submitLedger: WearSubmitLedger? = null,
    private val idempotencyKey: String? = null,
) {

    /** 応答。[path] へ [data] を送り返す。 */
    class Response(val path: String, val data: ByteArray)

    /** 未知パスなら null（応答不要）。 */
    fun handle(path: String, requestData: ByteArray): Response? = when (path) {
        PATH_GET_TEMPLATES -> handleGetTemplates()
        PATH_SUBMIT -> handleSubmit(requestData, force = false)
        PATH_SUBMIT_FORCE -> handleSubmit(requestData, force = true)
        PATH_GET_PLAYING_TIMEIS -> handleGetPlayingTimeis()
        PATH_END_TIMEIS -> handleEndTimeis(requestData)
        else -> null
    }

    fun handleGetTemplates(): Response {
        val session = sessionProvider()
            ?: return resp(PATH_TEMPLATES, WIRE_ERROR_PREFIX + WIRE_ERR_LOGIN_FAILED)
        val templatesJson = apiClient.getKftlTemplateStructJson(session)
            ?: return resp(PATH_TEMPLATES, WIRE_ERROR_PREFIX + WIRE_ERR_GET_CONFIG_FAILED)
        return resp(PATH_TEMPLATES, templatesJson)
    }

    /**
     * KFTL テキストをサーバーへ送る。
     *
     * 重複対策は share-target-dedup の仕様と同じ:
     * - 送信履歴へ載せるのは保存が成功したときだけ（応答を見てから記録）。
     * - 再配送と意図的な再送は内容から区別できないので、そのまま捨てず `DUPLICATE` を返して
     *   時計側に確認（それでも送信）を出させる。[force]=true はその確認経由の明示的な再送。
     */
    fun handleSubmit(requestData: ByteArray, force: Boolean): Response {
        val kftlText = String(requestData, Charsets.UTF_8)
        if (!force && submitLedger?.isDuplicate(kftlText) == true) {
            return resp(PATH_SUBMIT_RESULT, WIRE_DUPLICATE)
        }
        val session = sessionProvider()
            ?: return resp(PATH_SUBMIT_RESULT, WIRE_ERROR_PREFIX + WIRE_ERR_LOGIN_FAILED)
        val error = apiClient.submitKFTLText(session, kftlText, idempotencyKey)
        return if (error == null) {
            submitLedger?.recordSuccess(kftlText)
            resp(PATH_SUBMIT_RESULT, WIRE_OK)
        } else {
            resp(PATH_SUBMIT_RESULT, WIRE_ERROR_PREFIX + error)
        }
    }

    fun handleGetPlayingTimeis(): Response {
        val session = sessionProvider()
            ?: return resp(PATH_PLAYING_TIMEIS, WIRE_ERROR_PREFIX + WIRE_ERR_LOGIN_FAILED)
        val result = apiClient.getPlayingTimeis(session)
            ?: return resp(PATH_PLAYING_TIMEIS, WIRE_ERROR_PREFIX + WIRE_ERR_GET_PLAYING_TIMEIS_FAILED)
        return resp(PATH_PLAYING_TIMEIS, result)
    }

    fun handleEndTimeis(requestData: ByteArray): Response {
        val data = String(requestData, Charsets.UTF_8)
        // data format: "id\nrep_name"
        val parts = data.split("\n", limit = 2)
        val timeisId = parts.getOrNull(0) ?: ""
        val repName = parts.getOrNull(1) ?: ""
        if (timeisId.isEmpty()) {
            return resp(PATH_END_TIMEIS_RESULT, WIRE_ERROR_PREFIX + WIRE_ERR_EMPTY_TIMEIS_ID)
        }
        val session = sessionProvider()
            ?: return resp(PATH_END_TIMEIS_RESULT, WIRE_ERROR_PREFIX + WIRE_ERR_LOGIN_FAILED)
        val error = apiClient.endTimeis(session, timeisId, repName)
        return if (error == null) {
            resp(PATH_END_TIMEIS_RESULT, WIRE_OK)
        } else {
            resp(PATH_END_TIMEIS_RESULT, WIRE_ERROR_PREFIX + error)
        }
    }

    private fun resp(path: String, text: String): Response =
        Response(path, text.toByteArray(Charsets.UTF_8))
}
