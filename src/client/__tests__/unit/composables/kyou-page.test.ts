/**
 * 記録1件のページ（useKyouPage。`/kyou?kyou_id=…`）のテスト。
 *
 * 通知を押したときに開く画面。記録の取得と、画面の中で記録が変わったときの取り直し、
 * 「類似検索」のダイアログの開閉を見る。
 */
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

vi.mock('vuetify', () => ({
    useTheme: () => ({ global: { name: { value: 'gkill_theme' } } }),
}))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))
vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/router', () => ({ default: { replace: vi.fn(), push: vi.fn() } }))
vi.mock('@/classes/use-dialog-history-stack', () => ({
    reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))
const struct_sync = vi.hoisted(() => ({ check_tag_update: vi.fn(), check_mi_board_update: vi.fn(), resync_structs: vi.fn() }))
vi.mock('@/classes/use-config-struct-sync', () => ({ useConfigStructSync: () => struct_sync }))

import { createApp, defineComponent, h, toRaw, type App } from 'vue'
import { GkillAPI } from '@/classes/api/gkill-api'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { Kyou } from '@/classes/datas/kyou'
import { reset_feed_items, useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import { useKyouPage } from '@/classes/use-kyou-page'
import { flushAsync } from '../../helpers/rykv-mi-harness'

const get_kyou = vi.fn()
let load_all: ReturnType<typeof vi.fn>
let mounted_app: App | null = null

function make_kyou(id: string): Kyou {
    const kyou = new Kyou()
    kyou.id = id
    kyou.data_type = 'kmemo'
    return kyou
}

async function open_page(search = '?kyou_id=kyou-1') {
    window.history.replaceState(null, '', `/kyou${search}`)
    mounted_app?.unmount()
    let page: ReturnType<typeof useKyouPage> | null = null
    mounted_app = createApp(defineComponent({
        setup() {
            page = useKyouPage()
            return () => h('div')
        },
    }))
    mounted_app.mount(document.createElement('div'))
    await flushAsync()
    return page!
}

beforeEach(() => {
    get_kyou.mockReset()
    let uuid_count = 0
    vi.spyOn(GkillAPI, 'get_instance').mockReturnValue({
        get_application_config: vi.fn(async () => ({ application_config: new ApplicationConfig(), messages: [], errors: [] })),
        set_use_dark_theme: vi.fn(),
        set_saved_application_config: vi.fn(),
        generate_uuid: () => `dialog-${++uuid_count}`,
        get_kyou: get_kyou,
    } as unknown as GkillAPI)
    load_all = vi.spyOn(Kyou.prototype, 'load_all').mockResolvedValue([]) as unknown as ReturnType<typeof vi.fn>
    struct_sync.check_tag_update.mockClear()
    struct_sync.check_mi_board_update.mockClear()
    reset_feed_items()
})

afterEach(() => {
    mounted_app?.unmount()
    mounted_app = null
    vi.restoreAllMocks()
    window.history.replaceState(null, '', '/')
})

describe('記録の取得', () => {
    test('URL の kyou_id の最新バージョンを、中身とタグまで読んで出す', async () => {
        const latest = make_kyou('kyou-1')
        get_kyou.mockResolvedValue({ kyou_histories: [latest, make_kyou('kyou-1')], messages: [], errors: [] })

        const page = await open_page()

        expect(get_kyou).toHaveBeenCalledTimes(1)
        expect(get_kyou.mock.calls[0][0].id).toBe('kyou-1')
        expect(toRaw(page.kyou.value)).toBe(latest)
        expect(load_all).toHaveBeenCalledTimes(1)
        expect(page.is_loading.value).toBe(false)
    })

    test('kyou_id が無ければ取りに行かない', async () => {
        await open_page('')
        expect(get_kyou).not.toHaveBeenCalled()
    })

    test('見つからない・サーバが断ったときは、空のまま出し、断った理由は知らせる', async () => {
        get_kyou.mockResolvedValue({ kyou_histories: [], messages: [], errors: [] })
        const page = await open_page()
        expect(page.kyou.value.id).toBe('')

        get_kyou.mockResolvedValue({ kyou_histories: null, messages: [], errors: [{ error_code: 'ERR_TEST', error_message: '断った' }] })
        const failed_page = await open_page()
        expect(failed_page.kyou.value.id).toBe('')
        expect(useGkillMessageFeed().feed_items.value.map(item => item.code)).toEqual(['ERR_TEST'])
        expect(load_all).not.toHaveBeenCalled()
    })
})

describe('ダイアログと取り直し', () => {
    async function open_loaded_page() {
        get_kyou.mockImplementation(async () => ({ kyou_histories: [make_kyou('kyou-1')], messages: [], errors: [] }))
        const page = await open_page()
        get_kyou.mockClear()
        return page
    }

    test('出している記録が変わったら取り直す。ほかの記録の変更では取り直さない', async () => {
        const page = await open_loaded_page()
        const handlers = page.dialogHostHandlers
        const before = toRaw(page.kyou.value)

        handlers.updated_kyou(make_kyou('kyou-other'))
        handlers.requested_reload_kyou(make_kyou('kyou-other'))
        handlers.deleted_kyou(make_kyou('kyou-other'))
        await flushAsync()
        expect(get_kyou).not.toHaveBeenCalled()

        for (const notify of [handlers.updated_kyou, handlers.requested_reload_kyou, handlers.deleted_kyou]) {
            get_kyou.mockClear()
            notify(make_kyou('kyou-1'))
            await flushAsync()
            expect(get_kyou).toHaveBeenCalledTimes(1)
        }
        expect(toRaw(page.kyou.value)).not.toBe(before)
        // タスクのボードが増えたかもしれないので、更新のときはボードの一覧も確かめる
        expect(struct_sync.check_mi_board_update).toHaveBeenCalledTimes(2)
    })

    test('この画面が開くのは「類似検索」だけ。渡した記録はコピーして持ち、閉じたものだけを消す', async () => {
        const page = await open_loaded_page()
        const target = make_kyou('kyou-2')

        page.open_rykv_dialog('kyou', target)
        expect(page.opened_dialogs.value).toEqual([])

        page.open_rykv_dialog('similar_kyous', target)
        page.open_rykv_dialog('similar_kyous', make_kyou('kyou-3'))
        expect(page.opened_dialogs.value.map(dialog => [dialog.id, dialog.kind, dialog.kyou.id])).toEqual([
            ['dialog-1', 'similar_kyous', 'kyou-2'],
            ['dialog-2', 'similar_kyous', 'kyou-3'],
        ])
        expect(toRaw(page.opened_dialogs.value[0].kyou)).not.toBe(target)

        page.dialogHostHandlers.closed('dialog-1')
        expect(page.opened_dialogs.value.map(dialog => dialog.id)).toEqual(['dialog-2'])
    })
})
