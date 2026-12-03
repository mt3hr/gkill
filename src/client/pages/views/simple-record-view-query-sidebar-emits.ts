'use strict'

import type { GkillError } from "@/classes/api/gkill-error"
import type { GkillMessage } from "@/classes/api/gkill-message"
import type { SimpleRecordViewCondition } from "@/classes/simple-record-view-query"

export interface SimpleRecordViewQuerySidebarEmits {
    (e: 'received_messages', message: Array<GkillMessage>): void
    (e: 'received_errors', errors: Array<GkillError>): void
    // 条件が変わった（タグ・記録分類を押した・ワードを確定した・検索ボタン・クリア）。受け取った側がその条件で検索する。
    // update_cache は「検索」の長押し（rykv と同じく、キャッシュを更新して検索）
    (e: 'requested_search', condition: SimpleRecordViewCondition, update_cache: boolean): void
}
