/**
 * ヒートマップの取得（1か月ずつ）・中断・期間の決め方。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, reactive, type EffectScope } from 'vue'
import '@/classes/api/gkill-api'
import type { GkillAPI } from '@/classes/api/gkill-api'
import type { GetGPSLogRequest } from '@/classes/api/req_res/get-gps-log-request'
import { GkillError } from '@/classes/api/gkill-error'
import type { Kyou } from '@/classes/datas/kyou'
import type { GPSLogMapMode } from '@/classes/gps-heatmap'
import { useGPSHeatmap } from '@/classes/use-gps-heatmap'
import { build_gps_log_condition } from '@/classes/gps-log-condition'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'

const NOW = new Date(2026, 5, 15, 12, 0, 0, 0)

function kyou_at(time: Date): Kyou {
    return { related_time: time } as unknown as Kyou
}

/** 毎時0分〜10分に同じ場所にいた位置情報を、サーバと同じ新しい順で返す */
function gps_logs_of(req: GetGPSLogRequest) {
    const start = req.start_date.getTime()
    return [
        { related_time: new Date(start + 10 * 60000), latitude: 35, longitude: 139 },
        { related_time: new Date(start), latitude: 35, longitude: 139 },
    ]
}

describe('useGPSHeatmap', () => {
    let scope: EffectScope
    let get_gps_log: ReturnType<typeof vi.fn>
    let exported_window: { start_time: Date, end_time: Date } | null
    let state: { mode: GPSLogMapMode, ready: boolean, start: Date | null, end: Date | null, is_day_picked: boolean, kyous: Array<Kyou>, find_query: FindKyouQuery | null }
    let errors: Array<unknown>

    beforeEach(() => {
        vi.useFakeTimers({ now: NOW })
        scope = effectScope()
        exported_window = null
        errors = []
        get_gps_log = vi.fn(async (req: GetGPSLogRequest) => ({ errors: [], messages: [], gps_logs: gps_logs_of(req) }))
        state = reactive({
            mode: 'visit' as GPSLogMapMode, ready: true,
            start: new Date(2026, 0, 1), end: new Date(2026, 2, 31, 23, 59, 59, 999),
            is_day_picked: false, kyous: [], find_query: null,
        }) as typeof state
    })
    afterEach(() => {
        scope.stop()
        vi.useRealTimers()
    })

    function build() {
        return scope.run(() => useGPSHeatmap({
            get_gkill_api: () => ({ get_gps_log, get_exported_gps_log_window: () => exported_window }) as unknown as GkillAPI,
            get_mode: () => state.mode,
            is_map_ready: () => state.ready,
            get_kyous: () => state.kyous,
            get_start_time: () => state.start,
            get_end_time: () => state.end,
            is_day_picked: () => state.is_day_picked,
            get_condition: () => build_gps_log_condition(state.find_query, null, false),
            on_received_errors: (e) => errors.push(...e),
        }))!
    }

    async function settle() {
        await nextTick()
        await vi.runAllTimersAsync()
    }

    it('1か月ずつ取って集計する', async () => {
        const heatmap = build()
        await settle()
        expect(get_gps_log).toHaveBeenCalledTimes(3)
        expect(heatmap.result.value).toMatchObject({ mode: 'visit', max_count: 3, missing_count: 0 })
        expect(heatmap.is_calculating.value).toBe(false)
    })

    it('経路のとき・地図を読み込み終えていないときは取りに行かない', async () => {
        state.mode = 'route'
        build()
        await settle()
        state.ready = false
        state.mode = 'visit'
        await settle()
        expect(get_gps_log).not.toHaveBeenCalled()
        state.ready = true
        await settle()
        expect(get_gps_log).toHaveBeenCalledTimes(3)
    })

    it('途中で切り替えたら前の取得を止め、古い結果を出さない', async () => {
        let release: (() => void) | null = null
        const requests = new Array<GetGPSLogRequest>()
        get_gps_log.mockImplementationOnce((req: GetGPSLogRequest) => {
            requests.push(req)
            return new Promise(resolve => {
                release = () => resolve({ errors: [], messages: [], gps_logs: gps_logs_of(req) })
            })
        })
        const heatmap = build()
        await settle()
        state.mode = 'route'
        await nextTick()
        expect(requests[0].abort_controller.signal.aborted).toBe(true)
        release!()
        await settle()
        expect(heatmap.result.value).toBeNull()
        expect(get_gps_log).toHaveBeenCalledTimes(1)
    })

    it('地図を閉じたら続きを取りに行かない', async () => {
        const requests = new Array<GetGPSLogRequest>()
        get_gps_log.mockImplementation((req: GetGPSLogRequest) => {
            requests.push(req)
            return new Promise(() => { })
        })
        build()
        await settle()
        scope.stop()
        expect(requests).toHaveLength(1)
        expect(requests[0].abort_controller.signal.aborted).toBe(true)
    })

    it('訪問は、期間の指定が無ければ位置情報の全期間。一覧の記録には左右されない', async () => {
        state.start = null
        state.end = null
        state.kyous = [kyou_at(new Date(2026, 4, 1))]
        const oldest = new Date(2026, 1, 10, 8)
        const newest = new Date(2026, 3, 5, 9)
        get_gps_log.mockImplementation(async (req: GetGPSLogRequest) => ({
            errors: [], messages: [],
            // サーバと同じ新しい順
            gps_logs: req.is_all_period
                ? [{ related_time: newest, latitude: 35, longitude: 139 }, { related_time: oldest, latitude: 35, longitude: 139 }]
                : gps_logs_of(req),
        }))
        const heatmap = build()
        await settle()
        expect(heatmap.period.value).toEqual({ start: oldest.getTime(), end: newest.getTime() })

        const requests = get_gps_log.mock.calls.map(call => call[0] as GetGPSLogRequest)
        // 期間を知るための1回（両端の2点だけ）と、2月〜4月の3か月
        expect(requests.map(req => [req.is_all_period, req.max_points])).toEqual([[true, 2], [false, 0], [false, 0], [false, 0]])
        expect(requests[1].start_date.getTime()).toBe(oldest.getTime())
        expect(requests[3].end_date.getTime()).toBe(newest.getTime())
        expect(heatmap.result.value).toMatchObject({ mode: 'visit', max_count: 3 })

        state.kyous = [kyou_at(new Date(2025, 0, 1))]
        await settle()
        expect(get_gps_log, '一覧が変わっただけで集計し直している').toHaveBeenCalledTimes(4)
    })

    it('訪問で終わりだけ決めたら、最初の位置情報から', async () => {
        state.start = null
        state.end = new Date(2026, 2, 31, 23, 59, 59, 999)
        const oldest = new Date(2026, 2, 10, 8)
        get_gps_log.mockImplementation(async (req: GetGPSLogRequest) => ({
            errors: [], messages: [],
            gps_logs: req.is_all_period ? [{ related_time: oldest, latitude: 35, longitude: 139 }] : gps_logs_of(req),
        }))
        const heatmap = build()
        await settle()
        expect(heatmap.period.value).toEqual({ start: oldest.getTime(), end: state.end.getTime() })
        expect(get_gps_log).toHaveBeenCalledTimes(2)
    })

    it('記録は、期間の指定が無ければ一覧のいちばん古い記録〜新しい記録。未来は今日まで', async () => {
        state.mode = 'record'
        state.start = null
        state.end = null
        state.kyous = [kyou_at(new Date(2027, 0, 1)), kyou_at(new Date(2026, 3, 10, 8)), kyou_at(new Date(2026, 4, 1))]
        const heatmap = build()
        await settle()
        expect(heatmap.period.value).toEqual({
            start: new Date(2026, 3, 10, 8).getTime(),
            end: new Date(2026, 5, 15, 23, 59, 59, 999).getTime(),
        })
    })

    it('「HTML で出力」したファイルで期間の指定が無ければ、埋め込んだ位置情報の期間', async () => {
        state.start = null
        state.end = null
        exported_window = { start_time: new Date(2025, 0, 1), end_time: new Date(2025, 0, 2) }
        const heatmap = build()
        await settle()
        expect(heatmap.period.value).toEqual({ start: exported_window.start_time.getTime(), end: exported_window.end_time.getTime() })
    })

    it('記録は、記録のある月だけ取り、位置の分からない件数を出す', async () => {
        state.mode = 'record'
        state.start = new Date(2000, 0, 1)
        state.kyous = [kyou_at(new Date(2026, 1, 1, 0, 5)), kyou_at(new Date(2026, 1, 10))]
        const heatmap = build()
        await settle()
        // 2月1日0:05 の記録は、1月末の位置とも結び付きうるので1月も取る
        expect(get_gps_log).toHaveBeenCalledTimes(2)
        expect(heatmap.result.value).toMatchObject({ max_count: 1, missing_count: 1 })
    })

    it('地図で日を選んだら、その日の記録だけを数える。ほかの日の記録を「位置が分からない」に入れない', async () => {
        state.mode = 'record'
        state.start = new Date(2026, 1, 10)
        state.end = new Date(2026, 1, 10, 23, 59, 59, 999)
        state.kyous = [kyou_at(new Date(2026, 1, 10)), kyou_at(new Date(2026, 1, 20)), kyou_at(new Date(2026, 2, 5))]
        state.is_day_picked = true
        const heatmap = build()
        await settle()
        expect(heatmap.result.value?.missing_count).toBe(0)
        expect(heatmap.result.value?.max_count).toBe(1)

        // 検索の期間へ戻したら、一覧の記録を全部数える
        state.is_day_picked = false
        state.start = new Date(2026, 1, 1)
        state.end = new Date(2026, 2, 31, 23, 59, 59, 999)
        await settle()
        const result = heatmap.result.value!
        expect(result.cells.reduce((sum, cell) => sum + cell.count, 0) + result.missing_count).toBe(3)
    })

    it('時刻の変わらない一覧の差し替えでは取り直さず、記録が増えたら取り直す', async () => {
        state.mode = 'record'
        state.end = new Date(2026, 0, 31, 23, 59, 59, 999)
        state.kyous = [kyou_at(new Date(2026, 0, 2))]
        build()
        await settle()
        const first = get_gps_log.mock.calls.length
        state.kyous = [kyou_at(new Date(2026, 0, 2))]
        await settle()
        expect(get_gps_log.mock.calls.length).toBe(first)
        state.kyous.push(kyou_at(new Date(2026, 0, 3)))
        await settle()
        expect(get_gps_log.mock.calls.length).toBeGreaterThan(first)
    })

    it('記録で開始だけ決めたら今日の終わりまで、終わりだけ決めたら一覧のいちばん古い記録から', async () => {
        state.mode = 'record'
        state.kyous = [kyou_at(new Date(2026, 3, 10, 8)), kyou_at(new Date(2026, 4, 1))]
        state.start = new Date(2026, 2, 1)
        state.end = null
        const heatmap = build()
        await settle()
        expect(heatmap.period.value).toEqual({
            start: new Date(2026, 2, 1).getTime(),
            end: new Date(2026, 5, 15, 23, 59, 59, 999).getTime(),
        })

        state.start = null
        state.end = new Date(2026, 4, 31, 23, 59, 59, 999)
        await settle()
        expect(heatmap.period.value).toEqual({
            start: new Date(2026, 3, 10, 8).getTime(),
            end: new Date(2026, 4, 31, 23, 59, 59, 999).getTime(),
        })
    })

    it('期間の指定も位置情報も無ければ、月ごとには取りに行かずに空の結果を出す', async () => {
        state.start = null
        state.end = null
        get_gps_log.mockResolvedValue({ errors: [], messages: [], gps_logs: [] })
        const heatmap = build()
        await settle()
        expect(heatmap.period.value).toBeNull()
        expect(get_gps_log).toHaveBeenCalledTimes(1)
        expect(heatmap.result.value).toMatchObject({ cells: [], max_count: 0 })
        expect(heatmap.is_calculating.value).toBe(false)
    })

    it('記録で期間も記録も無ければ、取りに行かずに空の結果を出す', async () => {
        state.mode = 'record'
        state.start = null
        state.end = null
        const heatmap = build()
        await settle()
        expect(heatmap.period.value).toBeNull()
        expect(get_gps_log).not.toHaveBeenCalled()
        expect(heatmap.result.value).toMatchObject({ cells: [], max_count: 0 })
        expect(heatmap.is_calculating.value).toBe(false)
    })

    it('通信が例外で失敗したら、失敗として出す。条件を変えると消えて、取り直す', async () => {
        const console_error = vi.spyOn(console, 'error').mockImplementation(() => { })
        get_gps_log.mockRejectedValueOnce(new Error('通信の失敗（テスト用）'))
        const heatmap = build()
        await settle()
        expect(heatmap.is_failed.value).toBe(true)
        expect(heatmap.is_calculating.value).toBe(false)
        expect(heatmap.result.value).toBeNull()
        expect(errors, 'サーバが返したエラーではないので、画面の右上には出さない').toEqual([])
        expect(console_error).toHaveBeenCalledTimes(1)

        state.end = new Date(2026, 0, 31, 23, 59, 59, 999)
        await settle()
        expect(heatmap.is_failed.value).toBe(false)
        expect(heatmap.result.value).toMatchObject({ mode: 'visit', max_count: 1 })
        console_error.mockRestore()
    })

    it('途中で切り替えて中断した取得は、失敗として出さない', async () => {
        const console_error = vi.spyOn(console, 'error').mockImplementation(() => { })
        get_gps_log.mockImplementationOnce((req: GetGPSLogRequest) => new Promise((_resolve, reject) => {
            req.abort_controller.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
        }))
        const heatmap = build()
        await settle()
        state.end = new Date(2026, 0, 31, 23, 59, 59, 999)
        await settle()
        expect(heatmap.is_failed.value).toBe(false)
        expect(heatmap.is_calculating.value).toBe(false)
        expect(heatmap.result.value).toMatchObject({ mode: 'visit', max_count: 1 })
        expect(console_error).not.toHaveBeenCalled()
        console_error.mockRestore()
    })

    it('エラーが返ったら止めて、そのことを出す', async () => {
        const error = new GkillError()
        get_gps_log.mockResolvedValue({ errors: [error], messages: [], gps_logs: [] })
        const heatmap = build()
        await settle()
        expect(errors).toHaveLength(1)
        expect(get_gps_log).toHaveBeenCalledTimes(1)
        expect(heatmap.is_failed.value).toBe(true)
        expect(heatmap.is_calculating.value).toBe(false)
        expect(heatmap.result.value).toBeNull()
    })

    describe('検索条件', () => {
        function friend_query(): FindKyouQuery {
            const query = new FindKyouQuery()
            query.timeis_keywords = '友人A'
            query.timeis_words = []
            return query
        }

        it('訪問だけが条件を送る。記録は一覧がもう条件で選ばれているので送らない', async () => {
            state.find_query = new FindKyouQuery()
            build()
            await settle()
            expect(get_gps_log.mock.calls.map(call => call[0].find_query !== null), '状況の条件が無ければ、月の数だけ取る').toEqual([true, true, true])

            get_gps_log.mockClear()
            state.kyous = [kyou_at(new Date(2026, 1, 10))]
            state.mode = 'record'
            await settle()
            expect(get_gps_log.mock.calls.map(call => call[0].find_query)).toEqual([null])
        })

        it('「HTML で出力」したファイルでも、期間の無い列の期間は、列の条件に合った位置の端で決める', async () => {
            state.start = null
            state.end = null
            state.find_query = new FindKyouQuery()
            exported_window = { start_time: new Date(2020, 0, 1), end_time: new Date(2026, 0, 2) }
            const points = gps_logs_of({ start_date: new Date(2025, 3, 1) } as GetGPSLogRequest)
            get_gps_log.mockResolvedValue({ errors: [], messages: [], gps_logs: points })
            const heatmap = build()
            await settle()
            expect(heatmap.period.value).toEqual({ start: points[1].related_time.getTime(), end: points[0].related_time.getTime() })
        })

        it('状況の条件があれば、先に合う範囲を聞いて、その月だけを取る', async () => {
            state.find_query = friend_query()
            get_gps_log.mockImplementation(async (req: GetGPSLogRequest) => ({
                errors: [], messages: [], gps_logs: gps_logs_of(req),
                matched_ranges: [{ start_time: new Date(2026, 1, 10, 12), end_time: new Date(2026, 1, 10, 13) }],
            }))
            const heatmap = build()
            await settle()
            const requests = get_gps_log.mock.calls.map(call => call[0] as GetGPSLogRequest)
            expect(requests.map(req => [req.start_date.getMonth(), req.end_date.getMonth(), req.max_points])).toEqual([[0, 2, 2], [1, 1, 0]])
            expect(heatmap.result.value).toMatchObject({ mode: 'visit', max_count: 1 })
        })

        it('期間の指定が無いときは、期間を知るための1回で範囲も分かるので、もう一度は聞かない', async () => {
            state.start = null
            state.end = null
            state.find_query = friend_query()
            const oldest = new Date(2026, 0, 10, 12)
            const newest = new Date(2026, 3, 10, 12)
            get_gps_log.mockImplementation(async (req: GetGPSLogRequest) => ({
                errors: [], messages: [],
                gps_logs: req.is_all_period ? [{ related_time: newest, latitude: 35, longitude: 139 }, { related_time: oldest, latitude: 35, longitude: 139 }] : gps_logs_of(req),
                matched_ranges: [oldest, newest].map(time => ({ start_time: time, end_time: time })),
            }))
            build()
            await settle()
            expect(get_gps_log.mock.calls.map(call => call[0].is_all_period)).toEqual([true, false, false])
        })

        it('新しいタグが列の条件に足されただけでは取り直さず、時間帯を変えたら取り直す', async () => {
            state.find_query = new FindKyouQuery()
            build()
            await settle()
            state.find_query.tags!.push('TagA')
            await settle()
            expect(get_gps_log).toHaveBeenCalledTimes(3)
            state.find_query.period_of_time_start_time_second = 0
            await settle()
            expect(get_gps_log).toHaveBeenCalledTimes(6)
        })
    })
})
