'use strict'

import type { Kyou } from "@/classes/datas/kyou"
import type { GkillPropsBase } from "./gkill-props-base"

export interface KyouCountCalendarProps extends GkillPropsBase {
    kyous: Array<Kyou>
    for_mi: boolean
    // 親がv-showで隠しているときfalse。falseの間は件数集計をスキップし、表示時に追いつく
    // (数十万件のkyousを見えないカレンダーへ全件集計しないため)。書き忘れ防止のため必須
    is_active: boolean
    // 「件数表示 / カレンダー表示」の切替を出すか。rykv の列だけ true。
    // 共有ページ（shared-rykv-view / shared-mi-view）は件数表示のまま（切替を出さない）
    enable_calendar_view: boolean
    // カレンダー表示の大きさの基準。ダイアログ（ポート）の中では画面ではなく箱が基準なので
    // 100vh ではなく親の値を使う（gkill-client-rudbeckia スキル）
    app_content_height: number
    app_content_width: number
}
