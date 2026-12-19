package com.gkill_android.mobile_app.src.gkill.mt3hr.gkill.wear.companion

import kotlinx.serialization.Serializable
import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json

/**
 * KFTL 送信の重複対策用の送信履歴。直近に「保存が成功した」テキストを覚えておき、完全一致で重複を判定する。
 *
 * Web Share Target の share-target-dedup の仕様を電話側でも同じように実装したもの:
 * - 送信履歴へ載せるのは保存が成功したときだけ（[recordSuccess] は成功後にだけ呼ぶ）。
 * - 再配送と意図的な再送は内容から区別できないので、内容の完全一致でしか判定できない。
 * - 直近100件・30分のみ保持する（Web 側は24時間）。同じ打刻テンプレートを半日後に押し直しただけで
 *   毎回確認が出るのを避けつつ、WorkManager の再送が跨ぐことのない長さ。
 *   送信履歴は同一テキストを差し替えて時刻を更新するので、「それでも送信」した時刻から改めて30分数える。
 *
 * プロセス死やサービス破棄を跨いで有効にするため、[storage] 経由で保存する（本番は SharedPreferences）。
 * ロジックはここに集約し、[storage] と [clock] を差し替えて JVM 単体テストできるようにしてある。
 */
class WearSubmitLedger(
    private val storage: Storage,
    private val maxEntries: Int = 100,
    private val ttlMillis: Long = DEFAULT_TTL_MILLIS,
    private val clock: () -> Long = System::currentTimeMillis,
) {

    /** 送信履歴の保存先。本番は SharedPreferences、テストはインメモリ。 */
    interface Storage {
        fun read(): String
        fun write(value: String)
    }

    @Serializable
    private data class Entry(val text: String, val at: Long)

    @Synchronized
    fun isDuplicate(kftlText: String): Boolean {
        val threshold = clock() - ttlMillis
        return load().any { it.at >= threshold && it.text == kftlText }
    }

    @Synchronized
    fun recordSuccess(kftlText: String) {
        val now = clock()
        val threshold = now - ttlMillis
        // 期限切れと同一テキストの旧エントリを取り除いてから末尾へ追加し、上限で古い順に取り除く
        val kept = load().filter { it.at >= threshold && it.text != kftlText }
        val updated = (kept + Entry(kftlText, now)).takeLast(maxEntries)
        storage.write(Json.encodeToString(ListSerializer(Entry.serializer()), updated))
    }

    private fun load(): List<Entry> = try {
        val raw = storage.read()
        if (raw.isEmpty()) {
            emptyList()
        } else {
            Json.decodeFromString(ListSerializer(Entry.serializer()), raw)
        }
    } catch (_: Exception) {
        emptyList()
    }

    companion object {
        /** デフォルトの重複判定の期間。前回の同じ記録からこれだけ経てば確認を出さない。 */
        const val DEFAULT_TTL_MILLIS: Long = 30L * 60 * 1000
    }
}
