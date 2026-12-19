/**
 * カレンダー表示が型付きデータをまとめて取得する `get_typed_kyou_dtos` のテスト。
 *
 * - 本体（GkillAPI）: ID を 1000 件ずつに分けて `/api/get_kyous_mcp` を最大3本並べる。
 *   分けないと `FindQuery.IDs` が 6553 件（コード由来: SQLite のプレースホルダ上限）を超えた時点で
 *   **エラーも立てずに0件**になり、カレンダーから予定が消える。
 *   1頁が max_size_mb を超えたときは next_cursor で続きを取る（取らないと後ろの記録が、エラーも出ずに欠ける）
 * - 通信しない派生（共有・HTML 出力）: `/api/get_kyous_mcp` を呼ばず、手元の型付きデータから組み立てる
 */
import { describe, it, expect, vi } from 'vitest'
import { GkillAPI, GkillAPIForExportedKyou, GET_TYPED_KYOU_DTOS_CHUNK_SIZE, GET_TYPED_KYOU_DTOS_CONCURRENCY } from '@/classes/api/gkill-api'
import { GetKyousMCPResponse } from '@/classes/api/req_res/get-kyous-mcp-response'
import type { GetKyousMCPRequest } from '@/classes/api/req_res/get-kyous-mcp-request'
import { Kyou } from '@/classes/datas/kyou'
import { TimeIs } from '@/classes/datas/time-is'
import type { GkillError } from '@/classes/api/gkill-error'

function make_kyou(id: string, data_type = 'kmemo'): Kyou {
    const kyou = new Kyou()
    kyou.id = id
    kyou.data_type = data_type
    kyou.related_time = new Date(2026, 10, 15, 9, 0, 0)
    kyou.update_time = new Date(2026, 10, 15, 9, 0, 0)
    return kyou
}

function make_response(ids: Array<string>, has_more = false, next_cursor = ''): GetKyousMCPResponse {
    const res = new GetKyousMCPResponse()
    res.kyous = ids.map(id => ({
        id, data_type: 'kmemo', rep_name: 'rep_a', related_time: '2026-11-15T00:00:00Z', update_time: '2026-11-15T00:00:00Z',
        payload: { kind: 'kmemo', content: id },
    }))
    res.has_more = has_more
    res.next_cursor = next_cursor
    return res
}

describe('GkillAPI.get_typed_kyou_dtos', () => {
    it('ID を1回あたり上限件数ずつに分け、同時に送る本数を上限で抑える', async () => {
        const api = GkillAPI.get_instance()
        const kyous = Array.from({ length: 2500 }, (_, i) => make_kyou(`k${i}`))
        // 行の種類ごとに来る重複（TimeIs の開始・終了）は ID で1回だけ問い合わせる
        kyous.push(make_kyou('k0'))
        let in_flight = 0
        let max_in_flight = 0
        const spy = vi.spyOn(api, 'get_kyous_mcp').mockImplementation(async (req: GetKyousMCPRequest) => {
            in_flight++
            max_in_flight = Math.max(max_in_flight, in_flight)
            await new Promise(resolve => setTimeout(resolve, 5))
            in_flight--
            return make_response(req.query.ids)
        })
        try {
            const { dtos, errors } = await api.get_typed_kyou_dtos(kyous, new AbortController())
            expect(errors).toEqual([])
            expect(spy).toHaveBeenCalledTimes(3)
            for (const call of spy.mock.calls) {
                expect(call[0].query.ids.length).toBeLessThanOrEqual(GET_TYPED_KYOU_DTOS_CHUNK_SIZE)
                // 列の FindKyouQuery を送らない（tags / reps の [] = 0件指定が wire に乗らない）
                expect(Object.keys(call[0].query).sort()).toEqual(['ids', 'include_create_mi', 'include_end_timeis'])
            }
            expect(new Set(spy.mock.calls.flatMap(c => c[0].query.ids)).size).toBe(2500)
            expect(dtos).toHaveLength(2500)
            expect(max_in_flight).toBeLessThanOrEqual(GET_TYPED_KYOU_DTOS_CONCURRENCY)
        } finally {
            spy.mockRestore()
        }
    })

    it('1頁に収まらなかった分は next_cursor で続きを取る', async () => {
        const api = GkillAPI.get_instance()
        const spy = vi.spyOn(api, 'get_kyous_mcp').mockImplementation(async (req: GetKyousMCPRequest) => {
            return req.cursor === '' ? make_response(['a'], true, 'cursor_1') : make_response(['b'])
        })
        try {
            const { dtos } = await api.get_typed_kyou_dtos([make_kyou('a'), make_kyou('b')], new AbortController())
            expect(spy.mock.calls.map(c => c[0].cursor)).toEqual(['', 'cursor_1'])
            expect(dtos.map(d => d.id)).toEqual(['a', 'b'])
        } finally {
            spy.mockRestore()
        }
    })

    it('エラーが返ったら残りのチャンクを送らずにエラーを返す', async () => {
        const api = GkillAPI.get_instance()
        const error = { error_code: 'ERR_TEST', error_message: 'failed' } as unknown as GkillError
        const spy = vi.spyOn(api, 'get_kyous_mcp').mockImplementation(async () => {
            const res = new GetKyousMCPResponse()
            res.errors = [error]
            return res
        })
        try {
            const kyous = Array.from({ length: GET_TYPED_KYOU_DTOS_CHUNK_SIZE * 5 }, (_, i) => make_kyou(`k${i}`))
            const { errors } = await api.get_typed_kyou_dtos(kyous, new AbortController())
            expect(errors.length).toBeGreaterThan(0)
            expect(spy.mock.calls.length).toBeLessThanOrEqual(GET_TYPED_KYOU_DTOS_CONCURRENCY)
        } finally {
            spy.mockRestore()
        }
    })
})

describe('通信しない派生クラスの get_typed_kyou_dtos', () => {
    it('get_kyous_mcp を呼ばず、埋め込んだ型付きデータから組み立てる。一覧の行は書き換えない', async () => {
        const api = GkillAPIForExportedKyou.get_instance_for_exported_kyou()
        const timeis = new TimeIs()
        timeis.id = 't1'
        timeis.title = 'timeis_title'
        timeis.start_time = new Date(2026, 10, 15, 9, 0, 0)
        timeis.end_time = null
        timeis.update_time = new Date(2026, 10, 15, 9, 0, 0)
        const saved_timeiss = api.timeiss
        api.timeiss = [timeis]
        const spy = vi.spyOn(api, 'get_kyous_mcp')
        const previous = GkillAPI.get_gkill_api()
        GkillAPI.set_gkill_api(api)
        try {
            const row = make_kyou('t1', 'timeis_start')
            const { dtos, errors } = await api.get_typed_kyou_dtos([row], new AbortController())
            expect(errors).toEqual([])
            expect(spy).not.toHaveBeenCalled()
            expect(dtos).toHaveLength(1)
            expect(dtos[0].payload).toMatchObject({ kind: 'timeis', title: 'timeis_title', end_time: null })
            expect(row.is_typed_data_loaded).toBe(false)
            expect(row.typed_timeis).toBeNull()
        } finally {
            GkillAPI.set_gkill_api(previous)
            api.timeiss = saved_timeiss
            spy.mockRestore()
        }
    })
})
