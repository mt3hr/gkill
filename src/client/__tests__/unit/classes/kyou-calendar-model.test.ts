/**
 * rykv の件数カレンダーの「カレンダー表示」の描き分けのテスト。
 *
 * ここを間違えても例外は出ず、カレンダーから予定や記録が消える（あるいは同じ打刻が2本描かれる）。
 * 検索結果の形（TimeIs は開始・終了の2行、Mi は代表の1行）は dev 環境での実測に合わせてある。
 * 時刻はすべて切りのよい合成値。
 */
import { describe, expect, it } from 'vitest'

import {
    build_calendar_items,
    calendar_range_of,
    fold_kyous_by_id,
    kind_of_data_type,
    layout_point_slots,
    MI_SINGLE_EDGE_DURATION_MS,
    move_focus,
    payload_from_mcp_dto,
    payloads_from_mcp_dtos,
    select_payload_targets,
    TIMEIS_LOOKBACK_MS,
    type KyouCalendarKind,
    type KyouCalendarPayload,
    type KyouCalendarPointGroup,
    type KyouCalendarRange,
    type KyouCalendarViewType,
} from '@/classes/kyou-calendar-model'
import type { KyouMCPDTO } from '@/classes/api/req_res/kyou-mcp-dto'
import type { Kyou } from '@/classes/datas/kyou'

function make_kyou(id: string, data_type: string, related_time: Date, rep_name = 'rep_a'): Kyou {
    return {
        id,
        data_type,
        rep_name,
        related_time,
        update_time: new Date(2026, 0, 1, 0, 0, 0),
    } as unknown as Kyou
}

function at(day: number, hour: number, minute = 0): Date {
    // 2026-11-xx（ローカル時刻）
    return new Date(2026, 10, day, hour, minute, 0)
}

function payload(id: string, kind: KyouCalendarKind, overrides?: Partial<KyouCalendarPayload>): KyouCalendarPayload {
    return {
        id,
        kind,
        title: `${id}_title`,
        start_time: null,
        end_time: null,
        limit_time: null,
        create_time: null,
        is_checked: false,
        ...overrides,
    }
}

const kind_label = (kind: KyouCalendarKind, _kind_key: string, source: { kyou: Kyou }): string =>
    kind === 'plugin' ? source.kyou.rep_name : `L_${kind}`

function build(kyous: Array<Kyou>, payloads: Array<KyouCalendarPayload>, view_type: KyouCalendarViewType, range: KyouCalendarRange, now = at(15, 12)) {
    const map = new Map<string, KyouCalendarPayload | null>()
    for (const p of payloads) {
        map.set(p.id, p)
    }
    return build_calendar_items(fold_kyous_by_id(kyous), map, { range, view_type, now, kind_label })
}

const day15: KyouCalendarRange = { start: at(15, 0), end: at(16, 0) }

describe('kind_of_data_type', () => {
    it('mirekyou_* を mi と取り違えない（長いプレフィックスを先に見る）', () => {
        expect(kind_of_data_type('mirekyou_start')).toBe('mirekyou')
        expect(kind_of_data_type('mi_limit')).toBe('mi')
        expect(kind_of_data_type('timeis_end')).toBe('timeis')
        expect(kind_of_data_type('git_commit_log')).toBe('git_commit_log')
        expect(kind_of_data_type('rekyou')).toBe('rekyou')
    })

    it('既知のプレフィックスに当たらないものはプラグインの記録', () => {
        expect(kind_of_data_type('claude_conversation')).toBe('plugin')
    })
})

describe('fold_kyous_by_id', () => {
    it('TimeIs の開始・終了の2行を1件にまとめ、開始の行をダイアログで開く代表にする', () => {
        const sources = fold_kyous_by_id([
            make_kyou('t1', 'timeis_end', at(15, 10)),
            make_kyou('t1', 'timeis_start', at(15, 9)),
            make_kyou('m1', 'kmemo', at(15, 9, 30)),
        ])
        expect(sources).toHaveLength(2)
        const timeis = sources.find(s => s.kyou.id === 't1')!
        expect(timeis.kyou.data_type).toBe('timeis_start')
        expect(timeis.times).toHaveLength(2)
    })
})

describe('calendar_range_of / move_focus', () => {
    it('月表示は月初の週の頭から月末の週の終わりまで（日曜始まり）', () => {
        const range = calendar_range_of('month', at(15, 12))
        expect(range.start.getDay()).toBe(0)
        expect(range.end.getDay()).toBe(0)
        expect(range.start.getTime()).toBeLessThanOrEqual(new Date(2026, 10, 1).getTime())
        expect(range.end.getTime()).toBeGreaterThan(new Date(2026, 10, 30, 23, 59, 59).getTime())
    })

    it('週表示は7日、日表示は1日', () => {
        const week = calendar_range_of('week', at(18, 12))
        expect(week.start.getDay()).toBe(0)
        expect(week.end.getTime() - week.start.getTime()).toBeGreaterThanOrEqual(7 * 24 * 3600 * 1000 - 3600 * 1000)
        expect(calendar_range_of('day', at(18, 12))).toEqual({ start: at(18, 0), end: at(19, 0) })
    })

    it('月送りは月末から送っても翌月へ進む（31日→翌月1日にする）', () => {
        expect(move_focus('month', new Date(2026, 0, 31), 1)).toEqual(new Date(2026, 1, 1))
        expect(move_focus('day', at(30, 0), 1)).toEqual(new Date(2026, 11, 1))
    })
})

describe('select_payload_targets（型付きデータを取得する対象）', () => {
    const range = day15
    const kyous = [
        make_kyou('mi_old', 'mi_create', new Date(2025, 0, 1)),
        make_kyou('t_in', 'timeis_start', at(15, 9)),
        make_kyou('t_lookback', 'timeis_start', new Date(at(15, 0).getTime() - TIMEIS_LOOKBACK_MS + 1000)),
        make_kyou('t_too_old', 'timeis_start', new Date(at(15, 0).getTime() - TIMEIS_LOOKBACK_MS - 1000)),
        make_kyou('f_in', 'idf', at(15, 9)),
        make_kyou('k_in', 'kmemo', at(15, 9)),
        make_kyou('k_out', 'kmemo', at(16, 9)),
    ]

    it('Mi は時刻によらず全部、TimeIs は遡る範囲まで。月表示では点の記録（idf を含む）を取得しない', () => {
        const ids = select_payload_targets(fold_kyous_by_id(kyous), range, 'month').map(s => s.kyou.id)
        expect(ids).toEqual(['mi_old', 't_in', 't_lookback'])
    })

    it('週・日表示では範囲内の点の記録もチップの本文のために取得する', () => {
        const ids = select_payload_targets(fold_kyous_by_id(kyous), range, 'day').map(s => s.kyou.id)
        expect(ids).toEqual(['mi_old', 't_in', 't_lookback', 'f_in', 'k_in'])
    })
})

describe('build_calendar_items: TimeIs', () => {
    it('開始→終了のブロックを1本だけ描く（2行あっても二重にならない）', () => {
        const items = build([
            make_kyou('t1', 'timeis_start', at(15, 9)),
            make_kyou('t1', 'timeis_end', at(15, 10)),
        ], [payload('t1', 'timeis', { start_time: at(15, 9), end_time: at(15, 10) })], 'day', day15)
        expect(items.events).toHaveLength(1)
        expect(items.events[0]).toMatchObject({ start: at(15, 9), end: at(15, 10), timed: true, is_running: false })
        expect(items.events[0].kyou.data_type).toBe('timeis_start')
    })

    it('実行中（end_time が null）は今の時刻まで伸ばす', () => {
        const items = build([make_kyou('t1', 'timeis_start', at(15, 9))],
            [payload('t1', 'timeis', { start_time: at(15, 9), end_time: null })], 'day', day15, at(15, 11, 30))
        expect(items.events[0]).toMatchObject({ start: at(15, 9), end: at(15, 11, 30), is_running: true })
    })

    it('前日から日をまたぐ打刻も、範囲に重なれば描く', () => {
        const items = build([make_kyou('t1', 'timeis_start', at(14, 23))],
            [payload('t1', 'timeis', { start_time: at(14, 23), end_time: at(15, 7) })], 'day', day15)
        expect(items.events).toHaveLength(1)
        expect(items.events[0].start).toEqual(at(14, 23))
    })

    it('範囲に重ならない打刻は描かない', () => {
        const items = build([make_kyou('t1', 'timeis_start', at(14, 1))],
            [payload('t1', 'timeis', { start_time: at(14, 1), end_time: at(14, 2) })], 'day', day15)
        expect(items.events).toHaveLength(0)
    })

    it('終了が開始より前の誤ったデータは開始の点にする', () => {
        const items = build([make_kyou('t1', 'timeis_start', at(15, 9))],
            [payload('t1', 'timeis', { start_time: at(15, 9), end_time: at(15, 8) })], 'day', day15)
        expect(items.events[0].end).toEqual(at(15, 9))
    })

    it('ペイロードがまだ無い TimeIs は描かない（読み込み後に描き直す）', () => {
        const items = build([make_kyou('t1', 'timeis_start', at(15, 9))], [], 'day', day15)
        expect(items.events).toHaveLength(0)
    })

    it('重なる打刻は両方描く（並べ方は VCalendar の column モードに任せる）', () => {
        const items = build([
            make_kyou('t1', 'timeis_start', at(15, 9)),
            make_kyou('t2', 'timeis_start', at(15, 9, 30)),
        ], [
            payload('t1', 'timeis', { start_time: at(15, 9), end_time: at(15, 11) }),
            payload('t2', 'timeis', { start_time: at(15, 9, 30), end_time: at(15, 10) }),
        ], 'week', calendar_range_of('week', at(15, 0)))
        expect(items.events.map(e => e.kyou.id)).toEqual(['t1', 't2'])
    })
})

describe('build_calendar_items: Mi', () => {
    it('予定開始〜予定終了をブロック、期限を長さ0のマークで描く', () => {
        const items = build([make_kyou('m1', 'mi_start', at(15, 13))], [payload('m1', 'mi', {
            start_time: at(15, 13), end_time: at(15, 15), limit_time: at(15, 18),
        })], 'day', day15)
        expect(items.events).toHaveLength(2)
        expect(items.events[0]).toMatchObject({ start: at(15, 13), end: at(15, 15), is_limit: false })
        expect(items.events[1]).toMatchObject({ start: at(15, 18), end: at(15, 18), is_limit: true })
    })

    it('予定開始だけのものは決まった長さのブロックにする', () => {
        const items = build([make_kyou('m1', 'mi_start', at(15, 13))],
            [payload('m1', 'mi', { start_time: at(15, 13) })], 'day', day15)
        expect(items.events[0].end.getTime() - items.events[0].start.getTime()).toBe(MI_SINGLE_EDGE_DURATION_MS)
        expect(items.events[0].single_edge).toBe('start')
    })

    it('片方だけの予定には、どちらが決まっているかのマークを付ける（両方あれば付けない）', () => {
        const edge_of = (value: Partial<KyouCalendarPayload>) =>
            build([make_kyou('m1', 'mi_start', at(15, 13))], [payload('m1', 'mi', value)], 'day', day15).events[0].single_edge
        expect(edge_of({ end_time: at(15, 15) })).toBe('end')
        expect(edge_of({ start_time: at(15, 13), end_time: at(15, 15) })).toBeNull()
    })

    it('予定も期限も無いタスクは作成日の終日欄に置く（代表の行の時刻ではなく作成日時を使う）', () => {
        const items = build([make_kyou('m1', 'mi_check', at(20, 9))],
            [payload('m1', 'mi', { create_time: at(15, 8) })], 'day', day15)
        expect(items.events).toHaveLength(1)
        expect(items.events[0]).toMatchObject({ start: at(15, 0), timed: false })
    })

    it('完了したタスクは灰色、リポストタスクは種類名を題名にする', () => {
        const items = build([
            make_kyou('m1', 'mi_start', at(15, 13)),
            make_kyou('r1', 'mirekyou_start', at(15, 14)),
        ], [
            payload('m1', 'mi', { start_time: at(15, 13), end_time: at(15, 14), is_checked: true }),
            payload('r1', 'mirekyou', { start_time: at(15, 14), end_time: at(15, 15), title: '' }),
        ], 'day', day15)
        expect(items.events[0].color).toBe('grey')
        expect(items.events[1].name).toBe('L_mirekyou')
    })
})

describe('build_calendar_items: 期間の無い記録', () => {
    const week = calendar_range_of('week', at(15, 0))
    const kyous = [
        make_kyou('k1', 'kmemo', at(15, 9, 0)),
        make_kyou('k2', 'kmemo', at(15, 9, 10)),
        make_kyou('k3', 'kmemo', at(15, 9, 20)),
        make_kyou('c1', 'kc', at(15, 9, 30)),
        make_kyou('img', 'idf', at(15, 9, 40)),
        make_kyou('doc', 'idf', at(15, 9, 50)),
        make_kyou('p1', 'claude_conversation', at(15, 10), 'plugin_rep_a'),
        make_kyou('p2', 'claude_conversation', at(15, 10, 5), 'plugin_rep_b'),
    ]
    const payloads = [
        payload('img', 'idf', { title: 'img.jpg' }),
        payload('doc', 'idf', { title: 'doc.pdf' }),
    ]

    it('週・日表示は同じ時間帯・同じ種類をまとめ、1件ならその本文を出す', () => {
        const items = build(kyous, payloads, 'week', week)
        const groups = items.point_groups.get('2026-11-15')!
        const by_kind = new Map(groups.map(g => [g.kind_key, g]))
        expect(by_kind.get('kmemo')!.items).toHaveLength(3)
        expect(by_kind.get('kc')!.items).toHaveLength(1)
        expect(by_kind.get('kc')!.items[0].label).toBe('L_kc')
        // プラグインは rep ごとに分ける
        expect(by_kind.get('plugin:plugin_rep_a')!.kind_label).toBe('plugin_rep_a')
        expect(by_kind.get('plugin:plugin_rep_b')!.items).toHaveLength(1)
    })

    it('画像の idf も他の記録と同じく描く', () => {
        const items = build(kyous, payloads, 'week', week)
        const idf = items.point_groups.get('2026-11-15')!.find(g => g.kind_key === 'idf')!
        expect(idf.items.map(i => i.kyou.id)).toEqual(['img', 'doc'])
        expect(idf.items.map(i => i.label)).toEqual(['img.jpg', 'doc.pdf'])
    })

    it('月表示は日ごと・種類ごとの件数バッジにする（多い順）', () => {
        const items = build(kyous, payloads, 'month', calendar_range_of('month', at(15, 0)))
        expect(items.point_groups.size).toBe(0)
        const badges = items.badges.get('2026-11-15')!
        expect(badges[0]).toMatchObject({ kind_key: 'kmemo', count: 3 })
        expect(badges.find(b => b.kind_key === 'idf')!.count).toBe(2)
    })
})

describe('layout_point_slots', () => {
    function group(kind_key: string, hour: number, count: number): KyouCalendarPointGroup {
        return {
            key: `2026-11-15/${hour}/${kind_key}`, day_key: '2026-11-15', hour, kind_key, kind_label: `L_${kind_key}`, color: 'grey',
            items: Array.from({ length: count }, (_, i) => ({
                kyou: make_kyou(`${kind_key}${i}`, 'kmemo', at(15, hour, i)), label: `${kind_key}${i}`, time: at(15, hour, i),
            })),
        }
    }

    it('同じ種類が複数なら「種類×件数」、1件ならその本文', () => {
        const slots = layout_point_slots([group('kmemo', 9, 5), group('kc', 9, 1)])
        expect(slots.map(s => s.label)).toEqual(['L_kmemo×5', 'kc0'])
        expect(slots.map(s => s.slot_index)).toEqual([0, 1])
    })

    it('1時間に積める数を超えたら最後の枠に残りを「+件数」でまとめる', () => {
        const slots = layout_point_slots([group('a', 9, 1), group('b', 9, 1), group('c', 9, 2), group('d', 9, 1)], 3)
        expect(slots.map(s => s.label)).toEqual(['a0', 'b0', '+3'])
        expect(slots[2].items).toHaveLength(3)
        expect(slots[2].slot_index).toBe(2)
    })
})

describe('payload_from_mcp_dto', () => {
    function dto(id: string, data_type: string, p: KyouMCPDTO['payload']): KyouMCPDTO {
        return { id, data_type, rep_name: 'rep_a', related_time: '2026-11-15T00:00:00Z', update_time: '2026-11-15T00:00:00Z', payload: p }
    }

    it('TimeIs は start_time / end_time、Mi は estimate_* を期間に読む', () => {
        expect(payload_from_mcp_dto(dto('t1', 'timeis_start', { kind: 'timeis', title: 'T', start_time: '2026-11-15T09:00:00Z', end_time: null }))).toMatchObject({
            kind: 'timeis', title: 'T', start_time: new Date('2026-11-15T09:00:00Z'), end_time: null,
        })
        expect(payload_from_mcp_dto(dto('m1', 'mi_start', { kind: 'mi', title: 'M', estimate_start_time: '2026-11-15T09:00:00Z', limit_time: '2026-11-16T00:00:00Z' }))).toMatchObject({
            kind: 'mi', start_time: new Date('2026-11-15T09:00:00Z'), end_time: null, limit_time: new Date('2026-11-16T00:00:00Z'),
        })
    })

    it('Go のゼロ値の時刻は「値なし」として読む', () => {
        expect(payload_from_mcp_dto(dto('m1', 'mi_create', { kind: 'mi', title: 'M', create_time: '0001-01-01T00:00:00Z' }))!.create_time).toBeNull()
    })

    it('メモは1行目、ファイルはファイル名を本文にする', () => {
        expect(payload_from_mcp_dto(dto('k1', 'kmemo', { kind: 'kmemo', content: '\n一行目\n二行目' }))!.title).toBe('一行目')
        expect(payload_from_mcp_dto(dto('f1', 'idf', { kind: 'idf', file_name: 'a.jpg', is_image: true }))!.title).toBe('a.jpg')
    })

    it('気分は、いくつ中の値かが分かるように「8/10」と出す', () => {
        expect(payload_from_mcp_dto(dto('l1', 'lantana', { kind: 'lantana', mood: 8 }))!.title).toBe('8/10')
        expect(payload_from_mcp_dto(dto('l2', 'lantana', { kind: 'lantana', mood: 0 }))!.title).toBe('0/10')
    })

    it('行の種類ごとに来た同じ ID の DTO は1件にまとめる', () => {
        const payloads = payloads_from_mcp_dtos([
            dto('t1', 'timeis_start', { kind: 'timeis', title: 'T', start_time: '2026-11-15T09:00:00Z' }),
            dto('t1', 'timeis_end', { kind: 'timeis', title: 'T', start_time: '2026-11-15T09:00:00Z' }),
        ])
        expect(payloads.size).toBe(1)
    })
})
