/**
 * 集計リストの行から開いた記録の一覧（use-dnote-list-view.ts）と、編集画面の右クリック。
 *
 * 以前は一覧のダイアログが行（aggregated-list-item.vue）の中にあり、ダッシュボードで一覧から記録を編集して保存すると、
 * 集計し直しで行が作り直されて、開いていた一覧も閉じていた。
 */
import { describe, expect, it, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { makeKyouWithNlog } from '../../helpers/factory'

vi.mock('@/classes/dnote/kyou-loader', () => ({
    default: vi.fn(async (_abort: unknown, kyous: unknown[]) => kyous),
}))
vi.mock('@/pages/views/aggregated-list-item.vue', () => ({
    default: { name: 'aggregated-list-item', props: ['aggregated_item'], emits: ['requested_open_kyou_list'], template: '<div class="row" />' },
}))
vi.mock('@/pages/dialogs/kyou-list-view-dialog.vue', () => ({
    default: { name: 'kyou-list-view-dialog', props: ['modelValue'], emits: ['closed'], methods: { show() { } }, template: '<div class="list_dialog" />' },
}))
vi.mock('@/pages/dialogs/edit-dnote-list-dialog.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/pages/dialogs/confirm-delete-dnote-list-query-dialog.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/pages/views/dnote-list-query-context-menu.vue', () => ({ default: { template: '<div />', methods: { show() { } } } }))

import DnoteListView from '@/pages/views/dnote-list-view.vue'
import { useDnoteListView } from '@/classes/use-dnote-list-view'
import DataTypePrefixPredicate from '@/classes/dnote/dnote-predicate/data-type-prefix-predicate'
import AggregateSumNlogAmount from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-nlog-amount'
import NlogShopNameGetter from '@/classes/dnote/dnote-key-getter/nlog-shop-name-getter'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { Kyou } from '@/classes/datas/kyou'
import type DnoteListQuery from '@/pages/views/dnote-list-query'
import type DnoteListViewProps from '@/pages/views/dnote-list-view-props'
import type DnoteListViewEmits from '@/pages/views/dnote-list-view-emits'

function nlog(id: string, shop: string): Kyou {
    const source = Object.assign(makeKyouWithNlog(shop, '品', -100), { id })
    return Object.assign(source, { clone: () => ({ ...source }) }) as unknown as Kyou
}

function make_query(): DnoteListQuery {
    return {
        id: 'list-1', title: '店別', prefix: '', suffix: '',
        predicate: new DataTypePrefixPredicate('nlog'), key_getter: new NlogShopNameGetter(),
        aggregate_target: new AggregateSumNlogAmount(), sort_target: 'value', sort_order: 'desc',
    } as unknown as DnoteListQuery
}

function setup(editable = false) {
    const view = useDnoteListView({
        props: { editable } as unknown as DnoteListViewProps,
        emits: vi.fn() as unknown as DnoteListViewEmits,
        model_value: ref(make_query()) as never,
    })
    const list_dialog = { show: vi.fn() }
    view.kyou_list_view_dialog.value = list_dialog
    const aggregate = (kyous: Array<Kyou>) => view.load_aggregate_grouping_list(new AbortController(), kyous, {} as FindKyouQuery, true)
    const row = (title: string) => view.aggregated_items.value.find(item => item.title === title)!
    const opened_ids = () => view.opened_kyous.value.map(kyou => kyou.id)
    return { view, list_dialog, aggregate, row, opened_ids }
}

describe('集計リストの行から開いた一覧', () => {
    it('開いた行の記録を出し、集計し直すと同じキーの行の記録に入れ替わる', async () => {
        const { view, list_dialog, aggregate, row, opened_ids } = setup()
        await aggregate([nlog('a1', '店A'), nlog('b1', '店B')])
        view.open_kyou_list(row('店A'))
        expect(list_dialog.show).toHaveBeenCalledTimes(1)
        expect(opened_ids()).toEqual(['a1'])

        await view.reset()
        expect(view.aggregated_items.value).toEqual([])
        expect(opened_ids(), '集計し直している間に一覧の中身が消えた').toEqual(['a1'])

        await aggregate([nlog('a1', '店A'), nlog('a2', '店A'), nlog('b1', '店B')])
        expect(opened_ids()).toEqual(['a1', 'a2'])
    })

    it('同じキーの行が無くなったら0件になる', async () => {
        const { view, aggregate, row, opened_ids } = setup()
        await aggregate([nlog('a1', '店A')])
        view.open_kyou_list(row('店A'))
        await aggregate([nlog('a1', '店B')])
        expect(opened_ids()).toEqual([])
    })

    it('キーが空文字の行（店名の無い支出）でも入れ替わる', async () => {
        const { view, aggregate, opened_ids } = setup()
        view.open_kyou_list({ title: '', value: '', match_kyous: [nlog('x0', '')] })
        view.aggregated_items.value = []
        await aggregate([nlog('x1', '')])
        expect(opened_ids()).toEqual(view.aggregated_items.value.find(item => item.title === '')?.match_kyous.map(kyou => kyou.id) ?? [])
    })

    it('閉じた後に集計し直しても、一覧の中身を作らない', async () => {
        const { view, aggregate, row, opened_ids } = setup()
        await aggregate([nlog('a1', '店A')])
        view.open_kyou_list(row('店A'))
        view.kyouListViewDialogHandlers.closed()
        await aggregate([nlog('a1', '店A')])
        expect(opened_ids()).toEqual([])
    })

    it('一覧のダイアログは行の外にあり、行が全部消えても作り直されない', async () => {
        const wrapper = mount(DnoteListView, {
            props: { gkill_api: {}, application_config: {}, editable: false, modelValue: make_query() } as never,
            global: {
                stubs: {
                    'v-virtual-scroll': { props: ['items'], template: '<div><template v-for="item in items"><slot :item="item" /></template></div>' },
                    'v-col': true, 'v-card': true, 'v-row': true, 'v-spacer': true,
                },
            },
        })
        const exposed = wrapper.vm as unknown as ReturnType<typeof useDnoteListView>
        await exposed.load_aggregate_grouping_list(new AbortController(), [nlog('a1', '店A')], {} as FindKyouQuery, true)
        await nextTick()
        const row = wrapper.findComponent({ name: 'aggregated-list-item' })
        row.vm.$emit('requested_open_kyou_list', row.props('aggregated_item'))
        await nextTick()
        const dialog_element = wrapper.find('.list_dialog').element

        await exposed.reset()
        await nextTick()
        expect(wrapper.find('.row').exists()).toBe(false)
        expect(wrapper.find('.list_dialog').element, '一覧のダイアログが行と一緒に作り直された').toBe(dialog_element)
        expect((wrapper.findComponent({ name: 'kyou-list-view-dialog' }).props('modelValue') as Array<Kyou>).map(kyou => kyou.id)).toEqual(['a1'])
    })
})

describe('集計リストの題名の右クリック', () => {
    async function right_click_title(editable: boolean) {
        const wrapper = mount(DnoteListView, {
            props: { gkill_api: {}, application_config: {}, editable, modelValue: make_query() } as never,
            global: { stubs: { 'v-virtual-scroll': true, 'v-col': true, 'v-card': true, 'v-row': true, 'v-spacer': true } },
        })
        const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true })
        wrapper.find('h2').element.dispatchEvent(event)
        await nextTick()
        return event.defaultPrevented
    }

    it('編集画面では gkill のメニューを出すので、ブラウザのメニューを止める', async () => {
        expect(await right_click_title(true)).toBe(true)
    })

    it('閲覧画面ではブラウザのメニューを止めない', async () => {
        expect(await right_click_title(false)).toBe(false)
    })
})
