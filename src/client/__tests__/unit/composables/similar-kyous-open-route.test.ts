/**
 * 「類似検索」を、ライフログビューの中では列で開き（上へ渡す）、ほかの画面ではその場のダイアログで開くことの検証。
 * どの画面から開いたかは provide / inject で判定するので、単独で呼び出すと確かめられない。コンポーネントの中で動かす。
 */
import { afterEach, describe, expect, test, vi } from 'vitest'
import '@/classes/api/gkill-api'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import { provide_similar_kyous_column } from '@/classes/similar-kyous-column'
import { useKyouListViewDialog } from '@/classes/use-kyou-list-view-dialog'
import { useRykvDialogHostItem } from '@/classes/use-rykv-dialog-host-item'
import { usePlayingTimeIsView } from '@/classes/use-playing-time-is-view'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { Kyou } from '@/classes/datas/kyou'

// jsdom に無い。一覧のダイアログが大きさを測るのに使う
vi.stubGlobal('ResizeObserver', class { observe() { } unobserve() { } disconnect() { } })

const wrappers = new Array<VueWrapper>()
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()) })

/** setup を、ライフログビューの中（またはそれ以外の画面の中）で動かす */
function run_in_screen<T>(is_rykv: boolean, setup: () => T): T {
    let result: T | undefined
    const child = defineComponent({ setup() { result = setup(); return () => null } })
    wrappers.push(mount(defineComponent({
        setup() {
            if (is_rykv) {
                provide_similar_kyous_column()
            }
            return () => h(child)
        },
    })))
    return result!
}

function make_kyou(): Kyou {
    const kyou = new Kyou()
    kyou.id = 'kyou-a'
    return kyou
}

const gkill_api = { generate_uuid: () => 'uuid', get_kyous: () => new Promise(() => { }), delete_updated_gkill_caches: () => Promise.resolve() }

describe.each([[true], [false]])('ライフログビューの中: %s', (is_rykv) => {
    test('一覧のダイアログ（集計の一覧など）', () => {
        const emits = vi.fn()
        const dialog = run_in_screen(is_rykv, () => useKyouListViewDialog({
            props: { application_config: new ApplicationConfig(), gkill_api: gkill_api, highlight_targets: [], list_height: 400, host_rykv_dialogs: true } as never,
            emits: emits as never, model_value: ref([]),
        }))
        dialog.crudRelayHandlers.requested_open_rykv_dialog('similar_kyous', make_kyou())
        expect(emits.mock.calls.filter(call => call[0] === 'requested_open_rykv_dialog')).toHaveLength(is_rykv ? 1 : 0)
        expect(dialog.opened_dialogs.value.map(opened => opened.kind)).toEqual(is_rykv ? [] : ['similar_kyous'])
    })

    test('実行中の一覧（打刻メモ帳の中を含む）', () => {
        const emits = vi.fn()
        const view = run_in_screen(is_rykv, () => usePlayingTimeIsView({
            props: { application_config: new ApplicationConfig(), gkill_api: gkill_api, app_content_height: 800, app_content_width: 800 } as never,
            emits: emits as never,
        }))
        view.open_rykv_dialog('similar_kyous', make_kyou())
        expect(emits.mock.calls.filter(call => call[0] === 'requested_open_rykv_dialog')).toHaveLength(is_rykv ? 1 : 0)
        expect(view.opened_dialogs.value.map(opened => opened.kind)).toEqual(is_rykv ? [] : ['similar_kyous'])
    })

    test('記録のダイアログは、列で開くときだけ先に閉じる', () => {
        const emits = vi.fn()
        const item = run_in_screen(is_rykv, () => useRykvDialogHostItem({
            props: { item: { id: 'dialog', kind: 'kyou', kyou: make_kyou(), payload: null } } as never, emits: emits as never,
        }))
        const hide = vi.fn()
        item.dialog.value = { hide: hide } as never
        item.dialog_events.requested_open_rykv_dialog('similar_kyous', make_kyou())
        expect(emits.mock.calls.filter(call => call[0] === 'requested_open_rykv_dialog')).toHaveLength(1)
        expect(hide).toHaveBeenCalledTimes(is_rykv ? 1 : 0)
    })
})
