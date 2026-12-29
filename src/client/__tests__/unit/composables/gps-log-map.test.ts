/**
 * useGpsLogMap の期間スライダー計算の回帰テスト。
 *
 * 以前は開始日から1日ずつ進めて終了日と文字列一致するまで回しており、
 * 「行き過ぎたら止まる」ガードが無かったため、終了日が開始日より前だったり
 * 日付がパース不能だったりすると同期ループが永久に回ってタブが固まった。
 *
 * このテストは「無限ループしないこと」を確認するもので、
 * 退行すると通常のアサーション失敗ではなくタイムアウトで失敗する。
 *
 * 期間に時刻を指定できるようになってからは、刻みを「期間の秒数」で出す。
 * 日数差から (日数差 + 1) * 86400 - 1 としていたころは、09:00〜18:00 のような指定でも
 * スライダーの範囲が1日ぶんになり、右半分が無効域になって「動かしても最後の点に貼り付く」
 * 不具合が気づかないうちに起きていた。サイドバーが送るのは「初日の 0 時」〜「最終日の 23:59:59.999」なので、
 * 日単位の指定に対する刻みは従来と同じ値になる。
 */
import { describe, it, expect, vi } from 'vitest'
import { nextTick, reactive } from 'vue'
import '@/classes/api/gkill-api'
import { GPS_ROUTE_MAX_POINTS, useGpsLogMap } from '@/classes/use-gps-log-map'
import type { GetGPSLogRequest } from '@/classes/api/req_res/get-gps-log-request'
import type { GPSLogMapProps } from '@/pages/views/gps-log-map-props'
import type { GPSLogMapEmits } from '@/pages/views/gps-log-map-emits'

function setup(start_time: Date, end_time: Date) {
    const props = {
        start_time,
        end_time,
        marker_time: start_time,
        app_content_height: 600,
        map_mode: 'route',
        heatmap_start_time: null,
        heatmap_end_time: null,
        kyous: [],
        gkill_api: {
            get_google_map_api_key: () => '',
            get_gps_log: vi.fn().mockResolvedValue({ errors: [], gps_logs: [] }),
        },
    } as unknown as GPSLogMapProps
    const emits = (() => { }) as unknown as GPSLogMapEmits
    return useGpsLogMap({ props, emits })
}

const DAY = 86400

describe('useGpsLogMap の time_slider_max', () => {
    // サイドバーが送るのは「初日の 0 時」〜「最終日の 23:59:59.999」。
    // 日単位の指定に対する刻みは、時刻対応の前後で同じ値でなければならない
    it('1日ぶん（0時〜23:59:59.999）なら1日ぶん', () => {
        const { time_slider_max } = setup(
            new Date(2026, 7, 3, 0, 0, 0, 0),
            new Date(2026, 7, 3, 23, 59, 59, 999),
        )
        expect(time_slider_max.value).toBe(DAY - 1)
    })

    it('3日間なら3日ぶん', () => {
        const { time_slider_max } = setup(
            new Date(2026, 7, 3, 0, 0, 0, 0),
            new Date(2026, 7, 5, 23, 59, 59, 999),
        )
        expect(time_slider_max.value).toBe(DAY * 3 - 1)
    })

    it('同じ日の中の時刻範囲なら、その秒数が範囲になる', () => {
        const { time_slider_max } = setup(
            new Date(2026, 7, 3, 9, 0, 0, 0),
            new Date(2026, 7, 3, 18, 0, 0, 0),
        )
        expect(time_slider_max.value, '時刻範囲なのに1日ぶんを範囲にすると右半分が無効になる').toBe(9 * 3600)
    })

    // ここから下は、修正前は無限ループしていたケース
    it('終了日が開始日より前でも有限時間で返る', () => {
        const { time_slider_max } = setup(
            new Date('2026-08-05T00:00:00Z'),
            new Date('2026-08-03T00:00:00Z'),
        )
        expect(time_slider_max.value).toBe(DAY - 1)
    })

    it('終了日がInvalid Dateでも有限時間で返る', () => {
        const { time_slider_max } = setup(
            new Date('2026-08-03T00:00:00Z'),
            new Date(NaN),
        )
        expect(time_slider_max.value).toBe(DAY - 1)
    })

    it('開始日がInvalid Dateでも有限時間で返る', () => {
        const { time_slider_max } = setup(
            new Date(NaN),
            new Date('2026-08-03T00:00:00Z'),
        )
        expect(time_slider_max.value).toBe(DAY - 1)
    })

    // 年単位でも一瞬で返ること（以前は日数ぶん moment() を生成していた）
    it('1年間でも即座に返る', () => {
        const started = Date.now()
        const { time_slider_max } = setup(
            new Date(2026, 0, 1, 0, 0, 0, 0),
            new Date(2026, 11, 31, 23, 59, 59, 999),
        )
        expect(time_slider_max.value).toBe(DAY * 365 - 1)
        expect(Date.now() - started).toBeLessThan(1000)
    })
})

// 日付表示をクリックして開く日付ピッカー（v-model は date_picker_model）。
// 地図に何日を映すかは親の props（start_time）なので、選んだ日を requested_change_map_date で
// 親へ返すだけ。rykv は地図だけを切り替え、ダッシュボードは表示日ごと移す。
// 一覧を動かす requested_focus_time とは別のイベントで、こちらを出してはいけない
describe('useGpsLogMap の日付ピッカー', () => {
    function setup_with_emits(start_time: Date) {
        const emitted: Array<{ event: string, args: unknown[] }> = []
        const props = {
            start_time,
            end_time: start_time,
            marker_time: start_time,
            app_content_height: 600,
            map_mode: 'route',
            heatmap_start_time: null,
            heatmap_end_time: null,
            kyous: [],
            gkill_api: {
                get_google_map_api_key: () => '',
                get_gps_log: vi.fn().mockResolvedValue({ errors: [], gps_logs: [] }),
            },
        } as unknown as GPSLogMapProps
        const emits = ((event: string, ...args: unknown[]) => {
            emitted.push({ event, args })
        }) as unknown as GPSLogMapEmits
        return { emitted, api: useGpsLogMap({ props, emits }), props }
    }

    it('ピッカーの表示値は親が映している日（start_time）', () => {
        const start_time = new Date(2026, 7, 3, 9, 30, 0)
        const { api } = setup_with_emits(start_time)
        expect(api.date_picker_model.value.getTime()).toBe(start_time.getTime())
    })

    it('日を選ぶとピッカーが閉じ、requested_change_map_date をその日の 0 時で1回だけ出す', () => {
        const { emitted, api } = setup_with_emits(new Date(2026, 7, 3))
        api.is_show_date_picker.value = true

        api.date_picker_model.value = new Date(2016, 4, 15, 13, 45, 30)

        expect(api.is_show_date_picker.value, '選んだあともピッカーが開いたまま').toBe(false)
        expect(emitted.map((e) => e.event), '親へ返す requested_change_map_date が1回ちょうどではない').toEqual(['requested_change_map_date'])
        // 時刻付きで選んでも 0 時に丸める。丸めないと、rykv が同じ値をマーカー時刻（marker_time）にも
        // 入れるので、マーカー（スライダー）が選んだ日の 0 時ではなく選んだときの時刻の位置に立つ
        // （線は props の時刻範囲で引く）
        const date = emitted[0].args[0] as Date
        expect(date.getTime()).toBe(new Date(2016, 4, 15, 0, 0, 0).getTime())
    })

    it('一覧を動かす requested_focus_time は出さない', () => {
        const { emitted, api } = setup_with_emits(new Date(2026, 7, 3))

        api.date_picker_model.value = new Date(2016, 4, 15)

        expect(emitted.some((e) => e.event === 'requested_focus_time'), '地図の日付ピッカーが一覧まで動かしている').toBe(false)
    })
})

// 期間に時刻を指定できるようになったので、同じ日の中で時刻だけ動かしても GPS を取得し直す。
// 以前は再取得の watch が日付文字列（YYYY-MM-DD）に付けられており、時刻だけの変更では
// 何も起きなかった。記録一覧は時刻で絞られているのに地図だけ丸一日ぶん出る形で食い違う。
describe('useGpsLogMap の再取得', () => {
    function setup_reactive(start_time: Date, end_time: Date) {
        const get_gps_log = vi.fn().mockResolvedValue({ errors: [], gps_logs: [] })
        const props = reactive({
            start_time,
            end_time,
            marker_time: start_time,
            app_content_height: 600,
            map_mode: 'route',
            heatmap_start_time: null,
            heatmap_end_time: null,
            kyous: [],
            gkill_api: {
                get_google_map_api_key: () => '',
                get_gps_log,
            },
        })
        const emits = (() => { }) as unknown as GPSLogMapEmits
        const api = useGpsLogMap({ props: props as unknown as GPSLogMapProps, emits })
        return { props, api, get_gps_log }
    }

    async function flush(times = 4): Promise<void> {
        for (let i = 0; i < times; i++) {
            await nextTick()
        }
    }

    it('同じ日の中で開始時刻だけ動かしても取得し直す', async () => {
        const { props, get_gps_log } = setup_reactive(
            new Date(2026, 7, 3, 0, 0, 0, 0),
            new Date(2026, 7, 3, 23, 59, 59, 999),
        )
        await flush()
        get_gps_log.mockClear()

        props.start_time = new Date(2026, 7, 3, 9, 0, 0, 0)
        await flush()

        expect(get_gps_log, '同じ日の中で時刻だけ動かしても取得し直していない').toHaveBeenCalledTimes(1)
        const req = get_gps_log.mock.calls[0][0]
        expect(req.start_date.getTime(), '日単位へ丸めている').toBe(new Date(2026, 7, 3, 9, 0, 0, 0).getTime())
        expect(req.end_date.getTime()).toBe(new Date(2026, 7, 3, 23, 59, 59, 999).getTime())
    })

    it('同じ日の中で終了時刻だけ動かしても取得し直す', async () => {
        const { props, get_gps_log } = setup_reactive(
            new Date(2026, 7, 3, 0, 0, 0, 0),
            new Date(2026, 7, 3, 23, 59, 59, 999),
        )
        await flush()
        get_gps_log.mockClear()

        props.end_time = new Date(2026, 7, 3, 18, 0, 59, 999)
        await flush()

        expect(get_gps_log).toHaveBeenCalledTimes(1)
        expect(get_gps_log.mock.calls[0][0].end_date.getTime())
            .toBe(new Date(2026, 7, 3, 18, 0, 59, 999).getTime())
    })

    it('時刻を動かすとスライダーの刻みも追従する', async () => {
        const { props, api } = setup_reactive(
            new Date(2026, 7, 3, 0, 0, 0, 0),
            new Date(2026, 7, 3, 23, 59, 59, 999),
        )
        await flush()
        expect(api.time_slider_max.value).toBe(86399)

        props.start_time = new Date(2026, 7, 3, 9, 0, 0, 0)
        props.end_time = new Date(2026, 7, 3, 18, 0, 0, 0)
        await flush()

        expect(api.time_slider_max.value).toBe(9 * 3600)
    })
})

// 出力 HTML では閲覧者が自分の Google Maps の API キーを入れる（地図の下の ⚠ から）。
// キーを当てたら GoogleMap を作り直す必要があるので、google_map_api_key の ref を動かす
// （apiKey は作り直さないと反映されない。テンプレートの :key がこの ref を見ている）。
describe('useGpsLogMap の API キー入力', () => {
    function setup_with_api(set_google_map_api_key: (key: string) => void) {
        const props = {
            start_time: new Date(2026, 7, 3, 0, 0, 0, 0),
            end_time: new Date(2026, 7, 3, 23, 59, 59, 999),
            marker_time: new Date(2026, 7, 3, 0, 0, 0, 0),
            app_content_height: 600,
            map_mode: 'route',
            heatmap_start_time: null,
            heatmap_end_time: null,
            kyous: [],
            gkill_api: {
                get_google_map_api_key: () => '',
                set_google_map_api_key,
                get_gps_log: vi.fn().mockResolvedValue({ errors: [], gps_logs: [] }),
            },
        } as unknown as GPSLogMapProps
        const emits = (() => { }) as unknown as GPSLogMapEmits
        return useGpsLogMap({ props, emits })
    }

    it('入れたキーを保存し、ref へ反映してメニューを閉じる', () => {
        const saved: Array<string> = []
        const api = setup_with_api((key) => saved.push(key))
        api.is_show_api_key_menu.value = true

        api.api_key_input.value = '  viewer-key  '
        api.apply_google_map_api_key()

        expect(saved, '前後の空白を取り除いていない').toEqual(['viewer-key'])
        expect(api.google_map_api_key.value, 'ref を動かさないと地図が作り直されない').toBe('viewer-key')
        expect(api.is_show_api_key_menu.value).toBe(false)
    })

    it('空のまま適用しても何もしない（地図を無駄に作り直さない）', () => {
        const saved: Array<string> = []
        const api = setup_with_api((key) => saved.push(key))
        api.is_show_api_key_menu.value = true

        api.api_key_input.value = '   '
        api.apply_google_map_api_key()

        expect(saved).toEqual([])
        expect(api.google_map_api_key.value).toBe('')
        expect(api.is_show_api_key_menu.value, '何もしていないのにメニューを閉じている').toBe(true)
    })
})

// 検索条件に日付の範囲が無いときは、開始・終了とも null で「位置情報の全期間」を表す（ADR-0433）。
// 以前は「今〜今」か最後に押した記録の日のままで、経路が1本も出ないか1日分しか出なかった
describe('useGpsLogMap の全期間', () => {
    const DAY_START = new Date(2026, 7, 3, 0, 0, 0, 0)
    const DAY_END = new Date(2026, 7, 3, 23, 59, 59, 999)
    const OLDEST = new Date(2024, 0, 10, 9, 0, 0)
    const NEWEST = new Date(2026, 5, 20, 18, 0, 0)

    function gps_log(related_time: Date, latitude: number) {
        return { related_time, latitude, longitude: 139 }
    }

    function setup_all_period(start_time: Date | null, end_time: Date | null) {
        const get_gps_log = vi.fn(async (_req: GetGPSLogRequest) => ({
            errors: [], messages: [],
            // サーバと同じ新しい順
            gps_logs: [gps_log(NEWEST, 36), gps_log(OLDEST, 35)],
        }))
        const props = reactive({
            start_time, end_time,
            marker_time: new Date(2026, 7, 3, 10, 0, 0),
            app_content_height: 600,
            map_mode: 'route',
            heatmap_start_time: null,
            heatmap_end_time: null,
            kyous: [],
            gkill_api: { get_google_map_api_key: () => '', get_gps_log },
        })
        const emits = (() => { }) as unknown as GPSLogMapEmits
        const api = useGpsLogMap({ props: props as unknown as GPSLogMapProps, emits })
        return { props, api, get_gps_log }
    }

    async function flush(): Promise<void> {
        for (let i = 0; i < 6; i++) {
            await nextTick()
        }
    }

    it('日付の範囲が無くなったら全期間を取り、日付とつまみは取得した点の端に合わせる', async () => {
        const { props, api, get_gps_log } = setup_all_period(DAY_START, DAY_END)
        props.start_time = null
        props.end_time = null
        await flush()

        expect(get_gps_log).toHaveBeenCalledTimes(1)
        const req = get_gps_log.mock.calls[0][0]
        expect(req.is_all_period).toBe(true)
        expect(req.max_points, '点の数の上限が無いと、何年分もの点で画面が止まる').toBe(GPS_ROUTE_MAX_POINTS)
        expect(api.start_date_str.value).toBe('2024-01-10')
        expect(api.end_date_str.value).toBe('2026-06-20')
        expect(api.time_slider_max.value).toBe((NEWEST.getTime() - OLDEST.getTime()) / 1000)
        expect(api.date_time_str.value, '年をまたぐので年も出す').toBe('2024-01-10 09:00:00')
        expect(api.marker_options.value?.position.lat).toBe(36)
        expect(api.polyline_options.value.path.map(point => point.lat), '古い順に線を引く').toEqual([35, 36])
        expect(api.is_loading_route.value).toBe(false)
    })

    it('日を選ぶとその日だけを取り、つまみをマーカーの時刻に合わせる', async () => {
        const { props, api, get_gps_log } = setup_all_period(null, null)
        // 前と同じ記録を押したときは marker_time が変わらない
        props.start_time = DAY_START
        props.end_time = DAY_END
        await flush()

        const req = get_gps_log.mock.calls[0][0]
        expect(req.is_all_period).toBe(false)
        expect(req.start_date.getTime()).toBe(DAY_START.getTime())
        expect(req.end_date.getTime()).toBe(DAY_END.getTime())
        expect(api.start_date_str.value).toBe('2026-08-03')
        expect(api.slider_model.value).toBe(10 * 3600)
        expect(api.date_time_str.value).toBe('08-03 10:00:00')
    })

    it('検索で期間が決まり、マーカーの時刻がその外なら、つまみは先頭にする', async () => {
        const { props, api } = setup_all_period(null, null)
        props.start_time = new Date(2026, 6, 1, 0, 0, 0, 0)
        props.end_time = new Date(2026, 6, 1, 23, 59, 59, 999)
        await flush()
        expect(api.slider_model.value).toBe(0)
    })

    it('開始だけなら今日の終わりまで、終わりだけなら最初の位置情報から', async () => {
        const { props, api, get_gps_log } = setup_all_period(null, null)
        props.start_time = DAY_START
        await flush()
        const end_of_today = new Date()
        end_of_today.setHours(23, 59, 59, 999)
        expect(get_gps_log.mock.calls[0][0].end_date.getTime()).toBe(end_of_today.getTime())

        props.start_time = null
        props.end_time = DAY_END
        await flush()
        const req = get_gps_log.mock.calls[1][0]
        expect(req.is_all_period).toBe(false)
        expect(req.start_date.getTime()).toBe(0)
        expect(api.start_date_str.value).toBe('2024-01-10')
        expect(api.end_date_str.value).toBe('2026-08-03')
    })

    // 全期間の取得は時間がかかるので、待っている間に記録を押すことがある
    it('全期間を待っている間に日を選んだら前の通信を止め、遅れて届いた結果を出さない', async () => {
        const { props, api, get_gps_log } = setup_all_period(DAY_START, DAY_END)
        let release: (() => void) | null = null
        get_gps_log.mockImplementationOnce(() => new Promise(resolve => {
            release = () => resolve({ errors: [], messages: [], gps_logs: [gps_log(NEWEST, 50), gps_log(OLDEST, 51)] })
        }))
        props.start_time = null
        props.end_time = null
        await flush()
        expect(api.is_loading_route.value).toBe(true)

        props.start_time = DAY_START
        props.end_time = DAY_END
        await flush()
        expect(get_gps_log.mock.calls[0][0].abort_controller.signal.aborted).toBe(true)
        release!()
        await flush()
        expect(api.polyline_options.value.path.map(point => point.lat)).toEqual([35, 36])
        expect(api.is_loading_route.value).toBe(false)
    })

    it('中断は例外として外へ出さない', async () => {
        const { props, api, get_gps_log } = setup_all_period(DAY_START, DAY_END)
        get_gps_log.mockImplementationOnce((req) => new Promise((_resolve, reject) => {
            req.abort_controller.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
        }))
        props.start_time = null
        props.end_time = null
        await flush()
        props.map_mode = 'visit'
        await flush()
        expect(api.is_loading_route.value).toBe(false)
    })

    it('位置情報が1件も無ければ日付は空にする。日付ピッカーは今日を開く', async () => {
        const { props, api, get_gps_log } = setup_all_period(DAY_START, DAY_END)
        get_gps_log.mockResolvedValue({ errors: [], messages: [], gps_logs: [] })
        props.start_time = null
        props.end_time = null
        await flush()
        expect(api.start_date_str.value).toBe('')
        expect(api.date_time_str.value).toBe('')
        expect(api.time_slider_max.value).toBe(DAY - 1)
        expect(api.date_picker_model.value.toDateString()).toBe(new Date().toDateString())
    })
})
