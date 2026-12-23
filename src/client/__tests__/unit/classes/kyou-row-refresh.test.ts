/**
 * 更新した記録の行を、一覧で組み立て直すことのテスト（ADR-0424）。
 *
 * 打刻とタスクは、1件の記録が行の種類（開始・終了、作成・チェックなど）ごとに違う日時で一覧に出る。
 * `/api/get_kyou` は打刻なら開始の行しか返さないので、取り直した記録でそのまま行を差し替えると、
 * 再読み込みするまで次の表示になっていた（どれもエラーは出ない）:
 *   - 「終了」の行が「開始」に変わる
 *   - 打刻を終了しても「終了」の行が出ない
 *   - 予定の無いタスクの日時が、再読み込みしたときと違う
 */
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mock_api: Record<string, ReturnType<typeof vi.fn>> = {}

// GkillAPI はシングルトンで import しただけで副作用が走るためモジュールごと差し替える
vi.mock('@/classes/api/gkill-api', () => ({
    GkillAPI: {
        get_gkill_api: () => mock_api,
        get_instance: () => mock_api,
    },
}))
vi.mock('@/classes/delete-gkill-cache', () => ({ default: vi.fn().mockResolvedValue(undefined) }))

import { Kyou } from '@/classes/datas/kyou'
import { TimeIs } from '@/classes/datas/time-is'
import { Mi } from '@/classes/datas/mi'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { MiSortType } from '@/classes/api/find_query/mi-sort-type'
import { refresh_kyou_in_list } from '@/classes/kyou-reload'
import { to_refreshed_row } from '@/classes/kyou-local-insert'

function at(hours: number, minutes = 0): Date {
    return new Date(2026, 0, 1, hours, minutes, 0)
}

interface KyouOptions {
    related_time: Date
    create_time?: Date
    update_time?: Date
}

function make_kyou(id: string, data_type: string, options: KyouOptions): Kyou {
    const kyou = new Kyou()
    kyou.id = id
    kyou.data_type = data_type
    kyou.rep_name = 'rep-a'
    kyou.related_time = options.related_time
    kyou.create_time = options.create_time ?? options.related_time
    kyou.update_time = options.update_time ?? kyou.create_time
    return kyou
}

function make_timeis(start_time: Date, end_time: Date | null): TimeIs {
    const timeis = new TimeIs()
    timeis.start_time = start_time
    timeis.end_time = end_time
    return timeis
}

function make_mi(create_time: Date, update_time: Date, overrides: Partial<Mi> = {}): Mi {
    const mi = new Mi()
    mi.board_name = 'board-a'
    mi.create_time = create_time
    mi.update_time = update_time
    mi.limit_time = null
    mi.estimate_start_time = null
    mi.estimate_end_time = null
    return Object.assign(mi, overrides)
}

/** 絞り込みの無い列の条件 */
function make_query(overrides: Partial<FindKyouQuery> = {}): FindKyouQuery {
    const query = new FindKyouQuery()
    query.tags = null
    query.reps = null
    return Object.assign(query, overrides)
}

/** サーバが返す最新の記録と、その中身（型付きデータ）を決める */
function set_latest(latest: Kyou, typed: { timeis?: TimeIs, mi?: Mi }): void {
    mock_api.get_kyou = vi.fn().mockResolvedValue({ errors: [], kyou_histories: [latest] })
    mock_api.get_mi = vi.fn().mockResolvedValue({ errors: [], mi_histories: typed.mi ? [typed.mi] : [] })
    vi.spyOn(Kyou.prototype, 'load_all').mockImplementation(async function (this: Kyou) {
        this.typed_timeis = typed.timeis ?? null
        this.typed_mi = typed.mi ?? null
        return []
    })
}

function rows_of(list: Array<Kyou>): Array<string> {
    return list.map(row => `${row.id}/${row.data_type}/${row.related_time.getHours()}:${row.related_time.getMinutes()}`)
}

beforeEach(() => {
    vi.restoreAllMocks()
    for (const key of Object.keys(mock_api)) {
        delete mock_api[key]
    }
})

describe('打刻の行', () => {
    const latest_start_row = make_kyou('timeis-1', 'timeis_start', { related_time: at(9), update_time: at(11) })

    it('終了すると、再読み込みしなくても終了の行が正しい位置に出る', async () => {
        set_latest(latest_start_row, { timeis: make_timeis(at(9), at(11)) })
        const list = [
            make_kyou('memo-1', 'kmemo', { related_time: at(10) }),
            make_kyou('timeis-1', 'timeis_start', { related_time: at(9) }),
        ]

        const is_changed = await refresh_kyou_in_list(list, list[1], { column_query: make_query({ include_end_timeis: true }) })

        expect(rows_of(list)).toEqual(['timeis-1/timeis_end/11:0', 'memo-1/kmemo/10:0', 'timeis-1/timeis_start/9:0'])
        expect(is_changed).toBe(true)
    })

    it('終了の行は、取り直しても終了の行のまま', async () => {
        set_latest(latest_start_row, { timeis: make_timeis(at(9), at(11)) })
        const list = [
            make_kyou('timeis-1', 'timeis_end', { related_time: at(11) }),
            make_kyou('timeis-1', 'timeis_start', { related_time: at(9) }),
        ]

        const is_changed = await refresh_kyou_in_list(list, list[0], { column_query: make_query({ include_end_timeis: true }) })

        expect(rows_of(list)).toEqual(['timeis-1/timeis_end/11:0', 'timeis-1/timeis_start/9:0'])
        // 並びが変わらないときは、その場で差し替えるだけ
        expect(is_changed).toBe(false)
    })

    it('条件を画面側で判定できない列（語句の検索など）でも、行を消さず、種類を保って中身だけ差し替える', async () => {
        set_latest(latest_start_row, { timeis: make_timeis(at(9), at(12)) })
        const list = [
            make_kyou('timeis-1', 'timeis_end', { related_time: at(11) }),
            make_kyou('timeis-1', 'timeis_start', { related_time: at(9) }),
        ]

        await refresh_kyou_in_list(list, list[1], { column_query: make_query({ include_end_timeis: true, words: ['a'] }) })

        expect(rows_of(list)).toEqual(['timeis-1/timeis_end/12:0', 'timeis-1/timeis_start/9:0'])
    })

    it('列の条件を渡さない一覧（ダイアログなど）でも種類を保つ', async () => {
        set_latest(latest_start_row, { timeis: make_timeis(at(9), at(11)) })
        const list = [make_kyou('timeis-1', 'timeis_end', { related_time: at(11) })]

        await refresh_kyou_in_list(list, list[0])

        expect(rows_of(list)).toEqual(['timeis-1/timeis_end/11:0'])
    })

    it('条件に合わなくなっても、その場では行を消さない', async () => {
        set_latest(latest_start_row, { timeis: make_timeis(at(9), null) })
        const list = [make_kyou('timeis-1', 'timeis_start', { related_time: at(9) })]

        await refresh_kyou_in_list(list, list[0], { column_query: make_query({ tags: ['TagA'] }) })

        expect(rows_of(list)).toEqual(['timeis-1/timeis_start/9:0'])
    })

    it('終了日時を消すと、終了の行が無くなり開始の行だけが残る', async () => {
        set_latest(latest_start_row, { timeis: make_timeis(at(9), null) })
        const make_list = () => [
            make_kyou('timeis-1', 'timeis_end', { related_time: at(11) }),
            make_kyou('timeis-1', 'timeis_start', { related_time: at(9) }),
        ]
        const decidable_list = make_list()
        const undecidable_list = make_list()

        await refresh_kyou_in_list(decidable_list, decidable_list[0], { column_query: make_query({ include_end_timeis: true }) })
        await refresh_kyou_in_list(undecidable_list, undecidable_list[0])

        expect(rows_of(decidable_list)).toEqual(['timeis-1/timeis_start/9:0'])
        expect(rows_of(undecidable_list)).toEqual(['timeis-1/timeis_start/9:0'])
    })

    it('詳細やダイアログに出している終了の行も、終了の行のまま新しくなる', () => {
        const refreshed = make_kyou('timeis-1', 'timeis_start', { related_time: at(9) })
        refreshed.typed_timeis = make_timeis(at(9), at(12))
        const previous = make_kyou('timeis-1', 'timeis_end', { related_time: at(11) })

        const row = to_refreshed_row(refreshed, previous, make_query({ include_end_timeis: true }))

        expect(rows_of([row])).toEqual(['timeis-1/timeis_end/12:0'])
    })

    it('待っている間に一覧から消えた記録は、戻さない', async () => {
        set_latest(latest_start_row, { timeis: make_timeis(at(9), at(11)) })
        const list = [make_kyou('timeis-1', 'timeis_start', { related_time: at(9) })]

        const reload = refresh_kyou_in_list(list, list[0], { column_query: make_query({ include_end_timeis: true }) })
        list.length = 0
        await reload

        expect(list).toHaveLength(0)
    })
})

describe('タスクの行', () => {
    it('予定の無い未完了のタスクは、更新日時の行として正しい位置へ移る（再読み込みしたときと同じ）', async () => {
        set_latest(
            make_kyou('mi-1', 'mi_create', { related_time: at(9), create_time: at(9), update_time: at(12) }),
            { mi: make_mi(at(9), at(12)) },
        )
        const list = [
            make_kyou('memo-1', 'kmemo', { related_time: at(10) }),
            make_kyou('mi-1', 'mi_check', { related_time: at(9), create_time: at(9), update_time: at(9) }),
        ]

        await refresh_kyou_in_list(list, list[1], { column_query: make_query() })

        expect(rows_of(list)).toEqual(['mi-1/mi_check/12:0', 'memo-1/kmemo/10:0'])
    })

    it('開始予定を付けると、開始予定の行になる', async () => {
        set_latest(
            make_kyou('mi-1', 'mi_create', { related_time: at(9), create_time: at(9), update_time: at(12) }),
            { mi: make_mi(at(9), at(12), { estimate_start_time: at(8) }) },
        )
        const list = [
            make_kyou('mi-1', 'mi_check', { related_time: at(11), create_time: at(9), update_time: at(11) }),
            make_kyou('memo-1', 'kmemo', { related_time: at(10) }),
        ]

        await refresh_kyou_in_list(list, list[0], { column_query: make_query() })

        expect(rows_of(list)).toEqual(['memo-1/kmemo/10:0', 'mi-1/mi_start/8:0'])
    })

    it('列の条件を渡さない一覧では、種類を保って日時を合わせる。日時が無くなったら作成の行にする', async () => {
        set_latest(
            make_kyou('mi-1', 'mi_create', { related_time: at(9), create_time: at(9), update_time: at(12) }),
            { mi: make_mi(at(9), at(12)) },
        )
        const check_list = [make_kyou('mi-1', 'mi_check', { related_time: at(11), create_time: at(9) })]
        const limit_list = [make_kyou('mi-1', 'mi_limit', { related_time: at(20), create_time: at(9) })]

        await refresh_kyou_in_list(check_list, check_list[0])
        await refresh_kyou_in_list(limit_list, limit_list[0])

        expect(rows_of(check_list)).toEqual(['mi-1/mi_check/12:0'])
        expect(rows_of(limit_list)).toEqual(['mi-1/mi_create/9:0'])
    })

    it('タスク画面の列（for_mi）は今までどおり、列の並び順の日時で、同じ位置に差し替える', async () => {
        set_latest(
            make_kyou('mi-1', 'mi_create', { related_time: at(9), create_time: at(9), update_time: at(12) }),
            { mi: make_mi(at(9), at(12), { limit_time: at(20) }) },
        )
        const list = [
            make_kyou('mi-1', 'mi_create', { related_time: at(9), create_time: at(9) }),
            make_kyou('mi-2', 'mi_create', { related_time: at(10), create_time: at(10) }),
        ]
        const query = make_query({ for_mi: true, mi_sort_type: MiSortType.limit_time })

        await refresh_kyou_in_list(list, list[0], { column_query: query })

        expect(rows_of(list)).toEqual(['mi-1/mi_limit/20:0', 'mi-2/mi_create/10:0'])
    })
})

describe('打刻とタスク以外の行', () => {
    it('今までどおり、同じ位置で中身だけ差し替える', async () => {
        set_latest(make_kyou('memo-1', 'kmemo', { related_time: at(8), update_time: at(12) }), {})
        const list = [
            make_kyou('memo-1', 'kmemo', { related_time: at(11) }),
            make_kyou('memo-2', 'kmemo', { related_time: at(10) }),
        ]

        await refresh_kyou_in_list(list, list[0], { column_query: make_query() })

        expect(rows_of(list)).toEqual(['memo-1/kmemo/8:0', 'memo-2/kmemo/10:0'])
    })
})
