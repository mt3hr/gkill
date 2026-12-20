/**
 * 一覧の並び順。検索結果はサーバが並べ、アイコンで切り替えたときは画面が並べるので、
 * 同じ表（src/server/gkill/api/testdata/kyou_sort.json）で両方を検査する。
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it } from 'vitest'
import { reactive } from 'vue'

import '@/classes/api/gkill-api'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { normalize_result_options, effective_kyou_sort_type, inherit_result_options, KyouSortType, next_kyou_sort_type, parse_kyou_sort_type } from '@/classes/api/find_query/kyou-sort-type'
import { MiSortType } from '@/classes/api/find_query/mi-sort-type'
import { sort_kyous_in_place, to_sorted_kyous } from '@/classes/kyou-sort'
import type { Kyou } from '@/classes/datas/kyou'

interface SharedTable {
    kyous: Array<{ id: string, related_time: string, create_time: string, update_time: string, score: number, data_type: string }>
    orders: Record<string, Array<string>>
}

const table = JSON.parse(readFileSync(resolve(process.cwd(), 'src/server/gkill/api/testdata/kyou_sort.json'), 'utf8')) as SharedTable

const table_kyous = table.kyous.map(row => ({
    id: row.id,
    data_type: row.data_type,
    related_time: new Date(row.related_time),
    create_time: new Date(row.create_time),
    update_time: new Date(row.update_time),
})) as unknown as Array<Kyou>
const table_scores = Object.fromEntries(table.kyous.map(row => [row.id, row.score]))

function labels(kyous: Array<Kyou>): Array<string> {
    return kyous.map(kyou => `${kyou.id}/${kyou.data_type}`)
}

function make_query(sort_type: KyouSortType, semantic_text: string | null = null): FindKyouQuery {
    const query = new FindKyouQuery()
    query.sort_type = sort_type
    query.is_sort_type_selected = true
    query.semantic_text = semantic_text
    return query
}

describe('to_sorted_kyous / sort_kyous_in_place', () => {
    it.each(Object.values(KyouSortType))('%s はサーバと同じ並びになる', (sort_type) => {
        for (const source of [table_kyous, table_kyous.slice().reverse()]) {
            expect(labels(to_sorted_kyous(source, sort_type, table_scores))).toEqual(table.orders[sort_type])
        }
    })

    it('関連日時順は、サーバの検索結果と同じく秒で比べる（同じ秒は ID 順）', () => {
        const a = { id: 'a', data_type: 'kmemo', related_time: new Date('2024-01-01T00:00:00.100Z') } as unknown as Kyou
        const b = { id: 'b', data_type: 'kmemo', related_time: new Date('2024-01-01T00:00:00.900Z') } as unknown as Kyou
        expect(labels(to_sorted_kyous([b, a], KyouSortType.related_time_desc))).toEqual(['a/kmemo', 'b/kmemo'])
    })

    it('in_place は配列を差し替えずに並べ替え、件数が多くても例外にならない', () => {
        const count = 150000
        const list = reactive(Array.from({ length: count }, (_, i) => ({
            id: i.toString().padStart(6, '0'), data_type: 'kmemo', related_time: new Date(i * 1000),
        }))) as unknown as Array<Kyou>
        const same_list = list
        sort_kyous_in_place(list, KyouSortType.related_time_desc)
        expect(list).toBe(same_list)
        expect(list).toHaveLength(count)
        expect(list[0].id).toBe('149999')
        expect(list[count - 1].id).toBe('000000')
    })
})

describe('並び順の切り替え', () => {
    function cycle(query: FindKyouQuery): Array<KyouSortType> {
        const seen: Array<KyouSortType> = []
        for (let i = 0; i < 5; i++) {
            query.sort_type = next_kyou_sort_type(query)
            seen.push(query.sort_type)
        }
        return seen
    }

    it('意味検索をしていない列は、関連日時 → 作成日時 → 更新日時 → 関連日時', () => {
        const { related_time_desc, create_time_desc, update_time_desc } = KyouSortType
        for (const semantic_text of [null, '  ']) {
            expect(cycle(make_query(related_time_desc, semantic_text)))
                .toEqual([create_time_desc, update_time_desc, related_time_desc, create_time_desc, update_time_desc])
        }
    })

    it('意味検索の列は、更新日時の次に近さが入る', () => {
        const { related_time_desc, create_time_desc, update_time_desc, semantic_score } = KyouSortType
        expect(cycle(make_query(related_time_desc, '旅行')))
            .toEqual([create_time_desc, update_time_desc, semantic_score, related_time_desc, create_time_desc])
    })

    it('検索文が無ければ、近さ順は関連日時順として扱う', () => {
        expect(effective_kyou_sort_type(make_query(KyouSortType.semantic_score))).toBe(KyouSortType.related_time_desc)
        expect(effective_kyou_sort_type(make_query(KyouSortType.semantic_score, '旅行'))).toBe(KyouSortType.semantic_score)
    })

    it('保存した値が未定義のものならデフォルトの順にする', () => {
        expect(parse_kyou_sort_type('unknown')).toBe(KyouSortType.related_time_desc)
        expect(parse_kyou_sort_type(undefined)).toBe(KyouSortType.related_time_desc)
        expect(parse_kyou_sort_type('update_time_desc')).toBe(KyouSortType.update_time_desc)
    })
})

describe('並び順と意味検索の絞り方の引き継ぎ', () => {
    it('意味検索のままなら全部引き継ぐ', () => {
        const source = make_query(KyouSortType.semantic_score, '旅行')
        source.semantic_min_score = 0.5
        source.semantic_top_k = 10
        source.semantic_max_per_text = 1
        source.semantic_image_min_score = 0.6
        const target = make_query(KyouSortType.related_time_desc, '海')
        inherit_result_options(target, source)
        expect(target).toMatchObject({ semantic_image_min_score: 0.6, sort_type: KyouSortType.semantic_score, semantic_min_score: 0.5, semantic_top_k: 10, semantic_max_per_text: 1 })
    })

    it('意味検索をやめたら、近さ順は関連日時順に戻り、絞り方も消える。日時の順は残る', () => {
        const query = make_query(KyouSortType.semantic_score)
        query.semantic_min_score = 0.5
        query.semantic_top_k = 10
        query.semantic_max_per_text = 1
        query.semantic_image_min_score = 0.6
        normalize_result_options(query)
        expect(query).toMatchObject({ semantic_image_min_score: null, sort_type: KyouSortType.related_time_desc, semantic_min_score: null, semantic_top_k: null, semantic_max_per_text: null })

        const created = make_query(KyouSortType.create_time_desc)
        normalize_result_options(created)
        expect(created.sort_type).toBe(KyouSortType.create_time_desc)
    })
})

describe('並び順を選んでいないときの自動の並び順', () => {
    function make_automatic(values: Partial<FindKyouQuery>): FindKyouQuery {
        const query = Object.assign(new FindKyouQuery(), values) as FindKyouQuery
        normalize_result_options(query)
        return query
    }

    it('「意味」「類似」は近い順、ほかと、まだ何も書いていない「意味」は関連日時の新しい順', () => {
        expect(make_automatic({ semantic_text: '旅行' }).sort_type).toBe(KyouSortType.semantic_score)
        expect(make_automatic({ similar_kyou_id: 'kyou-a' }).sort_type).toBe(KyouSortType.semantic_score)
        expect(make_automatic({}).sort_type).toBe(KyouSortType.related_time_desc)
        expect(make_automatic({ semantic_text: ' ' }).sort_type).toBe(KyouSortType.related_time_desc)
    })

    it('探し方を変えると、並び順も付いてくる', () => {
        const query = make_automatic({ semantic_text: '旅行' })
        const words = new FindKyouQuery()
        inherit_result_options(words, query)
        expect(words).toMatchObject({ sort_type: KyouSortType.related_time_desc, is_sort_type_selected: false })
        const similar = new FindKyouQuery()
        similar.similar_kyou_id = 'kyou-a'
        inherit_result_options(similar, words)
        expect(similar.sort_type).toBe(KyouSortType.semantic_score)
    })

    it('利用者が選んだ並び順は、探し方や検索文を変えても変えない', () => {
        for (const selected of [KyouSortType.related_time_desc, KyouSortType.create_time_desc]) {
            const source = make_query(selected, '旅行')
            const target = new FindKyouQuery()
            target.semantic_text = '海'
            inherit_result_options(target, source)
            expect(target).toMatchObject({ sort_type: selected, is_sort_type_selected: true })
        }
        const source = make_query(KyouSortType.create_time_desc)
        const target = new FindKyouQuery()
        target.semantic_text = '旅行'
        inherit_result_options(target, source)
        expect(target.sort_type).toBe(KyouSortType.create_time_desc)
    })

    it('タスクの画面も近い順。並び順の欄を標準から変えていれば、欄の順にする', () => {
        expect(make_automatic({ for_mi: true, semantic_text: '旅行' }).sort_type).toBe(KyouSortType.semantic_score)
        expect(make_automatic({ for_mi: true, semantic_text: '旅行', mi_sort_type: MiSortType.limit_time }).sort_type).toBe(KyouSortType.related_time_desc)
    })
})
