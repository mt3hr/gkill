/**
 * 共有ページ（useSharedPage）が、共有リンクの内容を取って画面へ渡すところのテスト。
 *
 * 取った記録は、通信しない API（GkillAPIForSharedKyou）へ入れて、以後の画面はそこから読む。
 * 入れ忘れたデータがあると、その種類だけエラーも出ずに空で見える。
 */
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))

vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/classes/use-dialog-history-stack', () => ({
    reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))

import { createApp, defineComponent, h, toRaw, type App } from 'vue'
import { GkillAPI, GkillAPIForSharedKyou } from '@/classes/api/gkill-api'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { GetSharedKyousResponse } from '@/classes/api/req_res/get-shared-kyous-response'
import { reset_feed_items, useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import { useSharedPage } from '@/classes/use-shared-page'
import { flushAsync } from '../../helpers/rykv-mi-harness'

/** 応答のうち、記録と付随データが入っているフィールド（題名・画面の種類・通知とエラーを除いた全部） */
const data_keys = Object.keys(new GetSharedKyousResponse())
    .filter(key => !['title', 'view_type', 'messages', 'errors'].includes(key)) as Array<keyof GetSharedKyousResponse>

const get_shared_kyous = vi.fn()
let mounted_app: App | null = null
let original_api: GkillAPI

async function open_page() {
    let page: ReturnType<typeof useSharedPage> | null = null
    mounted_app = createApp(defineComponent({
        setup() {
            page = useSharedPage()
            return () => h('div')
        },
    }))
    mounted_app.mount(document.createElement('div'))
    expect(page!.is_loading.value).toBe(true)
    await flushAsync()
    return page!
}

function feed_codes(): Array<string> {
    return useGkillMessageFeed().feed_items.value.map(item => item.code)
}

beforeEach(() => {
    route.query = { share_id: 'share-1' }
    original_api = GkillAPI.get_gkill_api()
    get_shared_kyous.mockReset()
    vi.spyOn(GkillAPI, 'get_instance').mockReturnValue({ get_shared_kyous } as unknown as GkillAPI)
    reset_feed_items()
})

afterEach(() => {
    mounted_app?.unmount()
    mounted_app = null
    vi.restoreAllMocks()
    GkillAPI.set_gkill_api(original_api)
})

describe('useSharedPage', () => {
    test('URL の共有 ID で取り、応答の記録と付随データを全部、通信しない API へ渡す', async () => {
        const response = new GetSharedKyousResponse()
        response.title = '共有の題名'
        response.view_type = 'mi'
        // どのフィールドがどこへ入ったかを見分けられるように、フィールド名を入れておく
        for (const key of data_keys) {
            Object.assign(response, { [key]: [{ id: key }] })
        }
        get_shared_kyous.mockResolvedValue(response)

        const page = await open_page()

        expect(get_shared_kyous).toHaveBeenCalledTimes(1)
        expect(get_shared_kyous.mock.calls[0][0].shared_id).toBe('share-1')
        const shared_api = GkillAPIForSharedKyou.get_instance_for_share_kyou()
        expect(data_keys.length).toBeGreaterThan(0)
        for (const key of data_keys) {
            expect((shared_api as unknown as Record<string, unknown>)[key], `${key} を渡していない`).toEqual([{ id: key }])
        }
        // 以後の画面は、サーバへ聞きに行く API ではなくこちらを使う
        expect(GkillAPI.get_gkill_api()).toBe(shared_api)
        expect(toRaw(page.gkill_api_for_share.value)).toBe(shared_api)
        expect(shared_api.get_shared_id_from_cookie()).toBe('share-1')

        expect(page.view_type.value).toBe('mi')
        expect(page.share_title.value).toBe('共有の題名')
        expect(page.application_config.value?.for_share_kyou).toBe(true)
        expect(page.is_loading.value).toBe(false)
        expect(feed_codes()).toEqual([])
    })

    test('取り消した・存在しない共有 ID なら、理由を出して読み込み中の表示を消す。記録の画面は出さない', async () => {
        get_shared_kyous.mockResolvedValue({ errors: [{ error_code: 'ERR_TEST', error_message: '見つからない' }], messages: [] })

        const page = await open_page()

        expect(feed_codes()).toEqual(['ERR_TEST'])
        expect(page.is_loading.value).toBe(false)
        expect(page.view_type.value).toBeNull()
        expect(page.gkill_api_for_share.value).toBeNull()
        expect(GkillAPI.get_gkill_api()).toBe(original_api)
    })

    test('通信に失敗したときも、エラーを出して読み込み中の表示を消す', async () => {
        const console_error = vi.spyOn(console, 'error').mockImplementation(() => { })
        get_shared_kyous.mockRejectedValue(new Error('通信の失敗（テスト用）'))

        const page = await open_page()

        expect(feed_codes()).toEqual([GkillErrorCodes.failed_shared_kyous])
        expect(page.is_loading.value).toBe(false)
        expect(page.view_type.value).toBeNull()
        expect(console_error).toHaveBeenCalled()
    })
})
