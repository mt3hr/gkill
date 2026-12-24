/**
 * 付けたタグ・テキスト・通知を編集する画面（useEditTagView / useEditTextView / useEditNotificationView）のテスト。
 *
 * 3つは同じ作りなので、同じ表で確かめる。
 * - 空のまま・変えていないままなら、送らずに理由を出す
 * - 送るのは同じ ID の新しいバージョン（作った日時や付け先は変えない）
 * - 変更は requested_reload_kyou で知らせる。updated_kyou は出さない（出すと、記録の本体が変わった扱いになる）
 */
import { beforeEach, describe, expect, test, vi } from 'vitest'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/classes/delete-gkill-cache', () => ({ default: vi.fn().mockResolvedValue(undefined) }))

import '@/classes/api/gkill-api'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { Tag } from '@/classes/datas/tag'
import { Text } from '@/classes/datas/text'
import { Notification } from '@/classes/datas/notification'
import { useEditTagView } from '@/classes/use-edit-tag-view'
import { useEditTextView } from '@/classes/use-edit-text-view'
import { useEditNotificationView } from '@/classes/use-edit-notification-view'
import { flushAsync } from '../../helpers/rykv-mi-harness'

const CREATE_TIME = new Date(2024, 0, 1, 9, 0, 0)
const NOTIFICATION_TIME = new Date(2024, 0, 2, 10, 0, 0)

interface EditView {
    save: () => Promise<void>
    is_busy: { value: boolean }
}

interface AttachedCase {
    name: string
    api_name: string
    /** リクエストと応答で、付随データが入っているフィールド名 */
    request_key: string
    response_key: string
    value_key: 'tag' | 'text' | 'content'
    updated_event: string
    blank_code: string
    no_update_code: string
    make: () => Tag | Text | Notification
    open: (options: never, attached: never) => { view: EditView, input: { value: string } }
}

function fill_common<T extends Tag | Text | Notification>(attached: T): T {
    attached.id = 'attached-1'
    attached.target_id = 'kyou-1'
    attached.create_time = CREATE_TIME
    attached.update_time = CREATE_TIME
    attached.create_user = 'testuser'
    attached.update_device = 'OldPC'
    return attached
}

const cases: Array<AttachedCase> = [
    {
        name: 'タグ',
        api_name: 'update_tag', request_key: 'tag', response_key: 'updated_tag', value_key: 'tag', updated_event: 'updated_tag',
        blank_code: GkillErrorCodes.tag_is_blank, no_update_code: GkillErrorCodes.tag_is_no_update,
        make: () => Object.assign(fill_common(new Tag()), { tag: '前の値' }),
        open: ({ props, emits }: { props: object, emits: never }, tag) => {
            const view = useEditTagView({ props: { ...props, tag } as never, emits })
            return { view, input: view.tag_name }
        },
    },
    {
        name: 'テキスト',
        api_name: 'update_text', request_key: 'text', response_key: 'updated_text', value_key: 'text', updated_event: 'updated_text',
        blank_code: GkillErrorCodes.text_is_blank, no_update_code: GkillErrorCodes.text_is_no_update,
        make: () => Object.assign(fill_common(new Text()), { text: '前の値' }),
        open: ({ props, emits }: { props: object, emits: never }, text) => {
            const view = useEditTextView({ props: { ...props, text } as never, emits })
            return { view, input: view.text_value }
        },
    },
    {
        name: '通知',
        api_name: 'update_notification', request_key: 'notification', response_key: 'updated_notification', value_key: 'content', updated_event: 'updated_notification',
        blank_code: GkillErrorCodes.notification_content_is_blank, no_update_code: GkillErrorCodes.notification_is_no_update,
        make: () => Object.assign(fill_common(new Notification()), { content: '前の値', notification_time: NOTIFICATION_TIME }),
        open: ({ props, emits }: { props: object, emits: never }, notification) => {
            const view = useEditNotificationView({ props: { ...props, notification } as never, emits })
            return { view, input: view.content_value }
        },
    },
]

async function open_view(attached_case: AttachedCase) {
    const emitted = new Array<{ event: string, args: Array<unknown> }>()
    const kyou = { id: 'kyou-1', clone: () => ({ ...kyou, load_typed_datas: vi.fn().mockResolvedValue([]) }) }
    const saved = { id: 'attached-1', saved: true }
    const update = vi.fn().mockResolvedValue({ [attached_case.response_key]: saved, messages: [], errors: [] })
    const attached = attached_case.make()
    const { view, input } = attached_case.open({
        props: {
            application_config: { user_id: 'testuser', device: 'TestPC' },
            gkill_api: { [attached_case.api_name]: update },
            kyou: kyou,
        },
        emits: (event: string, ...args: Array<unknown>) => { emitted.push({ event: event, args: args }) },
    } as never, attached as never)
    expect(view.is_busy.value, '読み込みが終わるまでは保存できない').toBe(true)
    await flushAsync()
    expect(view.is_busy.value).toBe(false)
    return { view, input, emitted, update, kyou, saved, attached }
}

function error_codes(emitted: Array<{ event: string, args: Array<unknown> }>): Array<[string, Array<string>]> {
    return emitted.map(e => [e.event, (e.args[0] as Array<{ error_code: string }>).map(error => error.error_code)])
}

beforeEach(() => {
    vi.mocked(delete_gkill_kyou_cache).mockClear()
})

describe.each(cases)('$name の編集', (attached_case) => {
    test('空のまま・変えていないままなら、送らずに理由を出す', async () => {
        const { view, input, emitted, update } = await open_view(attached_case)
        expect(input.value).toBe('前の値')

        await view.save()
        input.value = ''
        await view.save()

        expect(error_codes(emitted)).toEqual([
            ['received_errors', [attached_case.no_update_code]],
            ['received_errors', [attached_case.blank_code]],
        ])
        expect(update).not.toHaveBeenCalled()
        expect(view.is_busy.value).toBe(false)
    })

    test('同じ ID の新しいバージョンを送り、付け先の記録の取り直しを頼んでから閉じる', async () => {
        const { view, input, emitted, update, kyou, saved, attached } = await open_view(attached_case)
        input.value = '新しい値'

        const saving = view.save()
        expect(view.is_busy.value, '送っている間は、もう一度押せない').toBe(true)
        await saving

        expect(update).toHaveBeenCalledTimes(1)
        const sent = update.mock.calls[0][0][attached_case.request_key]
        expect(sent).toMatchObject({
            id: 'attached-1',
            target_id: 'kyou-1',
            create_time: CREATE_TIME,
            create_user: 'testuser',
            update_user: 'testuser',
            update_device: 'TestPC',
            update_app: 'gkill',
            is_deleted: false,
            [attached_case.value_key]: '新しい値',
        })
        expect(sent.update_time.getTime()).toBeGreaterThan(CREATE_TIME.getTime())
        // 画面に出ているほうの付随データは、保存できたと分かるまで書き換えない
        expect((attached as unknown as Record<string, unknown>)[attached_case.value_key]).toBe('前の値')
        expect(vi.mocked(delete_gkill_kyou_cache).mock.calls.map(call => call[0])).toContain('attached-1')
        expect(emitted).toEqual([
            { event: attached_case.updated_event, args: [saved] },
            { event: 'requested_reload_kyou', args: [kyou] },
            { event: 'requested_close_dialog', args: [] },
        ])
        expect(view.is_busy.value).toBe(false)
    })

    test('サーバが断ったら、理由を出して閉じない。もう一度押せる', async () => {
        const { view, input, emitted, update } = await open_view(attached_case)
        update.mockResolvedValue({ messages: [], errors: [{ error_code: 'ERR_TEST', error_message: '断った' }] })
        input.value = '新しい値'

        await view.save()

        expect(error_codes(emitted)).toEqual([['received_errors', ['ERR_TEST']]])
        expect(view.is_busy.value).toBe(false)
    })
})

describe('通知の日時の編集', () => {
    async function open_notification() {
        const opened = await open_view(cases[2])
        return { ...opened, view: opened.view as unknown as ReturnType<typeof useEditNotificationView> }
    }

    test('日時だけを変えても保存する', async () => {
        const { view, update } = await open_notification()
        view.notification_date_typed.value = new Date(2024, 0, 3)
        view.notification_time_string.value = '11:30:00'

        await view.save()

        const sent = update.mock.calls[0][0].notification
        expect(sent.notification_time).toEqual(new Date(2024, 0, 3, 11, 30, 0))
        expect(sent.content).toBe('前の値')
    })

    test('時刻が空なら、送らずに理由を出す。リセットで元の日時と本文に戻る', async () => {
        const { view, input, emitted, update } = await open_notification()
        input.value = '新しい値'
        view.notification_date_typed.value = new Date(2024, 0, 3)
        view.notification_time_string.value = ''
        await view.save()
        expect(error_codes(emitted)).toEqual([['received_errors', [GkillErrorCodes.notification_time_is_blank]]])
        expect(update).not.toHaveBeenCalled()

        view.reset()
        expect(input.value).toBe('前の値')
        expect(view.notification_date_typed.value).toEqual(NOTIFICATION_TIME)
        expect(view.notification_time_string.value).toBe('10:00:00')
    })
})
