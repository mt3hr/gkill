/**
 * ブックマークの説明・タスクの題名は、高さが固定の一覧の行でだけ省略する。
 * 詳細・ダイアログ・共有ページ（高さ 'unset' など）で省略のクラスが付くと、全文を読む手段が無くなる。
 */
import { describe, it, expect, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import '@/classes/api/gkill-api'
import { is_fixed_height, is_row_height } from '@/classes/kyou-row-height'

vi.mock('@/pages/views/ur-log-context-menu.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/pages/views/mi-context-menu.vue', () => ({ default: { template: '<div />' } }))

import URLogView from '@/pages/views/ur-log-view.vue'
import MiKyouView from '@/pages/views/mi-kyou-view.vue'

const stubs = {
    'v-card': { template: '<div><slot /></div>' },
    'v-card-title': { template: '<div><slot /></div>' },
    'v-checkbox': true,
}

function props_of(height: number | string): Record<string, unknown> {
    return {
        kyou: {
            id: 'kyou-1',
            clone() { return this },
            typed_urlog: { url: 'https://example.com', title: 't', description: '長い説明', favicon_image: '', thumbnail_image: '' },
            typed_mi: { id: 'kyou-1', title: '長い題名', board_name: 'Inbox', is_checked: false },
        },
        gkill_api: {}, application_config: {}, highlight_targets: [],
        height, width: 400, enable_context_menu: false, enable_dialog: false,
    }
}

describe('全文表示と一覧の行の省略', () => {
    it.each([
        [91, true], [180, true], ['100%', true],
        ['unset', false], ['auto', false], ['fit-content', false],
    ])('高さ %s は固定=%s', (height, expected) => {
        expect(is_fixed_height(height)).toBe(expected)
    })

    it('rykv の行は、参照先を詰めて出す行（is_row_height）には入らない', () => {
        expect(is_row_height(180)).toBe(false)
    })

    it.each([[180, true], ['unset', false]])('ブックマークの説明: 高さ %s のとき省略=%s', (height, expected) => {
        const wrapper = mount(URLogView as never, { props: props_of(height) as never, global: { stubs } })
        const description = wrapper.find('.urlog_description')
        expect(description.text()).toBe('長い説明')
        expect(description.classes('urlog_description_in_list')).toBe(expected)
        wrapper.unmount()
    })

    it.each([[91, true], ['unset', false]])('タスクの題名: 高さ %s のとき省略=%s', (height, expected) => {
        const wrapper = mount(MiKyouView as never, { props: props_of(height) as never, global: { stubs } })
        const title = wrapper.find('.mi_title')
        expect(title.text()).toBe('長い題名')
        expect(title.classes('mi_title_in_list')).toBe(expected)
        wrapper.unmount()
    })
})
