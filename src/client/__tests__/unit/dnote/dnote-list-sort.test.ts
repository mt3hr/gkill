/**
 * Dnote の集計リストの並べ替え（集計値 / 集計キー × 降順 / 昇順）。
 *
 * - デフォルト（欄の無い旧 JSON を含む）は「集計値の降順」= 並べ替えを足す前と同じ並び
 * - 集計値は型（件数の number / 平均の AverageInfo）をそろえて絶対値で比べる。
 *   以前は平均（AverageInfo）を引き算して NaN になり、並びが読み込みのたびに不定だった
 * - 集計キーは数字の大小込みの文字列順（気分の "10" と "9"、日付）。曜日だけは月曜始まりの序数
 * - 同じ集計値どうしはキーの昇順（並びを揺らさない）
 * - 保存する JSON に sort_target / sort_order を書き、未定義の値・欠けた値はデフォルトとして扱う（Dnote 全体を失敗させない）
 */
import { describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { makeKyouWithLantana, makeKyouWithNlog } from '../../helpers/factory'

vi.mock('@/classes/dnote/kyou-loader', () => ({
    default: vi.fn(async (_abort: unknown, kyous: unknown[]) => kyous),
}))

import { DnoteListAggregator } from '@/classes/dnote/dnote-list-aggregator'
import { parse_dnote_list_sort_order, parse_dnote_list_sort_target, sort_aggregated_items } from '@/classes/dnote/dnote-list-sort'
import type AggregatedItem from '@/classes/dnote/aggregate-grouping-list-result-record'
import AverageInfo from '@/classes/dnote/dnote-aggregate-target/average-info'
import DataTypePrefixPredicate from '@/classes/dnote/dnote-predicate/data-type-prefix-predicate'
import AggregateSumNlogAmount from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-nlog-amount'
import AggregateCountKyou from '@/classes/dnote/dnote-aggregate-target/aggregate-count-kyou'
import NlogShopNameGetter from '@/classes/dnote/dnote-key-getter/nlog-shop-name-getter'
import LantanaMoodGetter from '@/classes/dnote/dnote-key-getter/lantana-mood-getter'
import RelatedWeekDayGetter from '@/classes/dnote/dnote-key-getter/related-week-day-getter'
import TitleGetter from '@/classes/dnote/dnote-key-getter/title-getter'
import type { Kyou } from '@/classes/datas/kyou'
import { useDnoteView } from '@/classes/use-dnote-view'
import type { DnoteViewProps } from '@/pages/views/dnote-view-props'
import type { DnoteEmits } from '@/pages/views/dnote-emits'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'

const controller = new AbortController()
const empty_query = {} as never

function with_clone<T extends Record<string, unknown>>(obj: T): Kyou {
    const kyou = obj as T & { clone: () => T }
    kyou.clone = () => ({ ...obj })
    return kyou as unknown as Kyou
}

function shop_kyous(): Array<Kyou> {
    // 店ごとの支出の合計（テスト由来の合成値）: 店B 700 / 店A 300 / 店C 300 / 店10 50 / 店9 50
    return [
        with_clone(makeKyouWithNlog('店A', '品', -300)),
        with_clone(makeKyouWithNlog('店B', '品', -500)),
        with_clone(makeKyouWithNlog('店B', '品', -200)),
        with_clone(makeKyouWithNlog('店C', '品', -300)),
        with_clone(makeKyouWithNlog('店10', '品', -50)),
        with_clone(makeKyouWithNlog('店9', '品', -50)),
    ]
}

async function aggregate_shops(sort_target?: 'value' | 'key', sort_order?: 'desc' | 'asc') {
    const aggregator = new DnoteListAggregator(new DataTypePrefixPredicate('nlog'), new NlogShopNameGetter(), new AggregateSumNlogAmount(), sort_target, sort_order)
    const result = await aggregator.aggregate_grouping_list(controller, shop_kyous(), empty_query, true)
    return result.map((item) => item.title)
}

describe('集計リストの並べ替え', () => {
    it('デフォルトは集計値の降順（絶対値。支出の大きい順）で、同じ値はキーの昇順', async () => {
        expect(await aggregate_shops()).toEqual(['店B', '店A', '店C', '店9', '店10'])
        expect(await aggregate_shops('value', 'desc')).toEqual(['店B', '店A', '店C', '店9', '店10'])
    })

    it('集計値の昇順', async () => {
        expect(await aggregate_shops('value', 'asc')).toEqual(['店9', '店10', '店A', '店C', '店B'])
    })

    it('集計キーの昇順・降順は数字の大小込みの文字列順', async () => {
        expect(await aggregate_shops('key', 'asc')).toEqual(['店9', '店10', '店A', '店B', '店C'])
        expect(await aggregate_shops('key', 'desc')).toEqual(['店C', '店B', '店A', '店10', '店9'])
    })

    it('気分のキーは "10" が "9" の後に来る', async () => {
        const kyous = [10, 9, 2, 10].map((mood) => with_clone(makeKyouWithLantana(mood)))
        const aggregator = new DnoteListAggregator(new DataTypePrefixPredicate('lantana'), new LantanaMoodGetter(), new AggregateCountKyou(), 'key', 'asc')
        const result = await aggregator.aggregate_grouping_list(controller, kyous, empty_query, true)
        expect(result.map((item) => item.title)).toEqual(['2', '9', '10'])
    })

    it('平均（AverageInfo）の集計値でも並ぶ（以前は NaN で並びが不定だった）', () => {
        const average = (total: number, count: number) => {
            const info = new AverageInfo()
            info.total_value = total
            info.total_count = count
            return info
        }
        const items: Array<AggregatedItem> = [
            { title: 'a', value: average(10, 2), match_kyous: [] },   // 平均 5
            { title: 'b', value: average(30, 3), match_kyous: [] },   // 平均 10
            { title: 'c', value: average(2, 2), match_kyous: [] },    // 平均 1
        ]
        sort_aggregated_items(items, new TitleGetter(), 'value', 'desc')
        expect(items.map((item) => item.title)).toEqual(['b', 'a', 'c'])
        sort_aggregated_items(items, new TitleGetter(), 'value', 'asc')
        expect(items.map((item) => item.title)).toEqual(['c', 'a', 'b'])
    })

    it('曜日のキーは曜日名の文字列順ではなく月曜始まりの序数で並ぶ', () => {
        const getter = new RelatedWeekDayGetter()
        // 2024-01-01 は月曜（合成値）。日・水・月・土の順に作る
        const days = ['2024-01-07', '2024-01-03', '2024-01-01', '2024-01-06']
        const items: Array<AggregatedItem> = days.map((day) => {
            const kyou = { related_time: new Date(`${day}T12:00:00`) } as unknown as Kyou
            return { title: getter.get_keys(kyou)[0], value: 1, match_kyous: [kyou] }
        })
        const ordinal_titles = ['2024-01-01', '2024-01-03', '2024-01-06', '2024-01-07']
            .map((day) => getter.get_keys({ related_time: new Date(`${day}T12:00:00`) } as unknown as Kyou)[0])

        sort_aggregated_items(items, getter, 'key', 'asc')
        expect(items.map((item) => item.title)).toEqual(ordinal_titles)
        sort_aggregated_items(items, getter, 'key', 'desc')
        expect(items.map((item) => item.title)).toEqual([...ordinal_titles].reverse())
    })

    it('未定義の値・欠けた値はデフォルト（集計値の降順）として扱う', () => {
        expect(parse_dnote_list_sort_target(undefined)).toBe('value')
        expect(parse_dnote_list_sort_target('title')).toBe('value')
        expect(parse_dnote_list_sort_target('key')).toBe('key')
        expect(parse_dnote_list_sort_order(undefined)).toBe('desc')
        expect(parse_dnote_list_sort_order('ASC')).toBe('desc')
        expect(parse_dnote_list_sort_order('asc')).toBe('asc')
    })
})

describe('集計リストの並べ替えの保存（DNOTE_JSON_DATA）', () => {
    function list_json(id: string, extra: Record<string, unknown>) {
        return {
            id: id,
            title: id,
            prefix: '',
            suffix: '',
            aggregate_target: { type: 'AggregateCountKyou' },
            predicate: { logic: 'AND', predicates: [] },
            key_getter: { type: 'TitleGetter' },
            ...extra,
        }
    }

    it('欄の無い旧 JSON はデフォルトで読み、保存すると欄を書く。保存した値は読み直してもそのまま', async () => {
        const dnote_json_data = [{
            name: 'def',
            dnote_item_table_view_data: [[]],
            dnote_list_item_table_view_data: [
                list_json('old', {}),
                list_json('key_asc', { sort_target: 'key', sort_order: 'asc' }),
                list_json('broken', { sort_target: 'nope', sort_order: 42 }),
            ],
        }]
        const emits = vi.fn()
        const view = useDnoteView({
            props: {
                gkill_api: {},
                application_config: { dnote_json_data: dnote_json_data },
                query: new FindKyouQuery(),
                checked_kyous: [],
                app_content_height: 0,
                app_content_width: 0,
                editable: true,
            } as unknown as DnoteViewProps,
            emits: emits as unknown as DnoteEmits,
        })
        await nextTick()

        const lists = view.dnote_list_item_table_view_data.value
        expect(lists.map((list) => [list.id, list.sort_target, list.sort_order])).toEqual([
            ['old', 'value', 'desc'],
            ['key_asc', 'key', 'asc'],
            ['broken', 'value', 'desc'],
        ])

        await view.apply()
        const applied = emits.mock.calls.find((call) => call[0] === 'requested_apply_dnote')
        expect(applied, 'requested_apply_dnote が出ていない').toBeTruthy()
        const saved_lists = (applied![1] as Array<Record<string, unknown>>)[0].dnote_list_item_table_view_data as Array<Record<string, unknown>>
        expect(saved_lists.map((list) => [list.id, list.sort_target, list.sort_order])).toEqual([
            ['old', 'value', 'desc'],
            ['key_asc', 'key', 'asc'],
            ['broken', 'value', 'desc'],
        ])
    })
})
