'use strict'

import type { GkillError } from "@/classes/api/gkill-error"
import type { GkillMessage } from "@/classes/api/gkill-message"
import type { Kyou } from "@/classes/datas/kyou"
import type { Tag } from "@/classes/datas/tag"
// DOM にも同じ名前の型がある。import し忘れると中継の引数がエラーも出ずに DOM の型になる
import type { Text } from "@/classes/datas/text"
import type { Notification } from "@/classes/datas/notification"

// dashboard-view-emits.ts と同じ面から、ポート用の requested_navigate_page を除いたもの。
// requested_reload_kyou / requested_reload_list / requested_open_rykv_dialog は
// ビューの中で消費するので emit しない（emit してもページに宛先が無い）
export interface SimpleRecordViewEmits {
    (e: 'received_messages', message: Array<GkillMessage>): void
    (e: 'received_errors', errors: Array<GkillError>): void
    (e: 'registered_kyou', registered_kyou: Kyou): void
    (e: 'updated_kyou', updated_kyou: Kyou): void
    (e: 'deleted_kyou', deleted_kyou: Kyou): void
    (e: 'registered_tag', registred_tag: Tag): void
    (e: 'updated_tag', updated_tag: Tag): void
    (e: 'deleted_tag', deleted_tag: Tag): void
    (e: 'registered_text', registered_text: Text): void
    (e: 'updated_text', updated_text: Text): void
    (e: 'deleted_text', deleted_text: Text): void
    (e: 'registered_notification', registered_notification: Notification): void
    (e: 'updated_notification', updated_notification: Notification): void
    (e: 'deleted_notification', deleted_notification: Notification): void
    (e: 'requested_show_application_config_dialog'): void
    (e: 'requested_reload_application_config'): void
    // KFTL/MKFL はタグを registered_tag で emit しないので、保存完了のこの合図で
    // ページ側がボードツリー/タグツリーを取り直す（useConfigStructSync の resync_structs）
    (e: 'saved_kyou_by_kftl', last_added_request_time: Date, tag_names: Array<string>): void
}
