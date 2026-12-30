/**
 * 追加されたKyouを再検索せずに列へ差し込むための、判定と整列のテスト。
 *
 * ここを間違えると例外もエラーも出ないまま、絞り込み中の列に一致しない行が出る
 * (あるいは一致する行が出ない)。判定の基準は
 * `src/server/gkill/api/find_filter.go` で、対になるテストは
 * `kyou-local-insert-mi-parity.test.ts`。
 */
import { describe, expect, it } from 'vitest'

import {
    apply_mi_projection,
    can_decide_kyou_locally,
    can_decide_query_locally,
    compare_kyou_for_query,
    decide_local_insert,
    does_kyou_match_query,
    find_insert_index,
    insert_kyou_rows_sorted,
    insert_kyou_sorted,
} from '@/classes/kyou-local-insert'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { MiCheckState } from '@/classes/api/find_query/mi-check-state'
import { MiSortType } from '@/classes/api/find_query/mi-sort-type'
import type { Kyou } from '@/classes/datas/kyou'
import type { Mi } from '@/classes/datas/mi'

interface FakeKyouOptions {
    id?: string
    data_type?: string
    rep_name?: string
    related_time?: Date
    create_time?: Date
    update_time?: Date
    is_deleted?: boolean
    tags?: Array<string>
    typed_mi?: Partial<Mi> | null
    typed_mirekyou?: Partial<Mi> | null
}

function make_kyou(options?: FakeKyouOptions): Kyou {
    const create_time = options?.create_time ?? new Date('2026-08-01T00:00:00.000Z')
    const kyou = {
        id: options?.id ?? 'kyou-1',
        data_type: options?.data_type ?? 'kmemo',
        rep_name: options?.rep_name ?? 'rep_a',
        related_time: options?.related_time ?? create_time,
        create_time: create_time,
        update_time: options?.update_time ?? create_time,
        is_deleted: options?.is_deleted ?? false,
        attached_tags: (options?.tags ?? []).map(tag => ({ tag: tag })),
        typed_mi: options?.typed_mi ?? null,
        typed_mirekyou: options?.typed_mirekyou ?? null,
        // Kyou.clone() と同じく型付きデータの参照を引き継いだ浅いコピー
        clone(): Kyou {
            return { ...kyou } as unknown as Kyou
        },
    }
    return kyou as unknown as Kyou
}

function make_mi(options?: Partial<Mi>): Partial<Mi> {
    return {
        board_name: 'board_a',
        is_checked: false,
        create_time: new Date('2026-08-01T00:00:00.000Z'),
        update_time: new Date('2026-08-01T00:00:00.000Z'),
        limit_time: null,
        estimate_start_time: null,
        estimate_end_time: null,
        ...options,
    }
}

/** タグ絞り込みを使わない単純なクエリ。デフォルトは tags/reps が [] = 0件なので明示的に外す */
function make_query(overrides?: Partial<FindKyouQuery>): FindKyouQuery {
    const query = new FindKyouQuery()
    query.tags = null
    query.reps = null
    Object.assign(query, overrides)
    return query
}

/** ローカル時刻の時分秒からUnix秒を作る(時間帯フィルタの指定はローカル時刻で解釈される) */
function local_second_of_day(hours: number, minutes: number): number {
    return new Date(2026, 0, 1, hours, minutes, 0).getTime() / 1000
}

describe('can_decide_query_locally', () => {
    it('絞り込みの無い条件は判定できる', () => {
        expect(can_decide_query_locally(make_query()).ok).toBe(true)
    })

    it('本文検索が指定されていたら判定できない', () => {
        expect(can_decide_query_locally(make_query({ words: ['x'] })).ok).toBe(false)
        expect(can_decide_query_locally(make_query({ not_words: ['x'] })).ok).toBe(false)
        // 意味検索は「近いほうから何件」で区切る。1件だけを見て差し込むと、無関係な記録が列に出る
        expect(can_decide_query_locally(make_query({ semantic_text: '旅行の計画' })).ok).toBe(false)
        expect(can_decide_query_locally(make_query({ similar_kyou_id: 'kyou-a' })).ok).toBe(false)
    })

    it('キーワードにチェックだけ入れて文字が無いときは、絞り込みなしとして判定できる', () => {
        expect(can_decide_query_locally(make_query({ words: [] })).ok).toBe(true)
        expect(can_decide_query_locally(make_query({ words: [], not_words: [], keywords: ' ' })).ok).toBe(true)
        // 画面が持つ条件では、文字は keywords だけに入り words は [] のまま
        expect(can_decide_query_locally(make_query({ words: [], keywords: '旅行' })).ok).toBe(false)
        expect(can_decide_query_locally(make_query({ words: [], keywords: '-旅行' })).ok).toBe(false)
        // チェックを外しても文字は keywords に残る。使っていない条件なので絞り込みなし
        expect(can_decide_query_locally(make_query({ words: null, not_words: null, keywords: '旅行' })).ok).toBe(true)
    })

    it('timeis_words は空配列でも判定できない(「任意のTimeIsに覆われたKyou」という有効な指定)', () => {
        expect(can_decide_query_locally(make_query({ timeis_words: [] })).ok).toBe(false)
        expect(can_decide_query_locally(make_query({ timeis_not_words: [] })).ok).toBe(false)
    })

    it('地図は3値そろったときだけ判定できない', () => {
        expect(can_decide_query_locally(make_query({ map_latitude: 35 })).ok).toBe(true)
        expect(can_decide_query_locally(make_query({ map_latitude: 35, map_longitude: 139 })).ok).toBe(true)
        expect(can_decide_query_locally(make_query({ map_latitude: 35, map_longitude: 139, map_radius: 1 })).ok).toBe(false)
    })

    it('playing_time / is_image_only は判定できない', () => {
        expect(can_decide_query_locally(make_query({ playing_time: new Date() })).ok).toBe(false)
        expect(can_decide_query_locally(make_query({ is_image_only: true })).ok).toBe(false)
    })

    it('rep_types は null か for_mi の [mi] だけ判定できる', () => {
        expect(can_decide_query_locally(make_query({ rep_types: null })).ok).toBe(true)
        expect(can_decide_query_locally(make_query({ for_mi: true, rep_types: ['mi'] })).ok).toBe(true)
        expect(can_decide_query_locally(make_query({ for_mi: false, rep_types: ['mi'] })).ok).toBe(false)
        expect(can_decide_query_locally(make_query({ rep_types: ['kmemo'] })).ok).toBe(false)
        expect(can_decide_query_locally(make_query({ rep_types: [] })).ok).toBe(false)
    })
})

describe('can_decide_kyou_locally', () => {
    it('非mi列では複数行になる型を判定できない', () => {
        const query = make_query({ for_mi: false })
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'mi_create' }), query).ok).toBe(false)
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'mirekyou_create' }), query).ok).toBe(false)
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'timeis_start' }), query).ok).toBe(false)
    })

    it('非mi列のMi/MiReKyouは、型付きデータが読めていれば表示する行を組み立てられるので判定できる', () => {
        const query = make_query({ for_mi: false })
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'mi_create', typed_mi: make_mi() }), query).ok).toBe(true)
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'mirekyou_create', typed_mirekyou: make_mi() }), query).ok).toBe(true)
    })

    it('非mi列でも単一行の型は判定できる', () => {
        const query = make_query({ for_mi: false })
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'kmemo' }), query).ok).toBe(true)
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'urlog' }), query).ok).toBe(true)
    })

    it('for_mi列は常に1行なので判定できる', () => {
        const query = make_query({ for_mi: true })
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'mi_create' }), query).ok).toBe(true)
        expect(can_decide_kyou_locally(make_kyou({ data_type: 'kmemo' }), query).ok).toBe(true)
    })
})

// サーバが返す TimeIs の行（time_is_repository_sqlite3_impl.go）: 開始の行は必ず出て、
// 終了の行は include_end_timeis かつ終了時刻があるときだけ出る。終了の行は型付きデータの終了時刻から組み立てる（ADR-0424）
describe('can_decide_kyou_locally - 打刻（TimeIs）', () => {
    function make_timeis(end_time: Date | null | undefined, data_type = 'timeis_start'): Kyou {
        const kyou = make_kyou({ data_type: data_type })
        Object.assign(kyou, { typed_timeis: end_time === undefined ? null : { end_time: end_time } })
        return kyou
    }

    it('終了の行を出さない列（include_end_timeis=false）なら、終了時刻によらず判定できる', () => {
        const query = make_query({ include_end_timeis: false })
        expect(can_decide_kyou_locally(make_timeis(null), query).ok).toBe(true)
        expect(can_decide_kyou_locally(make_timeis(new Date('2026-08-01T01:00:00.000Z')), query).ok).toBe(true)
        expect(can_decide_kyou_locally(make_timeis(undefined), query).ok).toBe(true)
    })

    it('終了の行を出す列でも、終了時刻が無い打刻（実行中）は開始の1行なので判定できる', () => {
        const query = make_query({ include_end_timeis: true })
        expect(can_decide_kyou_locally(make_timeis(null), query).ok).toBe(true)
    })

    it('終了の行を出す列で終了時刻がある打刻は、開始と終了の2行を差し込む', () => {
        const end_time = new Date('2026-08-01T01:00:00.000Z')
        const query = make_query({ include_end_timeis: true })
        const decision = decide_local_insert(make_timeis(end_time), query)
        expect(decision.kind).toBe('insert')
        if (decision.kind !== 'insert') return
        expect(decision.rows.map(row => row.data_type)).toEqual(['timeis_start', 'timeis_end'])
        expect(decision.rows[1].related_time).toEqual(end_time)

        // 新しい順の列で、間にほかの記録が入り、2行に分かれる
        const list = [
            make_kyou({ id: 'new', related_time: new Date('2026-08-01T02:00:00.000Z') }),
            make_kyou({ id: 'middle', related_time: new Date('2026-08-01T00:30:00.000Z') }),
        ]
        expect(insert_kyou_rows_sorted(list, decision.rows, query)).toBe(true)
        expect(list.map(row => `${row.id}/${row.data_type}`)).toEqual(['new/kmemo', 'kyou-1/timeis_end', 'middle/kmemo', 'kyou-1/timeis_start'])
        // 同じ追加が2回届いても増えない
        expect(insert_kyou_rows_sorted(list, decision.rows, query)).toBe(false)
        expect(list).toHaveLength(4)
    })

    it('期間の条件は行ごとに見る。終了だけが期間に入っていれば、終了の行だけを差し込む', () => {
        const query = make_query({
            include_end_timeis: true,
            calendar_start_time: new Date('2026-08-01T00:30:00.000Z'),
            calendar_end_time: new Date('2026-08-01T23:00:00.000Z'),
        })
        const decision = decide_local_insert(make_timeis(new Date('2026-08-01T01:00:00.000Z')), query)
        expect(decision.kind).toBe('insert')
        if (decision.kind !== 'insert') return
        expect(decision.rows.map(row => row.data_type)).toEqual(['timeis_end'])
        expect(decide_local_insert(make_timeis(new Date('2026-08-01T00:10:00.000Z')), query).kind).toBe('skip')
    })

    it('型付きデータを読めていなければ終了時刻の有無が分からないので判定できない', () => {
        const query = make_query({ include_end_timeis: true })
        expect(can_decide_kyou_locally(make_timeis(undefined), query).ok).toBe(false)
    })

    it('終了の行（timeis_end）そのものは判定できない', () => {
        const query = make_query({ include_end_timeis: false })
        expect(can_decide_kyou_locally(make_timeis(null, 'timeis_end'), query).ok).toBe(false)
    })
})

describe('does_kyou_match_query - タグ', () => {
    it('tags が null ならタグを見ない', () => {
        expect(does_kyou_match_query(make_kyou({ tags: [] }), make_query({ tags: null }))).toBe(true)
        expect(does_kyou_match_query(make_kyou({ tags: ['a'] }), make_query({ tags: null }))).toBe(true)
    })

    it('tags が空配列なら0件', () => {
        expect(does_kyou_match_query(make_kyou({ tags: ['a'] }), make_query({ tags: [], tags_and: false }))).toBe(false)
        expect(does_kyou_match_query(make_kyou({ tags: [] }), make_query({ tags: [], tags_and: true }))).toBe(false)
    })

    it('OR は完全一致・大小無視。部分一致はしない', () => {
        expect(does_kyou_match_query(make_kyou({ tags: ['foo'] }), make_query({ tags: ['Foo'] }))).toBe(true)
        expect(does_kyou_match_query(make_kyou({ tags: ['foobar'] }), make_query({ tags: ['foo'] }))).toBe(false)
    })

    it('「no tags」はタグ0個のKyouに一致する', () => {
        expect(does_kyou_match_query(make_kyou({ tags: [] }), make_query({ tags: ['no tags'] }))).toBe(true)
        expect(does_kyou_match_query(make_kyou({ tags: ['a'] }), make_query({ tags: ['no tags'] }))).toBe(false)
    })

    it('AND は全部のタグ名を持っているときだけ一致する', () => {
        const query = make_query({ tags: ['a', 'b'], tags_and: true })
        expect(does_kyou_match_query(make_kyou({ tags: ['A'] }), query)).toBe(false)
        expect(does_kyou_match_query(make_kyou({ tags: ['A', 'B'] }), query)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ tags: ['A', 'B', 'C'] }), query)).toBe(true)
    })

    it('AND に「no tags」と他のタグを混ぜると成立しない', () => {
        const query = make_query({ tags: ['no tags', 'a'], tags_and: true })
        expect(does_kyou_match_query(make_kyou({ tags: [] }), query)).toBe(false)
        expect(does_kyou_match_query(make_kyou({ tags: ['a'] }), query)).toBe(false)
    })

    it('hide_tags はチェックされていないときだけ隠す', () => {
        const kyou = make_kyou({ tags: ['x', 'secret'] })
        expect(does_kyou_match_query(kyou, make_query({ tags: ['x'], hide_tags: ['secret'] }))).toBe(false)
        expect(does_kyou_match_query(kyou, make_query({ tags: ['x', 'secret'], hide_tags: ['secret'] }))).toBe(true)
    })

    it('hide_tags の比較は大小無視、チェック済み判定は大小区別', () => {
        const kyou = make_kyou({ tags: ['x', 'secret'] })
        // hide_tags 側は大小無視で当たる
        expect(does_kyou_match_query(kyou, make_query({ tags: ['x'], hide_tags: ['Secret'] }))).toBe(false)
        // チェック済み判定は大小区別なので Secret では外れず、隠されたまま
        expect(does_kyou_match_query(kyou, make_query({ tags: ['x', 'Secret'], hide_tags: ['Secret'] }))).toBe(false)
    })

    it('tags が null でも hide_tags は適用される（単独有効化。ADR-0109）', () => {
        // 以前は tags が null のとき適用しない仕様で、サーバ find_filter.go と対で変更した
        const kyou = make_kyou({ tags: ['secret'] })
        expect(does_kyou_match_query(kyou, make_query({ tags: null, hide_tags: ['secret'] }))).toBe(false)
        // hide_tags の対象でないタグしか持たない記録は残る
        const plain_kyou = make_kyou({ tags: ['x'] })
        expect(does_kyou_match_query(plain_kyou, make_query({ tags: null, hide_tags: ['secret'] }))).toBe(true)
    })
})

describe('does_kyou_match_query - rep / カレンダー / 時間帯', () => {
    it('reps は null=不使用 / []=0件 / それ以外は完全一致', () => {
        const kyou = make_kyou({ rep_name: 'rep_a' })
        expect(does_kyou_match_query(kyou, make_query({ reps: null }))).toBe(true)
        expect(does_kyou_match_query(kyou, make_query({ reps: [] }))).toBe(false)
        expect(does_kyou_match_query(kyou, make_query({ reps: ['rep_a'] }))).toBe(true)
        expect(does_kyou_match_query(kyou, make_query({ reps: ['rep_b'] }))).toBe(false)
    })

    it('カレンダーは両端を含む', () => {
        const start = new Date('2026-08-01T00:00:00.000Z')
        const end = new Date('2026-08-31T23:59:59.000Z')
        const query = make_query({ calendar_start_time: start, calendar_end_time: end })
        expect(does_kyou_match_query(make_kyou({ related_time: start }), query)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: end }), query)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(start.getTime() - 1) }), query)).toBe(false)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(end.getTime() + 1) }), query)).toBe(false)
    })

    it('week_of_days が null なら曜日を制限しない', () => {
        // 2026-08-03 は月曜
        const monday = new Date(2026, 7, 3, 12, 0, 0)
        const query = make_query({
            period_of_time_start_time_second: local_second_of_day(0, 0),
            period_of_time_end_time_second: local_second_of_day(23, 59),
            period_of_time_week_of_days: null,
        })
        expect(does_kyou_match_query(make_kyou({ related_time: monday }), query)).toBe(true)
    })

    it('week_of_days が空配列なら0件、全7曜日なら制限なし', () => {
        const monday = new Date(2026, 7, 3, 12, 0, 0)
        expect(does_kyou_match_query(make_kyou({ related_time: monday }), make_query({ period_of_time_week_of_days: [] }))).toBe(false)
        expect(does_kyou_match_query(make_kyou({ related_time: monday }), make_query({ period_of_time_week_of_days: [0, 1, 2, 3, 4, 5, 6] }))).toBe(true)
    })

    it('week_of_days は指定した曜日だけ通す', () => {
        const monday = new Date(2026, 7, 3, 12, 0, 0)
        expect(does_kyou_match_query(make_kyou({ related_time: monday }), make_query({ period_of_time_week_of_days: [1] }))).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: monday }), make_query({ period_of_time_week_of_days: [2] }))).toBe(false)
    })

    it('時間帯は両端を含み、start > end は夜跨ぎのORになる', () => {
        const query = make_query({
            period_of_time_start_time_second: local_second_of_day(9, 0),
            period_of_time_end_time_second: local_second_of_day(17, 0),
        })
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 9, 0, 0) }), query)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 17, 0, 0) }), query)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 8, 59, 59) }), query)).toBe(false)

        const night_query = make_query({
            period_of_time_start_time_second: local_second_of_day(22, 0),
            period_of_time_end_time_second: local_second_of_day(5, 0),
        })
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 23, 0, 0) }), night_query)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 3, 0, 0) }), night_query)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 12, 0, 0) }), night_query)).toBe(false)
    })

    it('時間帯は片側だけの指定でも働く', () => {
        const start_only = make_query({ period_of_time_start_time_second: local_second_of_day(9, 0) })
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 10, 0, 0) }), start_only)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 8, 0, 0) }), start_only)).toBe(false)

        const end_only = make_query({ period_of_time_end_time_second: local_second_of_day(17, 0) })
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 16, 0, 0) }), end_only)).toBe(true)
        expect(does_kyou_match_query(make_kyou({ related_time: new Date(2026, 7, 3, 18, 0, 0) }), end_only)).toBe(false)
    })

    it('削除済みは一致しない', () => {
        expect(does_kyou_match_query(make_kyou({ is_deleted: true }), make_query())).toBe(false)
    })
})

describe('does_kyou_match_query - mi', () => {
    const base_query = () => make_query({
        for_mi: true,
        mi_check_state: MiCheckState.all,
        mi_sort_type: MiSortType.create_time,
        include_create_mi: true,
    })

    it('ボード名は完全一致・大小区別。null はすべて', () => {
        const kyou = make_kyou({ data_type: 'mi_create', typed_mi: make_mi({ board_name: 'ボードA' }) })
        expect(does_kyou_match_query(kyou, Object.assign(base_query(), { mi_board_name: null }))).toBe(true)
        expect(does_kyou_match_query(kyou, Object.assign(base_query(), { mi_board_name: 'ボードA' }))).toBe(true)
        expect(does_kyou_match_query(kyou, Object.assign(base_query(), { mi_board_name: 'ボードa' }))).toBe(false)
    })

    it('mi_check_state は checked / uncheck のときだけ絞る', () => {
        const checked = make_kyou({ data_type: 'mi_create', typed_mi: make_mi({ is_checked: true }) })
        const unchecked = make_kyou({ data_type: 'mi_create', typed_mi: make_mi({ is_checked: false }) })
        expect(does_kyou_match_query(checked, Object.assign(base_query(), { mi_check_state: MiCheckState.checked }))).toBe(true)
        expect(does_kyou_match_query(unchecked, Object.assign(base_query(), { mi_check_state: MiCheckState.checked }))).toBe(false)
        expect(does_kyou_match_query(checked, Object.assign(base_query(), { mi_check_state: MiCheckState.uncheck }))).toBe(false)
        expect(does_kyou_match_query(unchecked, Object.assign(base_query(), { mi_check_state: MiCheckState.uncheck }))).toBe(true)
    })

    it('mi_check_state が空文字(未知の値)なら全通し', () => {
        const unknown_state = '' as MiCheckState
        const checked = make_kyou({ data_type: 'mi_create', typed_mi: make_mi({ is_checked: true }) })
        const unchecked = make_kyou({ data_type: 'mi_create', typed_mi: make_mi({ is_checked: false }) })
        expect(does_kyou_match_query(checked, Object.assign(base_query(), { mi_check_state: unknown_state }))).toBe(true)
        expect(does_kyou_match_query(unchecked, Object.assign(base_query(), { mi_check_state: unknown_state }))).toBe(true)
    })

    it('include_*_mi が全部falseなら0件', () => {
        const kyou = make_kyou({ data_type: 'mi_create', typed_mi: make_mi() })
        expect(does_kyou_match_query(kyou, Object.assign(base_query(), { include_create_mi: false }))).toBe(false)
    })

    it('カレンダーは「含める」指定のある行の時刻で判定する', () => {
        const kyou = make_kyou({
            data_type: 'mi_create',
            typed_mi: make_mi({
                create_time: new Date('2026-08-01T00:00:00.000Z'),
                update_time: new Date('2026-08-01T00:00:00.000Z'),
                estimate_start_time: new Date('2026-09-15T00:00:00.000Z'),
            }),
        })
        // 9月の範囲。createの行(8/1)だけを含めているので外れる
        const september = Object.assign(base_query(), {
            calendar_start_time: new Date('2026-09-01T00:00:00.000Z'),
            calendar_end_time: new Date('2026-09-30T00:00:00.000Z'),
        })
        expect(does_kyou_match_query(kyou, september)).toBe(false)
        // startの行(9/15)も含めれば通る
        expect(does_kyou_match_query(kyou, Object.assign(september, { include_start_mi: true }))).toBe(true)
    })

    it('mirekyou は typed_mirekyou を見る', () => {
        const kyou = make_kyou({
            data_type: 'mirekyou_create',
            typed_mi: null,
            typed_mirekyou: make_mi({ board_name: 'ボードB' }),
        })
        expect(does_kyou_match_query(kyou, Object.assign(base_query(), { mi_board_name: 'ボードB' }))).toBe(true)
    })
})

describe('apply_mi_projection', () => {
    const create_time = new Date('2026-08-01T09:00:00.000Z')
    const update_time = new Date('2026-08-05T21:00:00.000Z')
    const start_time = new Date('2026-08-10T10:00:00.000Z')

    it('ソート基準の時刻があれば、その時刻とサフィックスを入れる', () => {
        const kyou = make_kyou({
            data_type: 'mi_create',
            create_time: create_time,
            update_time: update_time,
            typed_mi: make_mi({ estimate_start_time: start_time }),
        })
        apply_mi_projection(kyou, MiSortType.estimate_start_time)
        expect(kyou.data_type).toBe('mi_start')
        expect(kyou.related_time).toEqual(start_time)
    })

    it('ソート基準の時刻が無ければ作成日時へフォールバックする(update_timeではない)', () => {
        const kyou = make_kyou({
            data_type: 'mi_create',
            create_time: create_time,
            update_time: update_time,
            typed_mi: make_mi({ estimate_start_time: null }),
        })
        apply_mi_projection(kyou, MiSortType.estimate_start_time)
        expect(kyou.data_type).toBe('mi_create')
        expect(kyou.related_time).toEqual(create_time)
    })

    it('create_timeソートでも作成日時を入れる(update_timeではない)', () => {
        const kyou = make_kyou({
            data_type: 'mi_create',
            create_time: create_time,
            update_time: update_time,
            typed_mi: make_mi(),
        })
        apply_mi_projection(kyou, MiSortType.create_time)
        expect(kyou.data_type).toBe('mi_create')
        expect(kyou.related_time).toEqual(create_time)
    })

    it('mirekyou はプレフィックスを変える', () => {
        const kyou = make_kyou({
            data_type: 'mirekyou_create',
            create_time: create_time,
            typed_mirekyou: make_mi({ limit_time: start_time }),
        })
        apply_mi_projection(kyou, MiSortType.limit_time)
        expect(kyou.data_type).toBe('mirekyou_limit')
        expect(kyou.related_time).toEqual(start_time)
    })
})

describe('compare_kyou_for_query', () => {
    it('非miは related_time 降順', () => {
        const query = make_query({ for_mi: false })
        const newer = make_kyou({ id: 'a', related_time: new Date('2026-08-02T00:00:00.000Z') })
        const older = make_kyou({ id: 'b', related_time: new Date('2026-08-01T00:00:00.000Z') })
        expect(compare_kyou_for_query(newer, older, query)).toBeLessThan(0)
        expect(compare_kyou_for_query(older, newer, query)).toBeGreaterThan(0)
    })

    it('非miは同一秒内をIDの昇順で決める(サーバが秒に切り捨てて比べるため)', () => {
        const query = make_query({ for_mi: false })
        // ミリ秒では b のほうが新しいが、同一秒なのでIDで決まる
        const a = make_kyou({ id: 'a', related_time: new Date('2026-08-01T00:00:00.100Z') })
        const b = make_kyou({ id: 'b', related_time: new Date('2026-08-01T00:00:00.900Z') })
        expect(compare_kyou_for_query(a, b, query)).toBeLessThan(0)
    })

    it('miはソート基準の時刻の昇順', () => {
        const query = make_query({ for_mi: true, mi_sort_type: MiSortType.estimate_start_time })
        const early = make_kyou({ id: 'a', data_type: 'mi_start', related_time: new Date('2026-08-01T00:00:00.000Z') })
        const late = make_kyou({ id: 'b', data_type: 'mi_start', related_time: new Date('2026-08-02T00:00:00.000Z') })
        expect(compare_kyou_for_query(early, late, query)).toBeLessThan(0)
    })

    it('miはソート基準の時刻が無いものを末尾へ回す', () => {
        const query = make_query({ for_mi: true, mi_sort_type: MiSortType.estimate_start_time })
        // 未設定側は作成日時が入っていて時刻としては先だが、それでも後ろ
        const undated = make_kyou({ id: 'a', data_type: 'mi_create', related_time: new Date('2020-01-01T00:00:00.000Z') })
        const dated = make_kyou({ id: 'b', data_type: 'mi_start', related_time: new Date('2026-08-02T00:00:00.000Z') })
        expect(compare_kyou_for_query(dated, undated, query)).toBeLessThan(0)
        expect(compare_kyou_for_query(undated, dated, query)).toBeGreaterThan(0)
    })

    it('mi同着はIDの昇順', () => {
        const query = make_query({ for_mi: true, mi_sort_type: MiSortType.create_time })
        const same_time = new Date('2026-08-01T00:00:00.000Z')
        const a = make_kyou({ id: 'mi-a', data_type: 'mi_create', related_time: same_time })
        const b = make_kyou({ id: 'mi-b', data_type: 'mi_create', related_time: same_time })
        expect(compare_kyou_for_query(a, b, query)).toBeLessThan(0)
    })
})

describe('並び順を選んだ列への挿入', () => {
    // 関連日時と作成日時の順が逆の2件の間に、作成日時が真ん中の記録を足す
    const old_created = make_kyou({ id: 'a', create_time: new Date('2026-08-01T00:00:00.000Z'), related_time: new Date('2026-08-09T00:00:00.000Z') })
    const new_created = make_kyou({ id: 'b', create_time: new Date('2026-08-05T00:00:00.000Z'), related_time: new Date('2026-08-01T00:00:00.000Z') })
    const added = make_kyou({ id: 'c', create_time: new Date('2026-08-03T00:00:00.000Z'), related_time: new Date('2026-07-01T00:00:00.000Z') })

    it.each([false, true])('作成日時順の列（for_mi=%s）では作成日時の位置に入る', (for_mi) => {
        const query = make_query({ for_mi, sort_type: KyouSortType.create_time_desc })
        const list = [new_created, old_created]
        insert_kyou_sorted(list, added, query)
        expect(list.map(kyou => kyou.id)).toEqual(['b', 'c', 'a'])
    })
})

describe('find_insert_index / insert_kyou_sorted', () => {
    const query = make_query({ for_mi: false })

    function make_list(): Array<Kyou> {
        return [
            make_kyou({ id: 'c', related_time: new Date('2026-08-03T00:00:00.000Z') }),
            make_kyou({ id: 'b', related_time: new Date('2026-08-02T00:00:00.000Z') }),
            make_kyou({ id: 'a', related_time: new Date('2026-08-01T00:00:00.000Z') }),
        ]
    }

    it('空リストへは先頭に入る', () => {
        expect(find_insert_index([], make_kyou(), query)).toBe(0)
    })

    it('先頭・中間・末尾を正しく求める', () => {
        const list = make_list()
        expect(find_insert_index(list, make_kyou({ id: 'z', related_time: new Date('2026-08-04T00:00:00.000Z') }), query)).toBe(0)
        expect(find_insert_index(list, make_kyou({ id: 'z', related_time: new Date('2026-08-02T12:00:00.000Z') }), query)).toBe(1)
        expect(find_insert_index(list, make_kyou({ id: 'z', related_time: new Date('2026-07-31T00:00:00.000Z') }), query)).toBe(3)
    })

    it('同一秒の中はIDの昇順で位置が決まる', () => {
        const same_time = new Date('2026-08-02T00:00:00.000Z')
        const list = [
            make_kyou({ id: 'b', related_time: same_time }),
            make_kyou({ id: 'd', related_time: same_time }),
        ]
        expect(find_insert_index(list, make_kyou({ id: 'a', related_time: same_time }), query)).toBe(0)
        expect(find_insert_index(list, make_kyou({ id: 'c', related_time: same_time }), query)).toBe(1)
        expect(find_insert_index(list, make_kyou({ id: 'e', related_time: same_time }), query)).toBe(2)
    })

    it('並び順を保って差し込む', () => {
        const list = make_list()
        const inserted = insert_kyou_sorted(list, make_kyou({ id: 'z', related_time: new Date('2026-08-02T12:00:00.000Z') }), query)
        expect(inserted).toBe(true)
        expect(list.map(kyou => kyou.id)).toEqual(['c', 'z', 'b', 'a'])
    })

    it('同じidが既にあれば何もしない', () => {
        const list = make_list()
        const inserted = insert_kyou_sorted(list, make_kyou({ id: 'b', related_time: new Date('2026-08-09T00:00:00.000Z') }), query)
        expect(inserted).toBe(false)
        expect(list.map(kyou => kyou.id)).toEqual(['c', 'b', 'a'])
    })

    it('配列は同じ参照のまま変更される(focused_kyous_listのエイリアスを切らない)', () => {
        const list = make_list()
        const same_reference = list
        insert_kyou_sorted(list, make_kyou({ id: 'z', related_time: new Date('2026-08-04T00:00:00.000Z') }), query)
        expect(list).toBe(same_reference)
        expect(list.length).toBe(4)
    })
})

describe('decide_local_insert', () => {
    it('判定できない条件の列は undecidable', () => {
        const decision = decide_local_insert(make_kyou(), make_query({ words: ['x'] }))
        expect(decision.kind).toBe('undecidable')
    })

    it('for_mi列に非miのKyouは skip(再検索は不要)', () => {
        const query = make_query({ for_mi: true })
        expect(decide_local_insert(make_kyou({ data_type: 'kmemo' }), query).kind).toBe('skip')
    })

    // サーバが返す Mi の行（mi_repository_cached_sqlite3_impl.go / mi_re_kyou_sql.go の FindKyous）:
    // 作成とチェックの行は必ず出て、期限・開始予定・終了予定の行は時刻があるときだけ出る。
    // 非mi列では、列の条件を通った行から find_filter.go の replaceLatestKyouInfos が代表の1行にまとめる
    // （順位は compareKyouEntryPriority: `_start` が先 → data_type の辞書順 → 表示時刻の降順）
    it('非mi列のMiは、代表の1行だけを返す（未完了で期限ありなら作成・チェック・期限のうち辞書順で先の mi_check）', () => {
        const create_time = new Date('2026-08-01T00:00:00.000Z')
        const limit_time = new Date('2026-08-05T00:00:00.000Z')
        const kyou = make_kyou({
            data_type: 'mi_create',
            create_time: create_time,
            typed_mi: make_mi({ create_time: create_time, update_time: create_time, limit_time: limit_time }),
        })
        const decision = decide_local_insert(kyou, make_query({ for_mi: false }))
        expect(decision.kind).toBe('insert')
        if (decision.kind === 'insert') {
            expect(decision.rows.map(row => row.data_type)).toEqual(['mi_check'])
            expect(decision.rows.map(row => row.related_time)).toEqual([create_time])
        }
        // 引数のKyouは書き換えない
        expect(kyou.data_type).toBe('mi_create')
    })

    it('非mi列のMiは、開始予定があれば開始の行を代表にする', () => {
        const create_time = new Date('2026-08-01T00:00:00.000Z')
        const start_time = new Date('2026-08-03T00:00:00.000Z')
        const kyou = make_kyou({
            data_type: 'mi_create',
            typed_mi: make_mi({ create_time: create_time, update_time: create_time, estimate_start_time: start_time }),
        })
        const decision = decide_local_insert(kyou, make_query({ for_mi: false }))
        expect(decision.kind).toBe('insert')
        if (decision.kind === 'insert') {
            expect(decision.rows.map(row => row.data_type)).toEqual(['mi_start'])
            expect(decision.rows.map(row => row.related_time)).toEqual([start_time])
        }
    })

    it('非mi列のMiReKyouは mirekyou_* の代表の行を返す', () => {
        const kyou = make_kyou({ data_type: 'mirekyou_create', typed_mirekyou: make_mi() })
        const decision = decide_local_insert(kyou, make_query({ for_mi: false }))
        expect(decision.kind).toBe('insert')
        if (decision.kind === 'insert') {
            expect(decision.rows.map(row => row.data_type)).toEqual(['mirekyou_check'])
        }
    })

    it('非mi列のMiは、行の種類ごとにその表示時刻でカレンダーにかけ、通った行から代表を選ぶ', () => {
        const create_time = new Date('2026-08-01T00:00:00.000Z')
        const limit_time = new Date('2026-08-05T00:00:00.000Z')
        const kyou = make_kyou({
            data_type: 'mi_create',
            typed_mi: make_mi({ create_time: create_time, update_time: create_time, limit_time: limit_time }),
        })
        const only_limit_day = make_query({
            for_mi: false,
            calendar_start_time: new Date('2026-08-04T00:00:00.000Z'),
            calendar_end_time: new Date('2026-08-06T00:00:00.000Z'),
        })
        const decision = decide_local_insert(kyou, only_limit_day)
        expect(decision.kind).toBe('insert')
        if (decision.kind === 'insert') {
            expect(decision.rows.map(row => row.data_type)).toEqual(['mi_limit'])
            expect(decision.rows.map(row => row.related_time)).toEqual([limit_time])
        }
        const no_day = make_query({
            for_mi: false,
            calendar_start_time: new Date('2026-09-01T00:00:00.000Z'),
            calendar_end_time: new Date('2026-09-02T00:00:00.000Z'),
        })
        expect(decide_local_insert(kyou, no_day).kind).toBe('skip')
    })

    it('同じidが既にあれば、行の種類が違っても差し込まない（列に出るのは1件につき1行）', () => {
        for (const for_mi of [false, true]) {
            const query = make_query({ for_mi: for_mi })
            const list = [make_kyou({ id: 'mi-1', data_type: 'mi_create' })]
            expect(insert_kyou_sorted(list, make_kyou({ id: 'mi-1', data_type: 'mi_check' }), query)).toBe(false)
            expect(list).toHaveLength(1)
        }
    })

    it('非mi列のmi(型付きデータ未読込)/timeisは undecidable', () => {
        const query = make_query({ for_mi: false })
        expect(decide_local_insert(make_kyou({ data_type: 'mi_create' }), query).kind).toBe('undecidable')
        expect(decide_local_insert(make_kyou({ data_type: 'timeis_start' }), query).kind).toBe('undecidable')
    })

    it('削除済みは skip', () => {
        expect(decide_local_insert(make_kyou({ is_deleted: true }), make_query()).kind).toBe('skip')
    })

    it('何行で出るか判定できない記録でも、rep かタグで外れると分かれば skip（再読込を促さない）', () => {
        const by_rep = make_query({ for_mi: false, reps: ['rep_b'] })
        expect(decide_local_insert(make_kyou({ data_type: 'mi_create', rep_name: 'rep_a' }), by_rep).kind).toBe('skip')
        const by_tag = make_query({ for_mi: false, tags: ['TagA'] })
        expect(decide_local_insert(make_kyou({ data_type: 'mi_create', tags: ['TagB'] }), by_tag).kind).toBe('skip')
        expect(decide_local_insert(make_kyou({ data_type: 'mi_create', is_deleted: true }), make_query({ for_mi: false })).kind).toBe('skip')
    })

    it('一致すれば insert で1行返す', () => {
        const decision = decide_local_insert(make_kyou(), make_query())
        expect(decision.kind).toBe('insert')
        if (decision.kind === 'insert') {
            expect(decision.rows.length).toBe(1)
        }
    })

    it('一致しなければ skip', () => {
        const decision = decide_local_insert(make_kyou({ rep_name: 'rep_a' }), make_query({ reps: ['rep_b'] }))
        expect(decision.kind).toBe('skip')
    })

    it('for_mi列では並び替え規則に合わせて related_time / data_type を書き換える', () => {
        const start_time = new Date('2026-08-10T10:00:00.000Z')
        const kyou = make_kyou({
            data_type: 'mi_create',
            typed_mi: make_mi({ estimate_start_time: start_time }),
        })
        const query = make_query({
            for_mi: true,
            mi_sort_type: MiSortType.estimate_start_time,
            mi_check_state: MiCheckState.all,
            include_create_mi: true,
            include_start_mi: true,
        })
        const decision = decide_local_insert(kyou, query)
        expect(decision.kind).toBe('insert')
        expect(kyou.data_type).toBe('mi_start')
        expect(kyou.related_time).toEqual(start_time)
    })
})

// サーバの合わせ方（find_filter_combination.go）と同じになること。画面が作る形（グループ自身は絞らない）で確かめる
describe('条件を組み合わせた列', () => {
    const jan: Partial<FindKyouQuery> = { calendar_start_time: new Date('2026-01-01T00:00:00.000Z'), calendar_end_time: new Date('2026-01-31T00:00:00.000Z') }
    const aug: Partial<FindKyouQuery> = { calendar_start_time: new Date('2026-08-01T00:00:00.000Z'), calendar_end_time: new Date('2026-08-31T00:00:00.000Z') }
    const and = (...conditions: Array<Partial<FindKyouQuery>>) => make_query({ and: conditions.map(make_query) })
    const or = (...conditions: Array<Partial<FindKyouQuery>>) => make_query({ or: conditions.map(make_query) })
    const kind_of = (kyou: Kyou, query: FindKyouQuery) => decide_local_insert(kyou, query).kind
    const kyou = make_kyou({ tags: ['TagA'] })

    it('or はどれか、and は全部に合えば差し込む。入れ子でも同じ', () => {
        expect(kind_of(kyou, or({ tags: ['TagB'] }, { tags: ['TagA'] }))).toBe('insert')
        expect(kind_of(kyou, or({ tags: ['TagB'] }, jan))).toBe('skip')
        expect(kind_of(kyou, and({ tags: ['TagA'] }, aug))).toBe('insert')
        expect(kind_of(kyou, and({ tags: ['TagA'] }, jan))).toBe('skip')
        expect(kind_of(kyou, and(or({ tags: ['TagB'] }, { tags: ['TagA'] }), or(jan, aug)))).toBe('insert')
        expect(kind_of(kyou, and(or({ tags: ['TagB'] }, { tags: ['TagA'] }), or(jan, { reps: [] })))).toBe('skip')
    })

    it('判定できない条件は、結果を左右するときだけ再読込が要る', () => {
        const words: Partial<FindKyouQuery> = { words: [], keywords: '旅行' }
        expect(kind_of(kyou, or(words, { tags: ['TagA'] })), 'もう片方で入ると決まる').toBe('insert')
        expect(kind_of(kyou, and(words, { tags: ['TagB'] })), 'もう片方で外れると決まる').toBe('skip')
        expect(kind_of(kyou, or({ ...words, tags: ['TagB'] }, jan)), '語のほかの欄だけで外れる').toBe('skip')
        expect(kind_of(kyou, or(words, { tags: ['TagB'] }))).toBe('undecidable')
        expect(kind_of(kyou, and(words, { tags: ['TagA'] }))).toBe('undecidable')
    })

    it('Not は合わない記録だけを差し込む。判定できない条件の Not は、結果を左右するときだけ再読込が要る', () => {
        const words: Partial<FindKyouQuery> = { words: [], keywords: '旅行', not: true }
        expect(kind_of(kyou, and({ tags: ['TagA'] }, { tags: ['TagB'], not: true }))).toBe('insert')
        expect(kind_of(kyou, and(aug, { tags: ['TagA'], not: true }))).toBe('skip')
        expect(kind_of(kyou, and({ tags: ['TagB'], not: true })), 'Not だけ').toBe('insert')
        expect(kind_of(kyou, or(jan, { tags: ['TagB'], not: true }))).toBe('insert')
        expect(kind_of(kyou, or(jan, { tags: ['TagA'], not: true }))).toBe('skip')
        expect(kind_of(kyou, and(aug, { or: [make_query({ tags: ['TagA'] }), make_query({ tags: ['TagB'] })], not: true })), 'グループの Not').toBe('skip')
        expect(kind_of(kyou, and(aug, words))).toBe('undecidable')
        expect(kind_of(kyou, and(aug, { ...words, tags: ['TagB'] })), '語のほかの欄だけで合わないと決まる').toBe('insert')
        expect(kind_of(kyou, and(jan, words)), 'もう片方で外れると決まる').toBe('skip')
        expect(kind_of(kyou, and({ tags: ['TagB'], hide_tags: ['TagA'], not: true })), '非表示のタグは裏返さない').toBe('skip')
        expect(does_kyou_match_query(kyou, and(aug, words)), '判定できない条件を理由に外さない').toBe(true)
        expect(does_kyou_match_query(kyou, and(aug, { tags: ['TagA'], not: true }))).toBe(false)
    })

    it('近い順の列では、入る位置が分からないので再読込を促す', () => {
        const query = or({ semantic_text: '旅行', keywords: '旅行' }, { tags: ['TagA'] })
        query.sort_type = KyouSortType.semantic_score
        expect(kind_of(kyou, query)).toBe('undecidable')
        expect(kind_of(make_kyou({ is_deleted: true }), query)).toBe('skip')
    })

    it('打刻は、開始と終了の行ごとに合わせる', () => {
        const timeis = make_kyou({ data_type: 'timeis_start', related_time: new Date('2026-01-10T00:00:00.000Z'), tags: ['TagA'] })
        Object.assign(timeis, { typed_timeis: { start_time: timeis.related_time, end_time: new Date('2026-08-10T00:00:00.000Z') } })
        const rows_of = (query: FindKyouQuery) => {
            const decision = decide_local_insert(timeis.clone(), query)
            return decision.kind === 'insert' ? decision.rows.map(row => row.data_type) : []
        }
        expect(rows_of(or(jan, aug))).toEqual(['timeis_start', 'timeis_end'])
        expect(rows_of(and(aug, { tags: ['TagA'] }))).toEqual(['timeis_end'])
        expect(rows_of(and(jan, aug)), '同じ行が両方に合わなければ入らない').toEqual([])
        expect(rows_of(and({ tags: ['TagA'] }, { ...jan, not: true })), 'Not は合った行だけを除く').toEqual(['timeis_end'])
    })

    it('タスクは記録ごとに合わせ、合った行の中から代表の1行を選ぶ', () => {
        const task = make_kyou({
            data_type: 'mi_create', tags: ['TagA'],
            typed_mi: make_mi({ limit_time: new Date('2026-01-10T00:00:00.000Z') }),
        })
        const rows_of = (query: FindKyouQuery) => {
            const decision = decide_local_insert(task.clone(), query)
            return decision.kind === 'insert' ? decision.rows.map(row => row.data_type) : []
        }
        expect(rows_of(or(jan, { tags: ['TagB'] }))).toEqual(['mi_limit'])
        expect(rows_of(and(jan, aug)), '条件ごとに別の行で合ってもよい').toEqual(['mi_check'])
        expect(rows_of(and(jan, { reps: [] }))).toEqual([])
        expect(rows_of(and({ tags: ['TagA'] }, { ...jan, not: true })), 'Not は、どれかの行が合えば記録ごと除く').toEqual([])
        expect(rows_of(and({ tags: ['TagB'], not: true })), 'Not だけでも代表の1行').toEqual(['mi_check'])
    })
})
