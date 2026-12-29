'use strict'

import { computed, onScopeDispose, ref, shallowRef, toRaw, watch, type Ref } from 'vue'
import type { GkillAPI } from '@/classes/api/gkill-api'
import type { GkillError } from '@/classes/api/gkill-error'
import { GetGPSLogRequest } from '@/classes/api/req_res/get-gps-log-request'
import type { GPSLog } from '@/classes/datas/gps-log'
import type { Kyou } from '@/classes/datas/kyou'
import { log_unless_aborted } from '@/classes/abort-error'
import {
    GPS_HEATMAP_MAX_POSITION_GAP_MS, RecordHeatmapAggregator, VisitHeatmapAggregator, split_period_by_month,
    type GPSHeatmapCell, type GPSHeatmapPoint, type GPSLogMapMode,
} from '@/classes/gps-heatmap'

export interface GPSHeatmapResult {
    mode: GPSLogMapMode
    cells: Array<GPSHeatmapCell>
    max_count: number
    /** 前後15分以内に位置情報が無く、数えられなかった記録の件数（「記録」だけ） */
    missing_count: number
}

// 検索中は一覧が空→結果と続けて変わる。落ち着いてから1回だけ集計する
const RECALCULATE_DELAY_MS = 200

// 全期間を2点まで減らして取ると、最初と最後の点だけが返る（両端は必ず残る）。期間を知るのに使う
const MAX_POINTS_FOR_PERIOD = 2

function to_points(gps_logs: ReadonlyArray<GPSLog>): Array<GPSHeatmapPoint> {
    const points = new Array<GPSHeatmapPoint>()
    for (let i = 0; i < gps_logs.length; i++) {
        const point = {
            time: gps_logs[i].related_time.getTime(),
            lat: Number(gps_logs[i].latitude),
            lng: Number(gps_logs[i].longitude),
        }
        if (Number.isFinite(point.time) && Number.isFinite(point.lat) && Number.isFinite(point.lng)) {
            points.push(point)
        }
    }
    // サーバの応答は新しい順。集計は古い順に足す
    return points.sort((a, b) => a.time - b.time)
}

/**
 * ヒートマップのために位置情報を取って集計する。
 *
 * サーバには新しい API を足さず `get_gps_log` だけを使うので、共有ページと
 * 「HTML で出力」したファイル（通信せず手元の位置情報を返す）でも同じように動く。
 * 長い期間の位置情報を一度に持たないように、1か月ずつ取って集計したら捨てる。
 */
export function useGPSHeatmap(options: {
    get_gkill_api: () => GkillAPI,
    get_mode: () => GPSLogMapMode,
    /** 地図を読み込み終えたか。描けない間は取得もしない */
    is_map_ready: () => boolean,
    get_kyous: () => Array<Kyou>,
    /** 集計する期間。両方 null なら、訪問は位置情報の全期間、記録は一覧のいちばん古い記録〜新しい記録 */
    get_start_time: () => Date | null,
    get_end_time: () => Date | null,
    on_received_errors: (errors: Array<GkillError>) => void,
}) {
    // ── State refs ──
    const result: Ref<GPSHeatmapResult | null> = shallowRef(null)
    const is_calculating = ref(false)
    const is_failed = ref(false)
    const progress_done = ref(0)
    const progress_total = ref(0)
    // 位置情報の最初と最後の時刻。「訪問」で開始か終了の指定が無いときだけ、集計の前に取る
    const position_period: Ref<{ start: number, end: number } | null> = shallowRef(null)

    let run_seq = 0
    let abort_controller: AbortController | null = null
    let timer: ReturnType<typeof setTimeout> | null = null

    // ── Computed ──
    const record_times = computed<Array<number>>(() => {
        if (options.get_mode() !== 'record') {
            return []
        }
        // 数十万件になりうるので、要素は reactive を外して読む。配列の差し替えと増減だけを追えば足りる
        const kyous = options.get_kyous()
        const length = kyous.length
        const raw_kyous = toRaw(kyous)
        const times = new Array<number>()
        for (let i = 0; i < length; i++) {
            const time = toRaw(raw_kyous[i])?.related_time?.getTime()
            if (time !== undefined && Number.isFinite(time)) {
                times.push(time)
            }
        }
        return times
    })

    const period = computed<{ start: number, end: number } | null>(() => {
        if (options.get_mode() === 'route') {
            return null
        }
        const is_visit = options.get_mode() === 'visit'
        const start_time = options.get_start_time()
        const end_time = options.get_end_time()
        // 未来の位置情報は無いので、今日の終わりまでにする
        const today = new Date()
        today.setHours(23, 59, 59, 999)

        let start = start_time?.getTime() ?? null
        let end = end_time?.getTime() ?? null
        if (start === null && end === null) {
            const exported = options.get_gkill_api().get_exported_gps_log_window()
            if (exported) {
                return { start: exported.start_time.getTime(), end: exported.end_time.getTime() }
            }
        }
        if (start === null) {
            start = is_visit
                ? position_period.value?.start ?? Infinity
                : record_times.value.reduce((min, time) => Math.min(min, time), Infinity)
        }
        if (end === null) {
            // 開始だけが決まっているなら今日まで
            if (start_time) {
                end = today.getTime()
            } else {
                end = is_visit
                    ? position_period.value?.end ?? -Infinity
                    : record_times.value.reduce((max, time) => Math.max(max, time), -Infinity)
            }
        }
        end = Math.min(end, today.getTime())
        return Number.isFinite(start) && Number.isFinite(end) && start <= end ? { start, end } : null
    })

    // 記録の追加・再読み込みで配列が差し替わっても、時刻が同じなら取り直さない。
    // 「訪問」は記録を使わないので、期間が同じなら一覧が変わっても取り直さない
    const input_key = computed(() => {
        const mode = options.get_mode()
        if (mode === 'route' || !options.is_map_ready()) {
            return ''
        }
        if (mode === 'visit') {
            // 位置情報の期間は集計の中で取るので、ここには含めない（含めると、取るたびに集計し直す）
            return [mode, options.get_start_time()?.getTime(), options.get_end_time()?.getTime()].join('|')
        }
        let hash = 0
        for (let i = 0; i < record_times.value.length; i++) {
            hash = (hash * 31 + record_times.value[i] % 2147483647) % 9007199254
        }
        return [mode, period.value?.start, period.value?.end, `${record_times.value.length}:${hash}`].join('|')
    })

    // ── Watchers ──
    watch(input_key, (key) => {
        cancel()
        result.value = null
        position_period.value = null
        is_failed.value = false
        if (key === '') {
            return
        }
        is_calculating.value = true
        timer = setTimeout(() => {
            timer = null
            void calculate()
        }, RECALCULATE_DELAY_MS)
    }, { immediate: true })

    onScopeDispose(() => cancel())

    // ── Internal helpers ──
    function cancel(): void {
        run_seq++
        if (timer !== null) {
            clearTimeout(timer)
            timer = null
        }
        abort_controller?.abort()
        abort_controller = null
        is_calculating.value = false
        progress_done.value = 0
        progress_total.value = 0
    }

    async function calculate(): Promise<void> {
        const mode = options.get_mode()
        const seq = ++run_seq
        const is_current = () => seq === run_seq
        const controller = new AbortController()
        abort_controller = controller
        const get_gps_logs = async (set_condition: (req: GetGPSLogRequest) => void): Promise<Array<GPSLog> | null> => {
            const req = new GetGPSLogRequest()
            req.abort_controller = controller
            set_condition(req)
            const res = await options.get_gkill_api().get_gps_log(req)
            if (!is_current()) {
                return null
            }
            if (res.errors && res.errors.length !== 0) {
                is_failed.value = true
                options.on_received_errors(res.errors)
                return null
            }
            return res.gps_logs
        }
        try {
            // 出力 HTML では埋め込んだ位置情報の期間が分かっているので、取らなくても period が決まる
            if (mode === 'visit' && !options.get_start_time() && period.value === null) {
                const gps_logs = await get_gps_logs(req => {
                    req.is_all_period = true
                    req.max_points = MAX_POINTS_FOR_PERIOD
                })
                if (!gps_logs) {
                    return
                }
                const points = to_points(gps_logs)
                if (points.length !== 0) {
                    position_period.value = { start: points[0].time, end: points[points.length - 1].time }
                }
            }
            const target_period = period.value
            const visits = new VisitHeatmapAggregator()
            const records = new RecordHeatmapAggregator(mode === 'record' ? record_times.value : [])
            if (target_period) {
                // 期間の端の記録も、少し外側にある位置と結び付けられるようにする
                const margin = mode === 'record' ? GPS_HEATMAP_MAX_POSITION_GAP_MS : 0
                let chunks = split_period_by_month(target_period.start - margin, target_period.end + margin)
                if (mode === 'record') {
                    // 記録の無い月は取らない。古い記録が1件混ざっただけで、何百か月ぶんも取りに行かないように
                    chunks = keep_chunks_with_records(chunks, record_times.value)
                }
                progress_total.value = chunks.length
                for (let i = 0; i < chunks.length; i++) {
                    const gps_logs = await get_gps_logs(req => {
                        req.start_date = new Date(chunks[i].start)
                        req.end_date = new Date(chunks[i].end)
                    })
                    if (!gps_logs) {
                        return
                    }
                    const points = to_points(gps_logs)
                    if (mode === 'record') {
                        records.add_points(points)
                    } else {
                        visits.add_points(points)
                    }
                    progress_done.value = i + 1
                }
            }
            const record_result = records.finish()
            const cells = mode === 'record' ? record_result.cells : visits.finish()
            result.value = {
                mode: mode,
                cells: cells,
                max_count: cells.reduce((max, cell) => Math.max(max, cell.count), 0),
                missing_count: record_result.missing_count,
            }
        } catch (err: unknown) {
            if (is_current()) {
                is_failed.value = true
            }
            log_unless_aborted(err)
        } finally {
            if (is_current()) {
                is_calculating.value = false
                abort_controller = null
            }
        }
    }

    return {
        // State
        result,
        is_calculating,
        is_failed,
        progress_done,
        progress_total,

        // Computed
        period,
    }
}

function keep_chunks_with_records(
    chunks: Array<{ start: number, end: number }>,
    record_times: ReadonlyArray<number>,
): Array<{ start: number, end: number }> {
    const sorted = [...record_times].sort((a, b) => a - b)
    let index = 0
    return chunks.filter(chunk => {
        const from = chunk.start - GPS_HEATMAP_MAX_POSITION_GAP_MS
        while (index < sorted.length && sorted[index] < from) {
            index++
        }
        return index < sorted.length && sorted[index] <= chunk.end + GPS_HEATMAP_MAX_POSITION_GAP_MS
    })
}
