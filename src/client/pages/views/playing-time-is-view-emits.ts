'use strict'

import type { GkillError } from "@/classes/api/gkill-error"
import type { GkillMessage } from "@/classes/api/gkill-message"
import type { Kyou } from "@/classes/datas/kyou"
import type { Tag } from "@/classes/datas/tag"
import type { Text } from "@/classes/datas/text"
import type { Notification } from "@/classes/datas/notification"
import type { RykvDialogKind } from "@/pages/views/rykv-dialog-kind"

export interface PlayingTimeIsViewEmits {
    (e: 'received_messages', message: Array<GkillMessage>): void
    (e: 'received_errors', errors: Array<GkillError>): void
    (e: 'registered_kyou', kyou: Kyou): void
    (e: 'updated_kyou', kyou: Kyou): void
    (e: 'deleted_kyou', kyou: Kyou): void
    (e: 'registered_tag', tag: Tag): void
    (e: 'updated_tag', tag: Tag): void
    (e: 'deleted_tag', tag: Tag): void
    (e: 'registered_text', text: Text): void
    (e: 'updated_text', text: Text): void
    (e: 'deleted_text', text: Text): void
    (e: 'registered_notification', notification: Notification): void
    (e: 'updated_notification', notification: Notification): void
    (e: 'deleted_notification', notification: Notification): void
    (e: 'requested_show_application_config_dialog'): void
    (e: 'requested_reload_application_config'): void
    // KFTL/MKFL はタグを registered_tag で emit しないので、保存完了のこの合図で
    // ページ側がボードツリー/タグツリーを取り直す（useConfigStructSync の resync_structs）
    (e: 'saved_kyou_by_kftl', last_added_request_time: Date, tag_names: Array<string>): void
    // ライフログビューの中で「類似検索」を選んだときだけ上げる（右端の列で開く）。ほかはビューの中のダイアログで開く
    (e: 'requested_open_rykv_dialog', kind: RykvDialogKind, kyou: Kyou): void
}
