'use strict'

import { hydrate_all } from '@/classes/api/hydrate'

/** 位置情報が続けて検索条件に合った時刻の範囲（両端を含む）。地図の線をつなぐのは、1つの範囲の中だけ */
export class GPSLogRange {

    start_time: Date

    end_time: Date

    constructor() {
        this.start_time = new Date(0)
        this.end_time = new Date(0)
    }

}

/** 応答や埋め込みの範囲を読む。項目が無ければ null（条件で絞っていない・古いサーバや古い出力） */
export function hydrate_gps_log_ranges(source: unknown): Array<GPSLogRange> | null {
    return Array.isArray(source) ? hydrate_all(source, () => new GPSLogRange()) : null
}
