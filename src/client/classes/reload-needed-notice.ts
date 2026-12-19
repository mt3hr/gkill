// 編集前に読む: .claude/skills/gkill-client-columns/SKILL.md（この領域で必ず守る条件の定義元）
'use strict'

// 記録の追加で一覧を再検索しない理由と却下案:
// documents/adr/0424-do-not-research-columns-on-added-kyou.md

import { i18n } from '@/i18n'
import { GkillMessage } from '@/classes/api/gkill-message'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { info_auto_close_milli_seconds } from '@/classes/use-gkill-message-feed'

/**
 * 追加した記録を、開いている一覧へその場で挿入できなかったときの通知。
 *
 * 以前はその列（ダッシュボードは画面全体）を何も知らせずに再検索していた。記録を1件足すたびに
 * 数十万件の検索が走って一覧が空になり、待たされる。いまは再検索せず、
 * 「再読込すれば出る」ことだけを info で通知する（2.5秒で消える）。
 *
 * **1回の追加で何度呼ばれても、表示中は1枚にする。** 列が複数あるとき・ポート（rudbeckia）で
 * 画面を並べているとき・KFTL で複数行を保存したときに、同じ通知が同時に何枚も届く。
 * info はフィードでまとめない（`use-gkill-message-feed.ts` の push_item）ので、ここで間引く。
 * 状態はモジュールに置く ―― フィードもモジュール単位のシングルトンで、並べた画面はどれも同じ
 * フィードへ出すので、間引きも画面をまたいで1つでよい。
 */

let last_issued_at = Number.NEGATIVE_INFINITY

/**
 * 通知を1件作る。直前の通知がまだ表示中なら空配列を返す（そのまま `received_messages` へ渡してよい）。
 */
export function take_reload_needed_messages(now: number = Date.now()): Array<GkillMessage> {
    if (now - last_issued_at < info_auto_close_milli_seconds) {
        return []
    }
    last_issued_at = now
    const message = new GkillMessage()
    message.message_code = GkillMessageCodes.reload_needed_for_added_kyou
    message.message = i18n.global.t('RELOAD_NEEDED_FOR_ADDED_KYOU_MESSAGE')
    message.level = 'info'
    return [message]
}

/** テスト専用。間引きの状態を初期化する */
export function reset_reload_needed_notice_for_test(): void {
    last_issued_at = Number.NEGATIVE_INFINITY
}
