'use strict'

import { GkillAPIRequest } from '../gkill-api-request'
import type { FindKyouQuery } from '../find_query/find-kyou-query'

export class GetGPSLogRequest extends GkillAPIRequest {

    start_date: Date

    end_date: Date

    // true なら日付を見ずに、位置情報の全期間を返す
    is_all_period: boolean

    // 返す点の数の上限。超えるとサーバが近い点どうしを省く（最初と最後の点は残る）。0 なら減らさない
    max_points: number

    // この条件（期間・時間帯と曜日・状況・場所）に合う点だけを返す。null なら絞らない。
    // 検索したときの条件のまま渡し、読む日や月は start_date / end_date で指定する
    find_query: FindKyouQuery | null

    // true なら find_query の期間を見ない
    ignores_calendar: boolean

    constructor() {
        super()
        this.start_date = new Date(0)
        this.end_date = new Date(0)
        this.is_all_period = false
        this.max_points = 0
        this.find_query = null
        this.ignores_calendar = false
    }

}


