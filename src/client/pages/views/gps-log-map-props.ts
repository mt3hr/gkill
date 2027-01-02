'use strict'

import type { GPSLogMapMode } from "@/classes/gps-heatmap"
import type { FindKyouQuery } from "@/classes/api/find_query/find-kyou-query"
import type { Kyou } from "@/classes/datas/kyou"
import type { GkillPropsBase } from "./gkill-props-base"

export interface GPSLogMapProps extends GkillPropsBase {
    // 地図に出す期間（経路・訪問・記録で共通）。両方 null なら、経路と訪問は取り込んである位置情報の全期間、
    // 記録は kyous のいちばん古い記録〜新しい記録。
    // 片方だけ null なら、開始は最初の位置情報から、終了は今日の終わりまで
    start_time: Date | null
    end_time: Date | null
    marker_time: Date
    app_content_height: number
    // 経路 / 訪問 / 記録。地図は閉じるとアンマウントされるので、選んだモードは親が持つ
    map_mode: GPSLogMapMode
    // start_time / end_time が、記録や日付を押して選んだ日か。true の間は、元の期間へ戻すアイコンを出し、
    // 「記録」は kyous のうち、その日の記録だけを数える
    is_day_picked: boolean
    // 「経路」「訪問」の位置情報を絞る検索条件（期間・時間帯と曜日・状況・場所だけが効く）。null なら期間だけで出す。
    // 検索したときの条件のまま渡す。日を選んでいても、期間を書き換えない
    find_query: FindKyouQuery | null
    // find_query の列を検索した回数。状況の条件では、打刻を直して検索し直したときに、これが変わったのを見て取り直す
    searched_count?: number
    // 「記録」で数える記録
    kyous: Array<Kyou>
}
