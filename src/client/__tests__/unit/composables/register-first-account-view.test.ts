/**
 * 初回登録の画面（use-register-first-account-view）。
 *
 * - 入力の誤りは、どの欄を直せばよいか分かるように欄の下に出す
 * - 登録が終わったら管理者のセッションを捨て、登録した利用者でログインして最初の画面へ移る。
 *   順序を逆にすると、このブラウザに管理者の権限が残る
 */
import { beforeEach, describe, expect, test, vi } from 'vitest'

// req_res と GkillAPI の循環 import があるので、本番と同じく gkill-api を先に評価させる
import '@/classes/api/gkill-api'

const { enter_after_login, replace } = vi.hoisted(() => ({ enter_after_login: vi.fn(async () => undefined), replace: vi.fn() }))

vi.mock('@/i18n', () => ({ i18n: { global: { t: (key: string) => key, locale: 'ja' } } }))
vi.mock('@/router', () => ({ default: { replace } }))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: { reset_token: 'reset-token' } }) }))
vi.mock('vuetify', () => ({ useTheme: () => ({ current: { value: { dark: false } } }) }))
vi.mock('@/classes/enter-after-login', () => ({ enter_after_login }))
vi.mock('@/classes/use-dialog-history-stack', () => ({ reset_dialog_history: vi.fn(async () => undefined) }))

import { useRegisterFirstAccountView } from '@/classes/use-register-first-account-view'

type ViewOptions = Parameters<typeof useRegisterFirstAccountView>[0]

function mount(options: { refuse_user_login?: boolean } = {}) {
    const calls: Array<string> = []
    const ok = (name: string, body: object = {}) => vi.fn(async () => {
        calls.push(name)
        return { messages: [], errors: [], ...body }
    })
    const gkill_api = {
        set_new_password: ok('set_new_password'),
        login: vi.fn(async (req: { user_id: string }) => {
            calls.push(`login:${req.user_id}`)
            const refused = req.user_id !== 'admin' && options.refuse_user_login
            return { session_id: refused ? '' : `session-${req.user_id}`, messages: [], errors: refused ? [{ error_code: 'ERR', error_message: 'refused' }] : [] }
        }),
        add_account: ok('add_account'),
        get_server_configs: ok('get_server_configs', {
            server_configs: [{ enable_this_device: true, accounts: [{ user_id: 'testuser', password_reset_token: 'token' }] }],
        }),
        logout: ok('logout'),
        clear_browser_datas: vi.fn(async () => { calls.push('clear_browser_datas') }),
    }
    const emits = vi.fn()
    const view = useRegisterFirstAccountView({
        props: { app_content_height: 600, app_content_width: 800, gkill_api } as unknown as ViewOptions['props'],
        emits: emits as unknown as ViewOptions['emits'],
    })
    return { view, emits, calls }
}

function fill(view: ReturnType<typeof mount>['view']): void {
    view.user_id.value = 'testuser'
    view.password.value = view.password_retype.value = 'test-password'
    view.admin_password.value = view.admin_password_retype.value = 'test-admin-password'
}

beforeEach(() => {
    enter_after_login.mockClear()
    replace.mockClear()
})

describe('初回登録', () => {
    test('入力の誤りは直す欄の下に出し、直すと消える', async () => {
        const { view, emits, calls } = mount()
        fill(view)
        view.user_id.value = ''
        view.password_retype.value = '違う文字'
        view.admin_password.value = ''

        expect(await view.try_register_account()).toBe(false)
        expect(view.field_errors.value).toEqual({
            user_id: 'REQUEST_INPUT_USER_ID_MESSAGE',
            password: '',
            password_retype: 'INVALID_RETYPED_PASSWORD_MESSAGE',
            admin_password: 'REQUEST_INPUT_PASSWORD_MESSAGE',
            admin_password_retype: '',
        })
        expect(calls, '誤りがあるのにサーバへ送った').toEqual([])
        expect(emits).not.toHaveBeenCalled()

        fill(view)
        expect(await view.try_register_account()).toBe(true)
        expect(Object.values(view.field_errors.value).join('')).toBe('')
    })

    test('短すぎるパスワードは、その欄の下に出してサーバへ送らない', async () => {
        const { view, emits, calls } = mount()
        fill(view)
        view.password.value = view.password_retype.value = 'short'
        view.admin_password.value = view.admin_password_retype.value = 'short'

        expect(await view.try_register_account()).toBe(false)
        expect(view.field_errors.value.password).toBe('PASSWORD_TOO_SHORT_MESSAGE')
        expect(view.field_errors.value.admin_password).toBe('PASSWORD_TOO_SHORT_MESSAGE')
        expect(calls, '短いパスワードをサーバへ送った').toEqual([])
        expect(emits).not.toHaveBeenCalled()
    })

    test('短すぎることは、再入力欄が空でも食い違っていても出す', async () => {
        const { view, calls } = mount()
        fill(view)
        view.password.value = 'short'
        view.password_retype.value = ''
        view.admin_password.value = 'short'
        view.admin_password_retype.value = '違う文字'

        expect(await view.try_register_account()).toBe(false)
        expect(view.field_errors.value).toEqual({
            user_id: '',
            password: 'PASSWORD_TOO_SHORT_MESSAGE',
            password_retype: 'REQUEST_INPUT_PASSWORD_MESSAGE',
            admin_password: 'PASSWORD_TOO_SHORT_MESSAGE',
            admin_password_retype: 'INVALID_RETYPED_PASSWORD_MESSAGE',
        })
        expect(calls).toEqual([])
    })

    test('管理者のセッションを捨ててから、登録した利用者でログインして最初の画面へ移る', async () => {
        const { view, emits, calls } = mount()
        fill(view)
        expect(await view.try_register_account()).toBe(true)

        // 移るまで待たせるので「準備中」を出す。移り終わる前に消さない
        expect(emits.mock.calls.map(call => call[0])).toEqual(['received_messages', 'updated_is_preparing'])
        expect(emits).toHaveBeenLastCalledWith('updated_is_preparing', true)
        expect(calls.slice(-4)).toEqual(['logout', 'logout', 'clear_browser_datas', 'login:testuser'])
        expect(enter_after_login).toHaveBeenCalledWith('session-testuser')
        expect(replace).not.toHaveBeenCalled()
    })

    test('登録後のログインに失敗しても登録は成功のままで、ユーザ ID を入れたログイン画面を開く', async () => {
        const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
        const { view, emits } = mount({ refuse_user_login: true })
        fill(view)
        expect(await view.try_register_account()).toBe(true)

        expect(enter_after_login).not.toHaveBeenCalled()
        expect(replace).toHaveBeenCalledWith({ path: '/', query: { user_id: 'testuser' } })
        expect(emits.mock.calls.map(call => call[0])).toEqual(['received_messages', 'updated_is_preparing'])
        warn.mockRestore()
    })

    test('画面を移れなかったときは「準備中」を消し、もう一度押せるようにする', async () => {
        const { view, emits } = mount()
        enter_after_login.mockRejectedValueOnce(new Error('failed to load page'))
        fill(view)
        await expect(view.try_register_account()).rejects.toThrow('failed to load page')

        expect(emits).toHaveBeenLastCalledWith('updated_is_preparing', false)
        expect(view.is_submiting.value).toBe(false)
    })
})
