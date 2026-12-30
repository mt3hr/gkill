package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * gkill_server の標準出力から、パスワードが未設定の利用者を読み取る処理の検証。
 *
 * 行の形は Go の close.go が決めている。同じ形を print_started_message_test.go の
 * TestPrintStartedMessagePrintsPasswordSetupLinesForAndroid が固定しているので、変えるときは両方を直すこと。
 */
class PasswordSetupLinesUnitTest {
    private val serverUrl = "http://localhost:9999"
    private val startLine = "Access your record space at : $serverUrl"
    private val rule = "----------------------------------------------------------------"

    private fun readAll(vararg lines: String): List<PasswordSetupRequest> {
        val reader = PasswordSetupLineReader()
        return lines.mapNotNull { reader.read(it) }
    }

    @Test
    fun read_returnsAccountsAtTheEndOfTheList() {
        val url = "$serverUrl/set_new_password?user_id=testuser&reset_token=token-1"
        val requests = readAll(
            "gkill server started.",
            startLine,
            rule,
            "パスワードが未設定のアカウントがあります。",
            "下記のURLからパスワードを設定してください。",
            "期限が切れた場合は `gkill_server reset_password <user_id>` で再発行できます。",
            "  testuser : $url",
            "  testuser2 : リセットトークンの期限切れ (`gkill_server reset_password testuser2` で再発行)",
            rule
        )
        assertEquals(
            listOf(
                PasswordSetupRequest(
                    serverUrl,
                    listOf(PasswordSetupAccount("testuser", url), PasswordSetupAccount("testuser2", null))
                )
            ),
            requests
        )
    }

    /** 待受の警告も同じ罫線で囲まれて先に出る。その罫線で終わったと見なさないこと。 */
    @Test
    fun read_ignoresOtherRuledBlocks() {
        val requests = readAll(
            startLine,
            rule,
            "警告: TLSが無効な状態で :9999 で待ち受けています。",
            rule,
            rule,
            "パスワードが未設定のアカウントがあります。",
            "  testuser : $serverUrl/set_new_password?user_id=testuser&reset_token=token-1",
            rule
        )
        assertEquals(listOf("testuser"), requests.single().accounts.map { it.userId })
    }

    /** 初回起動は登録画面へ自動で進む。admin のパスワードだけを決めさせると、最初のアカウントを作れなくなる。 */
    @Test
    fun read_ignoresFirstRun() {
        assertTrue(
            readAll(
                startLine,
                rule,
                "初回の登録は、このPCのブラウザで $serverUrl/ を開くと始められます。",
                "  初回の登録 : $serverUrl/register_first_account?reset_token=token-1",
                rule
            ).isEmpty()
        )
        assertTrue(
            readAll(
                startLine,
                rule,
                "初回の登録は、このPCのブラウザで $serverUrl/ を開くと始められます。",
                "  admin : リセットトークンの期限切れ (`gkill_server reset_password admin` で再発行)",
                rule
            ).isEmpty()
        )
    }

    /** サーバ設定を保存するとサーバが作り直され、同じ形の出力がもう一度出る。新しい URL のほうを使うこと。 */
    @Test
    fun read_usesTheLatestServerUrl() {
        val block = { url: String ->
            arrayOf(
                "Access your record space at : $url",
                rule,
                "パスワードが未設定のアカウントがあります。",
                "  testuser : $url/set_new_password?user_id=testuser&reset_token=token-1",
                rule
            )
        }
        val requests = readAll(*block(serverUrl), *block("https://localhost:18443"))
        assertEquals(listOf(serverUrl, "https://localhost:18443"), requests.map { it.serverUrl })
        assertTrue(requests[1].accounts.single().url!!.startsWith("https://localhost:18443/"))
    }

    @Test
    fun parseAccountLine_acceptsOnlyThePageOfTheStartedServer() {
        val rejected = listOf(
            "http://example.com/set_new_password?user_id=testuser&reset_token=token-1",
            "http://example.com:9999/set_new_password?user_id=testuser&reset_token=token-1",
            "http://localhost:18080/set_new_password?user_id=testuser&reset_token=token-1",
            "https://localhost:9999/set_new_password?user_id=testuser&reset_token=token-1",
            "http://localhost:9999@example.com/set_new_password?user_id=testuser&reset_token=token-1",
            "$serverUrl/register_first_account?user_id=testuser&reset_token=token-1",
            "$serverUrl/set_new_password?user_id=testuser",
            "$serverUrl/set_new_password?reset_token=token-1",
            "$serverUrl/set_new_password",
            "javascript:alert(1)",
            ""
        )
        for (url in rejected) {
            assertNull("受け付けてはいけない: $url", PasswordSetupLineReader.parseAccountLine("  testuser : $url", serverUrl))
        }
        assertNull(PasswordSetupLineReader.parseAccountLine("下記のURLからパスワードを設定してください。", serverUrl))
        assertNull(PasswordSetupLineReader.parseAccountLine("  ", serverUrl))
    }

    /** 利用者 ID は URL の中ではエスケープされている（Go の url.QueryEscape。空白は +）。 */
    @Test
    fun parseAccountLine_decodesUserId() {
        val url = "$serverUrl/set_new_password?user_id=test+user+%3A+%E3%81%82&reset_token=token-1"
        assertEquals(
            PasswordSetupAccount("test user : あ", url),
            PasswordSetupLineReader.parseAccountLine("  test user : あ : $url", serverUrl)
        )
        assertEquals(
            PasswordSetupAccount("test user : あ", null),
            PasswordSetupLineReader.parseAccountLine(
                "  test user : あ : リセットトークンの期限切れ (`gkill_server reset_password test user : あ` で再発行)",
                serverUrl
            )
        )
    }

    /** reset_password の出力にはホストが無い（password_admin.go の PasswordResetPath）。 */
    @Test
    fun parseReissuedUrl_addsTheServerUrl() {
        val line = "  testuser : /set_new_password?user_id=testuser&reset_token=token-2"
        assertEquals(
            "$serverUrl/set_new_password?user_id=testuser&reset_token=token-2",
            PasswordSetupLineReader.parseReissuedUrl(line, "testuser", serverUrl)
        )
        assertNull("別の利用者の行は使わない", PasswordSetupLineReader.parseReissuedUrl(line, "testuser2", serverUrl))
        assertNull(PasswordSetupLineReader.parseReissuedUrl("有効期限: 2024-01-01T00:00:00+09:00", "testuser", serverUrl))
        assertNull(
            "パス以外は受け付けない",
            PasswordSetupLineReader.parseReissuedUrl("  testuser : @example.com/set_new_password?user_id=testuser&reset_token=token-2", "testuser", serverUrl)
        )
    }

    /** リセットトークンは、文字列にしたときにも診断のログにも出ないこと。 */
    @Test
    fun resetToken_isNotExposed() {
        val account = PasswordSetupAccount("testuser", "$serverUrl/set_new_password?user_id=testuser&reset_token=token-1")
        assertFalse(PasswordSetupRequest(serverUrl, listOf(account)).toString().contains("token-1"))
        assertTrue(PasswordSetupLineReader.containsResetToken("  testuser : ${account.url}"))
        assertTrue(PasswordSetupLineReader.containsResetToken("  初回の登録 : $serverUrl/register_first_account?reset_token=token-1"))
        assertFalse(PasswordSetupLineReader.containsResetToken(startLine))
    }
}
