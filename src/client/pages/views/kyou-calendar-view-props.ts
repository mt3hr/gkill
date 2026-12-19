'use strict'

import type { Kyou } from "@/classes/datas/kyou"
import type { GkillPropsBase } from "./gkill-props-base"

export interface KyouCalendarViewProps extends GkillPropsBase {
    // 列の検索結果（focused_kyous_list）。型付きデータは持たない前提で受ける
    kyous: Array<Kyou>
    // 親が v-show で隠しているとき false。false の間はまとめ直しもペイロードの取得もしない
    is_active: boolean
    // カレンダー本体（切替の行を除く）に使える高さ・幅。ダイアログの中では画面ではなく箱が基準なので
    // 100vh を使わず親から受ける（gkill-client-rudbeckia スキル）
    height: number
    width: number
}
