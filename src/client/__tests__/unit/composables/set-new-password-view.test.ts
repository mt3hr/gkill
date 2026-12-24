/**
 * パスワード設定画面（useSetNewPasswordView）の「パスワードを設定」を押したときのテスト。
 *
 * - 入力に問題があれば、API を呼ばずに理由を出す（短すぎるパスワードはサーバでは分からない。
 *   送るのはハッシュだけなので、画面で止めないとそのまま設定される）
 * - 成功したら、URL のリセット用トークンとパスワードのハッシュを送り、ログイン画面へ移る
 */
import { createHash } from 'node:crypto'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))

vi.mock('vuetify', () => ({
    useTheme: () => ({ current: { value: { dark: false } } }),
}))
vi.mock('vue-router', () => ({ useRoute: () => route }))
vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/router', () => ({ default: { replace: vi.fn(), push: vi.fn() } }))
vi.mock('@/classes/use-dialog-history-stack', () => ({
    reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))

import '@/classes/api/gkill-api'
import router from '@/router'
import { useSetNewPasswordView } from '@/classes/use-set-new-password-view'
import { MIN_PASSWORD_LENGTH } from '@/classes/register-first-account-password'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import type { SetNewPasswordViewProps } from '@/pages/views/set-new-password-view-props'
import type { SetNewPasswordViewEmits } from '@/pages/views/set-new-password-view-emits'

const VALID_PASSWORD = 'a'.repeat(MIN_PASSWORD_LENGTH)

function build_view(query: Record<string, string> = { user_id: 'testuser', reset_token: 'test-reset-token' }) {
    route.query = query
    const emitted = new Array<{ event: string, codes: Array<string> }>()
    const set_new_password = vi.fn()
        .mockResolvedValue({ messages: [{ message_code: 'MSG', message: '設定しました' }], errors: [] })
    const props = {
        gkill_api: { set_new_password: set_new_password },
        app_content_height: 600,
        app_content_width: 800,
    } as unknown as SetNewPasswordViewProps
    const emits = ((event: string, items: Array<{ error_code?: string, message_code?: string }>) => {
        emitted.push({ event: event, codes: items.map(item => item.error_code ?? item.message_code ?? '') })
    }) as unknown as SetNewPasswordViewEmits
    return { view: useSetNewPasswordView({ props, emits }), emitted, set_new_password }
}

beforeEach(() => {
    vi.mocked(router.replace).mockClear()
})

afterEach(() => {
    vi.useRealTimers()
})

describe('useSetNewPasswordView 入力の検査', () => {
    const cases: Array<[string, { user_id?: string, password: string, retype: string }, string]> = [
        ['ユーザ ID が空', { user_id: '', password: VALID_PASSWORD, retype: VALID_PASSWORD }, GkillErrorCodes.user_id_is_blank],
        ['パスワードが空', { password: '', retype: VALID_PASSWORD }, GkillErrorCodes.password_is_blank],
        ['確認用が空', { password: VALID_PASSWORD, retype: '' }, GkillErrorCodes.password_is_blank],
        ['確認用と違う', { password: VALID_PASSWORD, retype: VALID_PASSWORD + 'b' }, GkillErrorCodes.password_retype_is_blank],
        ['短すぎる', { password: VALID_PASSWORD.slice(1), retype: VALID_PASSWORD.slice(1) }, GkillErrorCodes.password_is_too_short],
    ]

    test.each(cases)('%sなら、送らずに理由を出す', async (_name, input, expected_code) => {
        const { view, emitted, set_new_password } = build_view()
        view.user_id.value = input.user_id ?? 'testuser'
        view.password.value = input.password
        view.password_retype.value = input.retype

        expect(await view.try_set_new_password()).toBe(false)

        expect(emitted).toEqual([{ event: 'received_errors', codes: [expected_code] }])
        expect(set_new_password).not.toHaveBeenCalled()
        expect(router.replace).not.toHaveBeenCalled()
    })
})

describe('useSetNewPasswordView 送信', () => {
    test('URL のユーザ ID・トークンとパスワードのハッシュを送り、知らせを見せてからログイン画面へ移る', async () => {
        vi.useFakeTimers()
        const { view, emitted, set_new_password } = build_view()
        view.password.value = VALID_PASSWORD
        view.password_retype.value = VALID_PASSWORD

        const result = view.try_set_new_password()
        await vi.waitFor(() => expect(emitted).toEqual([{ event: 'received_messages', codes: ['MSG'] }]))
        expect(router.replace, '知らせを読む前に画面が移っている').not.toHaveBeenCalled()
        await vi.runAllTimersAsync()

        expect(await result).toBe(true)
        const request = set_new_password.mock.calls[0][0]
        expect(request.user_id).toBe('testuser')
        expect(request.reset_token).toBe('test-reset-token')
        expect(request.new_password_sha256).toBe(createHash('sha256').update(VALID_PASSWORD).digest('hex'))
        expect(router.replace).toHaveBeenCalledWith('/')
    })

    test('サーバが断ったら（トークンの期限切れなど）、理由を出して画面に残る', async () => {
        const { view, emitted, set_new_password } = build_view()
        set_new_password.mockResolvedValue({ messages: [], errors: [{ error_code: 'ERR_TEST', error_message: '断った' }] })
        view.password.value = VALID_PASSWORD
        view.password_retype.value = VALID_PASSWORD

        expect(await view.try_set_new_password()).toBe(false)

        expect(emitted).toEqual([{ event: 'received_errors', codes: ['ERR_TEST'] }])
        expect(router.replace).not.toHaveBeenCalled()
    })

    test('admin のときだけ、パスワードの設定を促す知らせを出す', async () => {
        const admin = build_view({ user_id: 'admin', reset_token: 'test-reset-token' })
        const general = build_view()
        await vi.waitFor(() => expect(admin.emitted).toEqual([
            { event: 'received_messages', codes: [GkillMessageCodes.set_admin_password_request] },
        ]))
        expect(general.emitted).toEqual([])
    })
})
