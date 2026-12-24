/**
 * Dnote の2つの決まりを確かめる。
 *
 * 1. 推移グラフは点が0個のとき v-sparkline を描かない。
 *    Vuetify の VTrendline / VBarline はマウスを乗せると、最寄りの点が無くても currentIndex=0 を立て、
 *    描画で points[0].value を読んで TypeError（reading 'value'）で失敗する。点が空になるのは
 *    集計前・rykv の KyouListView 読み込み中・ApplicationConfig の編集画面で、そこへマウスを乗せると
 *    「画面の処理で予期しないエラー」が出ていた。
 * 2. 編集画面（editable: ApplicationConfig の Dnote）は集計しない。
 *    集計する Kyou が無いのに、開くたびに reload で集計の流れをすべて実行していた。
 */
import { describe, expect, it, vi } from 'vitest'
import { shallowMount } from '@vue/test-utils'

// 子のダイアログ・メニューは Vuetify を引き込む（vitest は node_modules の .css を解決できない）
vi.mock('@/pages/views/dnote-trend-graph-context-menu.vue', () => ({
    default: { name: 'dnote-trend-graph-context-menu', template: '<div />' },
}))
vi.mock('@/pages/dialogs/edit-dnote-trend-graph-dialog.vue', () => ({
    default: { name: 'edit-dnote-trend-graph-dialog', template: '<div />' },
}))
vi.mock('@/pages/dialogs/confirm-delete-dnote-trend-graph-dialog.vue', () => ({
    default: { name: 'confirm-delete-dnote-trend-graph-dialog', template: '<div />' },
}))

import DnoteTrendGraphView from '@/pages/views/dnote-trend-graph-view.vue'
import DnoteTrendGraphQuery from '@/pages/views/dnote-trend-graph-query'
import { ref } from 'vue'
import type DnoteAggregateTarget from '@/classes/dnote/dnote-aggregate-target'
import AggregateAverageLantanaMood from '@/classes/dnote/dnote-aggregate-target/aggregate-average-lantana-mood'
import AggregateCountKyou from '@/classes/dnote/dnote-aggregate-target/aggregate-count-kyou'
import { DnoteTrendAggregator } from '@/classes/dnote/dnote-trend-aggregator'
import { useDnoteTrendGraphView } from '@/classes/use-dnote-trend-graph-view'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { useDnoteView } from '@/classes/use-dnote-view'
import { useEditDnoteDialog } from '@/classes/use-edit-dnote-dialog'
import type { DnoteViewProps } from '@/pages/views/dnote-view-props'
import type { DnoteEmits } from '@/pages/views/dnote-emits'
import type { EditDnoteDialogProps } from '@/pages/dialogs/edit-dnote-dialog-props'
import type { EditDnoteDialogEmits } from '@/pages/dialogs/edit-dnote-dialog-emits'
import type { ComponentRef } from '@/classes/component-ref'

/** 日ごとの点が3つできる検索条件。点が1つだと v-sparkline を描かない */
function make_three_days_query(): FindKyouQuery {
    const query = new FindKyouQuery()
    query.calendar_start_time = new Date(2026, 0, 1, 0, 0, 0)
    query.calendar_end_time = new Date(2026, 0, 3, 23, 59, 59)
    return query
}

function mount_trend_graph_view() {
    const query = new DnoteTrendGraphQuery()
    query.id = 'trend-1'
    query.title = 'trend'
    return shallowMount(DnoteTrendGraphView, {
        props: { gkill_api: {}, application_config: {}, editable: false, modelValue: query } as never,
    })
}

describe('推移グラフは点が0個のとき v-sparkline を描かない', () => {
    it('集計前（点が空）は v-sparkline が無い', () => {
        const wrapper = mount_trend_graph_view()
        expect(wrapper.find('v-sparkline').exists(), '点が空なのに v-sparkline を描いている').toBe(false)
    })

    it('集計して点ができたら v-sparkline を描き、リセットで点が空に戻ると消える', async () => {
        const wrapper = mount_trend_graph_view()
        const exposed = wrapper.vm as unknown as {
            load_trend_graph: (ac: AbortController, kyous: Array<never>, query: FindKyouQuery, kyou_is_loaded: boolean) => Promise<void>
            reset: () => Promise<void>
        }
        await exposed.load_trend_graph(new AbortController(), [], make_three_days_query(), true)
        await wrapper.vm.$nextTick()
        expect(wrapper.find('v-sparkline').exists(), '点があるのに v-sparkline を描いていない').toBe(true)

        await exposed.reset()
        await wrapper.vm.$nextTick()
        expect(wrapper.find('v-sparkline').exists(), 'リセットで点が空になったのに v-sparkline が残っている').toBe(false)
    })
})

// v-sparkline のツールチップは svg に mousemove が届くと出て、mouseleave が届くと消える。
// 指で押したときは mouseleave が来ないので、画面のほかの場所を押したことを伝えないと出たまま残る
describe('推移グラフのツールチップは、ほかの場所を押すと消える', () => {
    async function mount_two_graphs() {
        const query = new DnoteTrendGraphQuery()
        query.title = 'trend'
        const wrappers = [0, 1].map(() => shallowMount(DnoteTrendGraphView, {
            attachTo: document.body,
            props: { gkill_api: {}, application_config: {}, editable: false, modelValue: query } as never,
            global: { stubs: { 'v-sparkline': { template: '<svg class="graph" />' } }, components: { 'v-sparkline': { template: '<svg />' } } },
        }))
        const graphs = []
        for (const wrapper of wrappers) {
            await (wrapper.vm as unknown as {
                load_trend_graph: (ac: AbortController, kyous: Array<never>, query: FindKyouQuery, kyou_is_loaded: boolean) => Promise<void>
            }).load_trend_graph(new AbortController(), [], make_three_days_query(), true)
            await wrapper.vm.$nextTick()
            const state = { is_shown: false }
            const svg = wrapper.find('svg').element
            svg.addEventListener('mousemove', () => { state.is_shown = true })
            svg.addEventListener('mouseleave', () => { state.is_shown = false })
            graphs.push({ wrapper, svg, state })
        }
        return graphs
    }

    // 本物のタップと同じ順。touchend が止められたら click は来ない
    function tap(target: Element): void {
        const touch = { clientX: 10, clientY: 10 }
        target.dispatchEvent(new Event('pointerdown', { bubbles: true }))
        target.dispatchEvent(Object.assign(new Event('touchstart', { bubbles: true, cancelable: true }), { touches: [touch] }))
        const touchend = Object.assign(new Event('touchend', { bubbles: true, cancelable: true }), { changedTouches: [touch] })
        target.dispatchEvent(touchend)
        if (!touchend.defaultPrevented) target.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    }

    it('グラフを押すと出て、別のグラフ・見出し・グラフの外を押すと消える', async () => {
        const [first, second] = await mount_two_graphs()
        for (const [name, elsewhere] of [
            ['別のグラフ', second.svg],
            ['同じグラフの見出し', first.wrapper.find('h2').element],
            ['グラフの外', document.body],
        ] as Array<[string, Element]>) {
            tap(first.svg)
            expect(first.state.is_shown, 'グラフを押したのに出ない').toBe(true)
            tap(elsewhere)
            expect(first.state.is_shown, `${name}を押しても残っている`).toBe(false)
        }
        first.wrapper.unmount()
        second.wrapper.unmount()
    })
})

// 記録の無い日を 0 として描くと、平均や最小値の折れ線が毎回 0 まで落ちる。件数・合計は 0 のまま描く
describe('推移グラフは、記録の無い期間を集計の種類に合わせて描く', () => {
    function values_of(aggregate_target: DnoteAggregateTarget, chart_type: 'line' | 'bar', values: Array<number | null>): Array<number> {
        const query = new DnoteTrendGraphQuery()
        query.aggregate_target = aggregate_target
        query.chart_type = chart_type
        const view = useDnoteTrendGraphView({
            props: { gkill_api: {}, application_config: {}, editable: false } as never,
            emits: vi.fn() as never,
            model_value: ref(query) as never,
        })
        view.trend_points.value = values.map((value, index) => ({
            bucket_key: `2026-01-0${index + 1}`, label: `1/${index + 1}`, value: value ?? 0, has_value: value !== null, value_string: '', match_kyous: [],
        }))
        return view.sparkline_values.value
    }

    it('平均の折れ線は、間の日を前後の値でつなぎ、両端の無い日を描かない', () => {
        expect(values_of(new AggregateAverageLantanaMood(), 'line', [null, 4, null, null, 10, null])).toEqual([4, 6, 8, 10])
    })
    it('平均の棒グラフは、間の日に棒を出さない', () => {
        expect(values_of(new AggregateAverageLantanaMood(), 'bar', [null, 4, null, 10])).toEqual([4, 0, 10])
    })
    it('件数は 0 のまま描く', () => {
        expect(values_of(new AggregateCountKyou(), 'line', [null, 4, null, 10, null])).toEqual([0, 4, 0, 10, 0])
    })
    it('値が1つも無ければ何も描かない', () => {
        expect(values_of(new AggregateAverageLantanaMood(), 'line', [null, null])).toEqual([])
    })
})

// v-sparkline は点が1つだと同じ点を複製して横線を引くので、同じ値が続いたように見える
describe('推移グラフは、点が1つだけなら文字で出す', () => {
    async function mount_with_points(chart_type: 'line' | 'bar', points: Array<{ value: number, count: number }>) {
        const query = new DnoteTrendGraphQuery()
        query.chart_type = chart_type
        query.aggregate_target = new AggregateCountKyou()
        const wrapper = shallowMount(DnoteTrendGraphView, {
            props: { gkill_api: {}, application_config: {}, editable: false, modelValue: query } as never,
        })
        const aggregate_trend = vi.spyOn(DnoteTrendAggregator.prototype, 'aggregate_trend').mockResolvedValue(points.map(({ value, count }, index) => ({
            bucket_key: `2026-01-0${index + 1}`, label: `1/${index + 1}`, value, has_value: count !== 0, value_string: '', match_kyous: new Array(count).fill({}),
        })))
        await (wrapper.vm as unknown as {
            load_trend_graph: (ac: AbortController, kyous: Array<never>, query: FindKyouQuery, kyou_is_loaded: boolean) => Promise<void>
        }).load_trend_graph(new AbortController(), [], new FindKyouQuery(), true)
        aggregate_trend.mockRestore()
        await wrapper.vm.$nextTick()
        return wrapper
    }

    it.each(['line', 'bar'] as const)('%s: 1点なら v-sparkline を描かず、日付と値を出す', async (chart_type) => {
        const wrapper = await mount_with_points(chart_type, [{ value: 3, count: 3 }])
        expect(wrapper.find('v-sparkline').exists()).toBe(false)
        expect(wrapper.find('.dnote_trend_graph_single_point').text()).toMatch(/^1\/1\(.+\): 3$/)
    })

    it('2点なら v-sparkline を描き、文字は出さない', async () => {
        const wrapper = await mount_with_points('line', [{ value: 3, count: 3 }, { value: 1, count: 1 }])
        expect(wrapper.find('v-sparkline').exists()).toBe(true)
        expect(wrapper.find('.dnote_trend_graph_single_point').exists()).toBe(false)
    })

    it('1点でも記録が無ければ、点の文字は出さない（「対象なし」だけになる）', async () => {
        const wrapper = await mount_with_points('line', [{ value: 0, count: 0 }])
        expect(wrapper.find('v-sparkline').exists()).toBe(false)
        expect(wrapper.find('.dnote_trend_graph_single_point').exists()).toBe(false)
        expect(wrapper.find('.text-grey').exists()).toBe(true)
    })
})

function make_dnote_view_props(editable: boolean): DnoteViewProps {
    return {
        gkill_api: {},
        application_config: { dnote_json_data: [] },
        query: new FindKyouQuery(),
        checked_kyous: [],
        app_content_height: 0,
        app_content_width: 0,
        editable: editable,
    } as unknown as DnoteViewProps
}

function make_table_ref() {
    return {
        reset: vi.fn(async () => { }),
        load_aggregated_value: vi.fn(async () => { }),
        load_aggregate_grouping_list: vi.fn(async () => { }),
        load_trend_graph: vi.fn(async () => { }),
        load_correlation: vi.fn(async () => { }),
    }
}

function setup_dnote_view(editable: boolean) {
    const view = useDnoteView({ props: make_dnote_view_props(editable), emits: vi.fn() as unknown as DnoteEmits })
    const table = make_table_ref()
    view.set_item_table_ref(0, table as unknown as ComponentRef)
    view.set_list_table_ref(0, table as unknown as ComponentRef)
    view.set_trend_table_ref(0, table as unknown as ComponentRef)
    view.set_correlation_table_ref(0, table as unknown as ComponentRef)
    return { view, table }
}

describe('Dnote の編集画面（editable）は集計しない', () => {
    it('editable なら読み込み中の幕を出さず、reload しても集計を呼ばない', async () => {
        const { view, table } = setup_dnote_view(true)
        expect(view.is_loading.value).toBe(false)

        await view.reload([], new FindKyouQuery())

        expect(view.is_loading.value).toBe(false)
        expect(table.load_aggregated_value).not.toHaveBeenCalled()
        expect(table.load_aggregate_grouping_list).not.toHaveBeenCalled()
        expect(table.load_trend_graph).not.toHaveBeenCalled()
        expect(table.load_correlation).not.toHaveBeenCalled()
    })

    it('editable でなければ従来どおり集計する（上のテストが意味のある検査であることを示す比較用）', async () => {
        const { view, table } = setup_dnote_view(false)
        expect(view.is_loading.value).toBe(true)

        await view.reload([], new FindKyouQuery())

        expect(view.is_loading.value).toBe(false)
        expect(table.load_aggregated_value).toHaveBeenCalledTimes(1)
        expect(table.load_aggregate_grouping_list).toHaveBeenCalledTimes(1)
        expect(table.load_trend_graph).toHaveBeenCalledTimes(1)
        expect(table.load_correlation).toHaveBeenCalledTimes(1)
    })

    it('編集ダイアログの show() はダイアログを開くだけで、DnoteView を引数に取らない（集計を呼ぶ経路が無い）', async () => {
        const dialog = useEditDnoteDialog({
            props: {} as EditDnoteDialogProps,
            emits: vi.fn() as unknown as EditDnoteDialogEmits,
        })
        await dialog.show()
        expect(dialog.is_show_dialog.value).toBe(true)
    })
})
