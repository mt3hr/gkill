'use strict'

import type { GkillError } from "@/classes/api/gkill-error"
import type { Kyou } from "@/classes/datas/kyou"
import type { RykvDialogKind, RykvDialogPayload } from "./rykv-dialog-kind"

export interface MiKyouCountCalendarEmits {
    (e: 'requested_focus_time', time: Date): void
    // カレンダー表示で予定を押したとき（列をその記録まで送る → 既存の Kyou 詳細ダイアログを開く）
    (e: 'requested_scroll_to_kyou', kyou: Kyou): void
    (e: 'requested_open_rykv_dialog', kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload): void
    (e: 'received_errors', errors: Array<GkillError>): void
}
