'use strict'

import type { GkillError } from "@/classes/api/gkill-error"
import type { GkillMessage } from "@/classes/api/gkill-message"
import type { SimpleRecordViewCondition } from "@/classes/simple-record-view-query"

export interface SimpleRecordViewQuerySidebarEmits {
    (e: 'received_messages', message: Array<GkillMessage>): void
    (e: 'received_errors', errors: Array<GkillError>): void
    // 条件が変わった（タグを押した・ワードで Enter・検索ボタン・クリア）。受け取った側がその条件で検索する
    (e: 'requested_search', condition: SimpleRecordViewCondition): void
}
