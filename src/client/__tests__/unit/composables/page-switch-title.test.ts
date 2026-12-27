/**
 * 上のバーの題名から画面を切り替えるメニュー（page-switch-title.vue）と、その一覧（gkill-page-list.ts）のテスト。
 */
import { afterEach, describe, expect, test, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { nextTick } from 'vue'

vi.mock('@/i18n', async () => {
    const { ref } = await import('vue')
    const locale = ref('ja')
    return { i18n: { global: { t: (key: string) => `${locale.value}:${key}`, locale: locale } } }
})

import { i18n } from '@/i18n'
import router from '@/router'
import { gkill_page_list, rudbeckia_page_list } from '@/classes/gkill-page-list'
import PageSwitchTitle from '@/pages/views/page-switch-title.vue'

const locale = i18n.global.locale as unknown as { value: string }

// メニューは開いた状態にし、行と文字の入れ子だけを残す
const stubs = {
    'v-menu': { name: 'v-menu', props: ['modelValue'], emits: ['update:modelValue'], template: '<div><slot name="activator" :props="{ \'aria-haspopup\': \'menu\' }" /><slot /></div>' },
    'v-tooltip': { props: ['text', 'disabled'], template: '<div class="tooltip" :data-text="text" :data-disabled="String(disabled)"><slot name="activator" :props="{}" /></div>' },
    'v-list': { template: '<ul><slot /></ul>' },
    'v-list-item': { template: '<li><slot /></li>' },
    'v-list-item-title': { template: '<span><slot /></span>' },
    'v-icon': { template: '<i />' },
}

afterEach(() => {
    locale.value = 'ja'
})

describe('画面の一覧', () => {
    test('どの行き先にも画面がある', () => {
        const paths = router.getRoutes().map(route => route.path)
        expect(gkill_page_list.value.length).toBeGreaterThan(0)
        for (const page of gkill_page_list.value) {
            expect(paths, `${page.page_name} の画面が無い`).toContain(`/${page.page_name}`)
        }
    })

    test('ポートの中で開けるのは、専用の追加ダイアログを持たない4画面だけ', () => {
        expect(rudbeckia_page_list.value.map(page => page.page_name)).toEqual(['rykv', 'mi', 'playing', 'dashboard'])
    })
})

describe('PageSwitchTitle', () => {
    test('題名を出し、行のどこを押しても、その画面への切り替えを頼む', async () => {
        const wrapper = mount(PageSwitchTitle, { props: { title: '画面の題名' }, global: { stubs } })
        expect(wrapper.find('button').text()).toBe('画面の題名')
        expect(wrapper.find('button').attributes('aria-haspopup'), '題名のボタンがメニューを開く場所になっていない').toBe('menu')

        const rows = wrapper.findAll('li')
        expect(rows).toHaveLength(gkill_page_list.value.length)
        for (const row of rows) {
            await row.trigger('click')
        }
        expect(wrapper.emitted('requested_navigate_page')).toEqual(gkill_page_list.value.map(page => [page.page_name]))
    })

    test('メニューを開いている間は、題名の説明を出さない（先頭の項目に重なるため）', async () => {
        const wrapper = mount(PageSwitchTitle, { props: { title: '画面の題名' }, global: { stubs } })
        const tooltip = wrapper.find('.tooltip')
        expect(tooltip.attributes('data-disabled')).toBe('false')

        wrapper.findComponent({ name: 'v-menu' }).vm.$emit('update:modelValue', true)
        await nextTick()
        expect(tooltip.attributes('data-disabled'), 'メニューを開いても説明が出る').toBe('true')

        wrapper.findComponent({ name: 'v-menu' }).vm.$emit('update:modelValue', false)
        await nextTick()
        expect(tooltip.attributes('data-disabled'), '閉じたのに説明が出ない').toBe('false')
    })

    test('言語を変えると、メニューの文字も変わる', async () => {
        const wrapper = mount(PageSwitchTitle, { props: { title: '画面の題名' }, global: { stubs } })
        expect(wrapper.find('li').text()).toBe('ja:RYKV_APP_NAME')
        locale.value = 'en'
        await nextTick()
        expect(wrapper.find('li').text()).toBe('en:RYKV_APP_NAME')
        expect(wrapper.find('.tooltip').attributes('data-text')).toBe('en:SWITCH_PAGE_TITLE')
    })
})
