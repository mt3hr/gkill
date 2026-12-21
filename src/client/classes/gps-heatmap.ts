'use strict'

/**
 * 地図のヒートマップの集計。画面にも通信にも依存しない（描画は google-map-heatmap-overlay.ts、
 * 位置情報の取得は use-gps-heatmap.ts）。
 *
 * 長い期間は1か月ずつ取得しては捨てるので、集計も「古い順に点を足していく」形にしてある。
 * 月の境目をまたぐ滞在や記録も、続きとして数えられる。
 *
 * 数え方と、その理由: documents/adr/0426-gps-heatmap-visits-and-records.md
 */

/** 地図に何を出すか。経路=これまでの線とマーカー、訪問・記録=ヒートマップ */
export type GPSLogMapMode = 'route' | 'visit' | 'record'

export interface GPSHeatmapPoint {
    /** エポックミリ秒 */
    time: number
    lat: number
    lng: number
}

export interface GPSHeatmapCell {
    lat: number
    lng: number
    count: number
}

const MINUTE = 60 * 1000

/** 1マスの大きさ。同じ場所とみなす距離にも使う */
export const GPS_HEATMAP_CELL_METERS = 100
/** これだけ続けていたら「訪問」1回 */
export const GPS_HEATMAP_MIN_STAY_MS = 5 * MINUTE
/** これより短い離脱は同じ訪問の続き。位置情報がこれ以上途切れたら、そこで滞在を区切る */
export const GPS_HEATMAP_SAME_VISIT_GAP_MS = 30 * MINUTE
/** 記録の時刻から、これより離れた位置情報は使わない（handle_get_related_kyous.go の maxPositionGap と同じ） */
export const GPS_HEATMAP_MAX_POSITION_GAP_MS = 15 * MINUTE

const METERS_PER_LAT_DEGREE = 111320
const CELL_LAT_DEGREES = GPS_HEATMAP_CELL_METERS / METERS_PER_LAT_DEGREE

function meters_per_lng_degree(lat: number): number {
    // 極の近くで 0 になると割り算ができなくなるので下限を置く
    return METERS_PER_LAT_DEGREE * Math.max(0.01, Math.cos(lat * Math.PI / 180))
}

function distance_meters(a: { lat: number, lng: number }, b: { lat: number, lng: number }): number {
    // 数百m以内かどうかを見るだけなので、平面とみなした近似で足りる
    const dy = (a.lat - b.lat) * METERS_PER_LAT_DEGREE
    const dx = (a.lng - b.lng) * meters_per_lng_degree(a.lat)
    return Math.sqrt(dx * dx + dy * dy)
}

/**
 * 約100m四方のマスごとの回数。
 *
 * マスの境目にある場所（自宅など）は、位置情報の数十mのぶれで隣のマスと半分ずつに割れてしまう。
 * 隣のマスで先に数えた場所が100m以内にあれば、そこへ足す。
 */
class CellCounter {
    private readonly cells = new Map<string, GPSHeatmapCell>()

    add(lat: number, lng: number): GPSHeatmapCell {
        const row = Math.floor(lat / CELL_LAT_DEGREES)
        let nearest: GPSHeatmapCell | null = null
        let nearest_distance = GPS_HEATMAP_CELL_METERS
        for (let r = row - 1; r <= row + 1; r++) {
            const col = CellCounter.col_of(r, lng)
            for (let c = col - 1; c <= col + 1; c++) {
                const cell = this.cells.get(`${r}:${c}`)
                if (!cell) {
                    continue
                }
                const distance = distance_meters(cell, { lat, lng })
                if (distance <= nearest_distance) {
                    nearest = cell
                    nearest_distance = distance
                }
            }
        }
        if (nearest) {
            nearest.count++
            return nearest
        }
        const cell = { lat, lng, count: 1 }
        const key = `${row}:${CellCounter.col_of(row, lng)}`
        const existing = this.cells.get(key)
        if (existing) {
            // 同じマスの対角（100m より離れている）。マスは同じなので、そこへ足す
            existing.count++
            return existing
        }
        this.cells.set(key, cell)
        return cell
    }

    to_array(): Array<GPSHeatmapCell> {
        return [...this.cells.values()]
    }

    private static col_of(row: number, lng: number): number {
        // 経度1度の長さは緯度で変わる。行ごとに同じ幅にしないと、同じ行のマスが重なる
        return Math.floor(lng / (GPS_HEATMAP_CELL_METERS / meters_per_lng_degree(row * CELL_LAT_DEGREES)))
    }
}

/**
 * 「訪問」の集計。同じ場所に5分以上いたら1回、30分以上離れて戻ったら2回目。
 * 通り過ぎただけの道は数えない。点は**古い順**に渡すこと。
 */
export class VisitHeatmapAggregator {
    private readonly counter = new CellCounter()
    // いま続いている滞在。中心は、含まれる点の平均
    private stay: { lat: number, lng: number, point_count: number, start: number, end: number } | null = null
    // マスごとの、最後の訪問が終わった時刻
    private readonly last_visit_ends = new Map<GPSHeatmapCell, number>()

    add_points(points: ReadonlyArray<GPSHeatmapPoint>): void {
        for (let i = 0; i < points.length; i++) {
            this.add_point(points[i])
        }
    }

    finish(): Array<GPSHeatmapCell> {
        this.close_stay()
        return this.counter.to_array()
    }

    private add_point(point: GPSHeatmapPoint): void {
        const stay = this.stay
        if (stay
            && point.time - stay.end < GPS_HEATMAP_SAME_VISIT_GAP_MS
            && distance_meters(stay, point) <= GPS_HEATMAP_CELL_METERS) {
            stay.point_count++
            stay.lat += (point.lat - stay.lat) / stay.point_count
            stay.lng += (point.lng - stay.lng) / stay.point_count
            stay.end = point.time
            return
        }
        this.close_stay()
        this.stay = { lat: point.lat, lng: point.lng, point_count: 1, start: point.time, end: point.time }
    }

    private close_stay(): void {
        const stay = this.stay
        this.stay = null
        if (!stay || stay.end - stay.start < GPS_HEATMAP_MIN_STAY_MS) {
            return
        }
        const cell = this.counter.add(stay.lat, stay.lng)
        const last_end = this.last_visit_ends.get(cell)
        if (last_end !== undefined && stay.start - last_end < GPS_HEATMAP_SAME_VISIT_GAP_MS) {
            // 短い離脱から戻った。同じ訪問の続きなので、足した1回を取り消す
            cell.count--
        }
        this.last_visit_ends.set(cell, stay.end)
    }
}

/**
 * 「記録」の集計。記録1件ごとに、前後15分以内でいちばん近い位置のマスへ1件足す。
 * 位置が無い記録は数えず、件数だけ返す。点は**古い順**に渡すこと。
 */
export class RecordHeatmapAggregator {
    private readonly counter = new CellCounter()
    private readonly record_times: Array<number>
    private next_index = 0
    private previous_point: GPSHeatmapPoint | null = null
    private missing_count = 0

    constructor(record_times: ReadonlyArray<number>) {
        this.record_times = [...record_times].sort((a, b) => a - b)
    }

    add_points(points: ReadonlyArray<GPSHeatmapPoint>): void {
        for (let i = 0; i < points.length; i++) {
            const point = points[i]
            while (this.next_index < this.record_times.length && this.record_times[this.next_index] <= point.time) {
                this.place(this.record_times[this.next_index], this.previous_point, point)
                this.next_index++
            }
            this.previous_point = point
        }
    }

    finish(): { cells: Array<GPSHeatmapCell>, missing_count: number } {
        for (; this.next_index < this.record_times.length; this.next_index++) {
            this.place(this.record_times[this.next_index], this.previous_point, null)
        }
        return { cells: this.counter.to_array(), missing_count: this.missing_count }
    }

    private place(time: number, before: GPSHeatmapPoint | null, after: GPSHeatmapPoint | null): void {
        const before_gap = before ? time - before.time : Infinity
        const after_gap = after ? after.time - time : Infinity
        const nearest = before_gap <= after_gap ? before : after
        if (!nearest || Math.min(before_gap, after_gap) > GPS_HEATMAP_MAX_POSITION_GAP_MS) {
            this.missing_count++
            return
        }
        this.counter.add(nearest.lat, nearest.lng)
    }
}

/**
 * 色の濃さ（0〜1）。回数の平方根で決める。
 * 回数そのままだと、自宅のように突出した1か所のせいで、ほかの場所がほとんど見えなくなる。
 */
export function heatmap_intensity(count: number, max_count: number): number {
    return max_count <= 0 ? 0 : Math.sqrt(Math.min(count, max_count) / max_count)
}

/**
 * 期間を現地時刻の月ごとに分ける。長い期間の位置情報を一度に持たないため。
 * GPSLog の取得は両端を含むので、次の月の開始と重ならないように1ミリ秒前で切る。
 */
export function split_period_by_month(start: number, end: number): Array<{ start: number, end: number }> {
    const chunks = new Array<{ start: number, end: number }>()
    let chunk_start = start
    while (chunk_start <= end) {
        const date = new Date(chunk_start)
        const next_month = new Date(date.getFullYear(), date.getMonth() + 1, 1).getTime()
        chunks.push({ start: chunk_start, end: Math.min(end, next_month - 1) })
        chunk_start = next_month
    }
    return chunks
}
