'use strict'

import type { GPSLogMapMode } from "@/classes/gps-heatmap"
import type { Kyou } from "@/classes/datas/kyou"
import type { GkillPropsBase } from "./gkill-props-base"

export interface GPSLogMapProps extends GkillPropsBase {
    start_time: Date
    end_time: Date
    marker_time: Date
    app_content_height: number
    // 経路 / 訪問 / 記録。地図は閉じるとアンマウントされるので、選んだモードは親が持つ
    map_mode: GPSLogMapMode
    // 訪問・記録で集計する期間。両方 null なら kyous のいちばん古い記録〜新しい記録。
    // start_time / end_time（経路に映す日）とは別。記録を押すとそちらは動くが、こちらは動かさない
    heatmap_start_time: Date | null
    heatmap_end_time: Date | null
    // 「記録」で数える記録
    kyous: Array<Kyou>
}
