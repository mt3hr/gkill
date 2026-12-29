'use strict'

import { GkillAPIRequest } from '../gkill-api-request'

export class GetGPSLogRequest extends GkillAPIRequest {

    start_date: Date

    end_date: Date

    // true なら日付を見ずに、位置情報の全期間を返す
    is_all_period: boolean

    // 返す点の数の上限。超えるとサーバが近い点どうしを省く（最初と最後の点は残る）。0 なら減らさない
    max_points: number

    constructor() {
        super()
        this.start_date = new Date(0)
        this.end_date = new Date(0)
        this.is_all_period = false
        this.max_points = 0
    }

}


