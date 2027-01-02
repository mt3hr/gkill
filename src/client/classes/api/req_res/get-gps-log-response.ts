'use strict'

import { GPSLog } from '@/classes/datas/gps-log'
import type { GPSLogRange } from '@/classes/datas/gps-log-range'
import { GkillAPIResponse } from '../gkill-api-response'

export class GetGPSLogResponse extends GkillAPIResponse {

    gps_logs: Array<GPSLog>

    // 続けて条件に合った時刻の範囲（古い順）。null なら、条件で絞っていない
    matched_ranges: Array<GPSLogRange> | null

    constructor() {
        super()
        this.gps_logs = new Array<GPSLog>()
        this.matched_ranges = null
    }

}


