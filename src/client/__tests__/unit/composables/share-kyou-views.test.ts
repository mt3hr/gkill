/**
 * 共有リンクを作る画面（useShareKyouView）と、作った後に直す画面（useShareKyouLinkView）のテスト。
 *
 * 共有の内容はサーバに保存され、リンクを知っている相手に見える。
 * 送る内容（検索条件・何を含めるか）を取り違えると、見せるつもりのない記録まで見える。
 */
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

import '@/classes/api/gkill-api'
import { useShareKyouView } from '@/classes/use-share-kyou-view'
import { useShareKyouLinkView } from '@/classes/use-share-kyou-link-view'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { ShareKyousInfo } from '@/classes/datas/share-kyous-info'
import type { ShareKyousListViewProps } from '@/pages/views/share-kyou-view-props'
import type { ShareKyousListViewEmits } from '@/pages/views/share-kyou-view-emits'
import type { ShareKyousLinkViewProps } from '@/pages/views/share-kyou-link-view-props'
import type { ShareKyousLinkViewEmits } from '@/pages/views/share-kyou-link-view-emits'

const application_config = {
    user_id: 'testuser',
    device: 'TestPC',
    server_port_suffix: ':9998',
    server_enable_tls: true,
    lan_hostname: 'gkill.example.test',
    private_ip: '',
    global_hostname: '',
}

function make_emits() {
    const emitted = new Array<{ event: string, args: Array<unknown> }>()
    const emits = (event: string, ...args: Array<unknown>) => { emitted.push({ event: event, args: args }) }
    return { emitted, emits }
}

const saved_info = { share_id: 'saved' }

describe('useShareKyouView（作成）', () => {
    function build_view() {
        const { emitted, emits } = make_emits()
        const add_share_kyou_list_info = vi.fn()
            .mockResolvedValue({ share_kyou_list_info: saved_info, messages: [], errors: [] })
        const query = new FindKyouQuery()
        query.tags = ['TagA']
        query.rep_types = null
        const view = useShareKyouView({
            props: {
                application_config: application_config,
                gkill_api: { add_share_kyou_list_info, generate_uuid: () => 'share-1' },
                find_kyou_query: query,
            } as unknown as ShareKyousListViewProps,
            emits: emits as unknown as ShareKyousListViewEmits,
        })
        return { view, emitted, add_share_kyou_list_info, query }
    }

    test('開いている一覧の条件と選んだ内容を送り、作ったリンクを渡して閉じる', async () => {
        const { view, emitted, add_share_kyou_list_info, query } = build_view()
        view.share_title.value = '共有の題名'
        view.is_share_with_tags.value = true

        await view.share()

        const info = add_share_kyou_list_info.mock.calls[0][0].share_kyou_list_info as ShareKyousInfo
        expect(info).toMatchObject({
            share_id: 'share-1',
            user_id: 'testuser',
            device: 'TestPC',
            share_title: '共有の題名',
            view_type: 'rykv',
            is_share_time_only: false,
            is_share_with_tags: true,
            is_share_with_texts: false,
            is_share_with_timeiss: false,
            is_share_with_locations: false,
        })
        expect(info.find_query_json.tags).toEqual(['TagA'])
        expect(info.find_query_json.rep_types).toBeNull()
        expect(info.find_query_json).not.toBe(query)
        expect(emitted).toEqual([
            { event: 'regestered_share_kyou_list_info', args: [saved_info] },
            { event: 'requested_close_dialog', args: [] },
        ])
    })

    test('タスクの画面で共有するときは、タスクだけに絞った条件を送る。開いている一覧の条件は変えない', async () => {
        const { view, add_share_kyou_list_info, query } = build_view()
        view.view_type.value = 'mi'

        await view.share()

        const info = add_share_kyou_list_info.mock.calls[0][0].share_kyou_list_info as ShareKyousInfo
        expect(info.view_type).toBe('mi')
        expect(info.find_query_json.rep_types).toEqual(['mi'])
        expect(query.rep_types).toBeNull()
    })

    test('サーバが断ったら、理由を出してダイアログを閉じない', async () => {
        const { view, emitted, add_share_kyou_list_info } = build_view()
        const errors = [{ error_code: 'ERR_TEST', error_message: '断った' }]
        add_share_kyou_list_info.mockResolvedValue({ messages: [], errors: errors })

        await view.share()

        expect(emitted).toEqual([{ event: 'received_errors', args: [errors] }])
    })
})

describe('useShareKyouLinkView（リンクと更新）', () => {
    const write_text = vi.fn()

    beforeEach(() => {
        write_text.mockReset()
        write_text.mockResolvedValue(undefined)
        vi.stubGlobal('navigator', { clipboard: { writeText: write_text } })
    })

    afterEach(() => {
        vi.unstubAllGlobals()
    })

    function build_view() {
        const { emitted, emits } = make_emits()
        const update_share_kyou_list_info = vi.fn()
            .mockResolvedValue({ share_kyou_list_info: saved_info, messages: [], errors: [] })
        const info = new ShareKyousInfo()
        info.share_id = 'share 1'
        info.share_title = '前の題名'
        info.view_type = 'mi'
        info.is_share_with_tags = true
        info.is_share_with_locations = true
        info.find_query_json.tags = ['TagA']
        const view = useShareKyouLinkView({
            props: {
                application_config: application_config,
                gkill_api: { update_share_kyou_list_info },
                share_kyou_list_info: info,
            } as unknown as ShareKyousLinkViewProps,
            emits: emits as unknown as ShareKyousLinkViewEmits,
        })
        return { view, emitted, update_share_kyou_list_info, info }
    }

    test('保存済みの内容から始まり、直したところだけを変えて送る。渡された元のデータは書き換えない', async () => {
        const { view, emitted, update_share_kyou_list_info, info } = build_view()
        expect(view.share_title.value).toBe('前の題名')
        expect(view.view_type.value).toBe('mi')
        expect(view.is_share_with_tags.value).toBe(true)

        view.share_title.value = '新しい題名'
        view.view_type.value = 'rykv'
        view.is_share_with_locations.value = false
        await view.update()

        const sent = update_share_kyou_list_info.mock.calls[0][0].share_kyou_list_info as ShareKyousInfo
        expect(sent).toMatchObject({
            share_id: 'share 1',
            user_id: 'testuser',
            device: 'TestPC',
            share_title: '新しい題名',
            view_type: 'rykv',
            is_share_with_tags: true,
            is_share_with_locations: false,
        })
        expect(sent.find_query_json.tags).toEqual(['TagA'])
        expect(info.share_title).toBe('前の題名')
        expect(info.view_type).toBe('mi')
        expect(info.is_share_with_locations).toBe(true)
        expect(emitted).toEqual([
            { event: 'updated_share_kyou_list_info', args: [saved_info] },
            { event: 'requested_close_dialog', args: [] },
        ])
    })

    test('サーバが断ったら、理由を出してダイアログを閉じない', async () => {
        const { view, emitted, update_share_kyou_list_info } = build_view()
        const errors = [{ error_code: 'ERR_TEST', error_message: '断った' }]
        update_share_kyou_list_info.mockResolvedValue({ messages: [], errors: errors })

        await view.update()

        expect(emitted).toEqual([{ event: 'received_errors', args: [errors] }])
    })

    test('リンクは共有ページのアドレスで、押したほうのアドレスをコピーして知らせる。決まっていないものは空', async () => {
        const { view, emitted } = build_view()
        expect(view.local_share_url.value).toBe('https://localhost:9998/shared_page?share_id=share%201')
        expect(view.lan_share_url.value).toBe('https://gkill.example.test:9998/shared_page?share_id=share%201')
        expect(view.over_lan_share_url.value).toBe('')

        await view.copy_lan_share_kyou_link()
        expect(write_text.mock.calls).toEqual([[view.lan_share_url.value]])
        expect(emitted.map(e => e.event)).toEqual(['received_messages'])

        // 空の欄を押しても、クリップボードを空で上書きしない
        await view.copy_over_lan_share_kyou_link()
        expect(write_text).toHaveBeenCalledTimes(1)
        expect(emitted).toHaveLength(1)
    })
})
