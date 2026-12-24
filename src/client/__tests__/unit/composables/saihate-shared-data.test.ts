/**
 * 最果て（useSaihatePage）が、端末の共有から送られてきた内容を受け取る処理のテスト。
 *
 * Service Worker は、共有の入口へのページ遷移を保存せずに `/saihate?share_result=confirm` へ送る。
 * 共有シートからの遷移と、ほかのサイトのフォームからの遷移を見分けられないためで、
 * 利用者が「保存」を押す前に保存すると、ほかのサイトが記録を足せてしまう（ADR-0724）。
 */
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

vi.mock('vuetify', () => ({
    useTheme: () => ({ global: { name: { value: 'gkill_theme' } } }),
}))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))
vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/router', () => ({ default: { replace: vi.fn().mockResolvedValue(undefined), push: vi.fn() } }))
vi.mock('@/classes/use-dialog-history-stack', () => ({
    reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))
vi.mock('@/classes/use-scoped-enter-for-kftl', () => ({ useScopedEnterForKFTL: vi.fn() }))

import { createApp, defineComponent, h, type App } from 'vue'
import { GkillAPI } from '@/classes/api/gkill-api'
import router from '@/router'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { reset_feed_items, useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import { useSaihatePage } from '@/classes/use-saihate-page'
import {
    read_share_ledger,
    read_share_pending,
    SHARE_FORCE_SAVE_FORM_KEY,
    write_share_ledger,
    write_share_pending,
    type ShareLedgerEntry,
} from '@/classes/share-target-dedup'

const entry: ShareLedgerEntry = {
    id: 'share-1',
    saved_at: new Date(2024, 0, 1, 9, 0, 0).getTime(),
    payload: { title: '題名', text: '共有した本文', url: '' },
}
const other_entry: ShareLedgerEntry = { ...entry, id: 'share-2', payload: { title: '', text: '別の共有', url: '' } }

const fetch_mock = vi.fn()
let mounted_app: App | null = null

/** Cache Storage の代わり。put した本文を match で返すだけ */
function make_fake_caches() {
    const stored = new Map<string, string>()
    const cache = {
        match: async (key: string) => stored.has(key) ? new Response(stored.get(key)) : undefined,
        put: async (key: string, response: Response) => { stored.set(key, await response.text()) },
    }
    return { open: async () => cache }
}

async function open_saihate(search: string) {
    window.history.replaceState(null, '', `/saihate${search}`)
    const confirm_show = vi.fn()
    const kftl_show = vi.fn()
    let page: ReturnType<typeof useSaihatePage> | null = null
    mounted_app = createApp(defineComponent({
        setup() {
            page = useSaihatePage()
            page.confirm_save_duplicated_shared_data_dialog.value = { show: confirm_show }
            page.kftl_dialog.value = { show: kftl_show }
            return () => h('div')
        },
    }))
    mounted_app.mount(document.createElement('div'))
    // 0ミリ秒の待ちだけを進める。画面を閉じるまでの待ち（2.5秒）は進めない
    await vi.advanceTimersByTimeAsync(10)
    return { page: page!, confirm_show, kftl_show }
}

function feed_codes(): Array<string> {
    return useGkillMessageFeed().feed_items.value.map(item => item.code)
}

beforeEach(() => {
    vi.useFakeTimers()
    vi.stubGlobal('caches', make_fake_caches())
    vi.stubGlobal('fetch', fetch_mock)
    fetch_mock.mockReset()
    fetch_mock.mockResolvedValue({ ok: true, json: async () => ({ is_saved: true }) })
    vi.spyOn(window, 'close').mockImplementation(() => { })
    vi.spyOn(GkillAPI, 'get_instance').mockReturnValue({
        get_application_config: vi.fn().mockImplementation(async () => ({ application_config: new ApplicationConfig(), messages: [], errors: [] })),
        set_use_dark_theme: vi.fn(),
        set_saved_application_config: vi.fn(),
    } as unknown as GkillAPI)
    vi.mocked(router.replace).mockClear()
    reset_feed_items()
})

afterEach(() => {
    mounted_app?.unmount()
    mounted_app = null
    vi.useRealTimers()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    window.history.replaceState(null, '', '/')
})

describe('保存の確認を待っている共有（share_result=confirm）', () => {
    const search = '?share_result=confirm&share_entry_id=share-1'

    test('確認を出すだけで、「保存」を押すまで何も保存しない。URL の印は先に消す', async () => {
        await write_share_pending([entry, other_entry])
        const { page, confirm_show } = await open_saihate(search)

        expect(confirm_show).toHaveBeenCalledTimes(1)
        expect(page.duplicated_shared_entry.value).toEqual(entry)
        expect(page.is_shared_entry_pending.value).toBe(true)
        // 残すと、アプリの履歴から開き直したときにもう一度処理される
        expect(router.replace).toHaveBeenCalledWith('/saihate')

        await vi.advanceTimersByTimeAsync(60 * 1000)
        expect(fetch_mock, '押す前に保存を送っている').not.toHaveBeenCalled()
        expect(await read_share_pending()).toHaveLength(2)
        expect(window.close).not.toHaveBeenCalled()
        expect(feed_codes()).toEqual([])
    })

    test('「保存」を押すと、確認済みのフラグを付けて Service Worker へ送り、その1件だけを確認待ちから消して閉じる', async () => {
        await write_share_pending([entry, other_entry])
        const { page } = await open_saihate(search)

        const saving = page.save_duplicated_shared_data()
        await vi.advanceTimersByTimeAsync(10)
        const [path, init] = fetch_mock.mock.calls[0]
        expect(path).toBe('/share-target')
        expect(init.method).toBe('POST')
        expect(Object.fromEntries(init.body.entries())).toEqual({ ...entry.payload, [SHARE_FORCE_SAVE_FORM_KEY]: '1' })
        expect(await read_share_pending()).toEqual([other_entry])
        expect(feed_codes()).toEqual([GkillMessageCodes.saved_shared_data])

        await vi.runAllTimersAsync()
        await saving
        expect(window.close).toHaveBeenCalledTimes(1)
    })

    test('保存に失敗したら、エラーを残して閉じず、確認待ちにも残す（もう一度保存できる）', async () => {
        await write_share_pending([entry])
        fetch_mock.mockResolvedValue({ ok: true, json: async () => ({ is_saved: false }) })
        const { page } = await open_saihate(search)

        await page.save_duplicated_shared_data()
        await vi.runAllTimersAsync()

        expect(feed_codes()).toEqual([GkillErrorCodes.failed_save_shared_data])
        expect(await read_share_pending()).toEqual([entry])
        expect(window.close).not.toHaveBeenCalled()
    })

    test('「キャンセル」を押すと、保存せずに確認待ちから消して閉じる', async () => {
        await write_share_pending([entry])
        const { page } = await open_saihate(search)

        const skipping = page.skip_duplicated_shared_data()
        await vi.runAllTimersAsync()
        await skipping

        expect(fetch_mock).not.toHaveBeenCalled()
        expect(await read_share_pending()).toEqual([])
        expect(window.close).toHaveBeenCalledTimes(1)
    })

    test('確認待ちに見つからない（URL を書き換えたなど）ときは、確認を出さずにエラーを残す', async () => {
        const { confirm_show } = await open_saihate(search)

        expect(confirm_show).not.toHaveBeenCalled()
        expect(feed_codes()).toEqual([GkillErrorCodes.failed_save_shared_data])
        expect(window.close).not.toHaveBeenCalled()
    })
})

describe('保存済みと同じ内容の共有（share_result=duplicate）', () => {
    const search = '?share_result=duplicate&share_entry_id=share-1'

    test('保存し直すかを尋ねる。「キャンセル」しても、保存済みの履歴は消さない', async () => {
        await write_share_ledger([entry])
        const { page, confirm_show } = await open_saihate(search)
        expect(confirm_show).toHaveBeenCalledTimes(1)
        expect(page.is_shared_entry_pending.value).toBe(false)
        expect(fetch_mock).not.toHaveBeenCalled()

        const skipping = page.skip_duplicated_shared_data()
        await vi.runAllTimersAsync()
        await skipping

        expect(fetch_mock).not.toHaveBeenCalled()
        // 消すと、次に届いた同じ共有が重複として扱われず、尋ねずに2件目が保存される
        expect(await read_share_ledger()).toEqual([entry])
        expect(window.close).toHaveBeenCalledTimes(1)
    })

    test('履歴が消えていて中身が分からないときは、尋ねずに閉じる', async () => {
        const { confirm_show } = await open_saihate(search)
        await vi.runAllTimersAsync()

        expect(confirm_show).not.toHaveBeenCalled()
        expect(fetch_mock).not.toHaveBeenCalled()
        expect(window.close).toHaveBeenCalledTimes(1)
    })
})

describe('保存の結果（is_saved）と、共有でない開き方', () => {
    test('保存できていたら、知らせてから閉じる', async () => {
        await open_saihate('?is_saved=true')
        expect(feed_codes()).toEqual([GkillMessageCodes.saved_shared_data])
        expect(window.close).not.toHaveBeenCalled()

        await vi.runAllTimersAsync()
        expect(window.close).toHaveBeenCalledTimes(1)
    })

    test.each(['false', 'broken'])('is_saved=%s は、エラーを残して閉じない', async (is_saved) => {
        await open_saihate(`?is_saved=${is_saved}`)
        await vi.runAllTimersAsync()

        expect(feed_codes()).toEqual([GkillErrorCodes.failed_save_shared_data])
        expect(window.close).not.toHaveBeenCalled()
    })

    test('共有でなければ、URL の dialog= で指定された追加画面を開く', async () => {
        const { confirm_show, kftl_show } = await open_saihate('?dialog=kftl')

        expect(kftl_show).toHaveBeenCalledTimes(1)
        expect(confirm_show).not.toHaveBeenCalled()
        expect(router.replace).not.toHaveBeenCalled()
    })
})
