/**
 * 「明示的にログアウトした」ことを示すフラグと、同じ PC の自動ログイン（ADR-0715）。
 *
 * フラグが無いと、ログアウトした直後にログイン画面がまた自動でログインし、ログアウトした状態にならない
 * （管理者など別の利用者へ切り替えられない）。フラグは clear_browser_datas でも消えてはいけない ——
 * ログアウト後にブックマークから開くと check_auth が clear_browser_datas を呼ぶので、消えると自動ログインしてしまう。
 */
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

vi.mock('@/classes/delete-gkill-cache', () => ({
  default: vi.fn().mockResolvedValue(undefined),
  delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_kyou_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_all_tag_names_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_attached_datas_cache: vi.fn().mockResolvedValue(undefined),
}))
vi.mock('vuetify', () => ({
  useTheme: () => ({ current: { value: { dark: false } }, global: { name: { value: 'gkill_theme' } } }),
}))
// 初回登録の直後は ?user_id= 付きでログイン画面を開く。テストごとに query を差し替える
const mock_route_query: { value: Record<string, unknown> } = { value: {} }
vi.mock('@/router', () => ({
  default: {
    replace: vi.fn(),
    push: vi.fn(),
    get currentRoute() {
      return { value: { query: mock_route_query.value } }
    },
  },
}))
vi.mock('@/classes/use-dialog-history-stack', () => ({
  reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))

import {
  EXPLICIT_LOGOUT_MARK_KEY,
  clear_explicit_logout_mark,
  has_explicit_logout_mark,
  mark_explicit_logout,
} from '@/classes/explicit-logout-mark'
import { GkillAPI } from '@/classes/api/gkill-api'
import { useLoginView } from '@/classes/use-login-view'
import router from '@/router'

const flush = () => new Promise<void>((r) => setTimeout(r, 0))

describe('明示的にログアウトしたことを示すフラグ', () => {
  beforeEach(() => localStorage.clear())
  afterEach(() => localStorage.clear())

  test('書く・読む・消す', () => {
    expect(has_explicit_logout_mark()).toBe(false)
    mark_explicit_logout()
    expect(has_explicit_logout_mark()).toBe(true)
    expect(localStorage.getItem(EXPLICIT_LOGOUT_MARK_KEY)).toBe('1')
    clear_explicit_logout_mark()
    expect(has_explicit_logout_mark()).toBe(false)
  })

  test('clear_browser_datas はほかの localStorage を消しても、フラグだけは残す', async () => {
    mark_explicit_logout()
    localStorage.setItem('some_other_key', 'x')
    await GkillAPI.get_instance().clear_browser_datas()
    expect(localStorage.getItem('some_other_key')).toBeNull()
    expect(has_explicit_logout_mark()).toBe(true)
  })

  test('フラグが無ければ clear_browser_datas はフラグを作らない', async () => {
    await GkillAPI.get_instance().clear_browser_datas()
    expect(has_explicit_logout_mark()).toBe(false)
  })
})

// ログアウトを呼ぶ製品コードはすべて、後片付けのあとにフラグを書くこと（ソーススキャン）。
// ログアウトの経路を足して書き忘れると、その画面からのログアウトだけ自動ログインで打ち消される。
describe('ログアウトの経路はすべてフラグを書く', () => {
  const clientRoot = resolve(__dirname, '../../..')
  const files: Array<string> = []
  const walk = (dir: string) => {
    for (const name of readdirSync(dir)) {
      if (name === '__tests__' || name === 'node_modules') continue
      const full = join(dir, name)
      if (statSync(full).isDirectory()) walk(full)
      else if (/\.(ts|vue)$/.test(name) && !name.endsWith('.d.ts')) files.push(full)
    }
  }
  walk(join(clientRoot, 'classes'))
  walk(join(clientRoot, 'pages'))
  // 初回登録の画面は、登録に使った管理者のセッションを破棄するために logout を呼ぶ。利用者がログアウトしたわけではなく、
  // フラグを書くと、登録したばかりの利用者が自動ログインの対象から外れる
  const REGISTER_VIEW = 'use-register-first-account-view.ts'
  const callers = files.filter((file) => /\.logout\(/.test(readFileSync(file, 'utf-8')) && !file.endsWith(REGISTER_VIEW))

  test('ログアウトを呼ぶ経路が見つかる（スキャンの起点がずれていない）', () => {
    expect(callers.length).toBeGreaterThanOrEqual(3)
  })
  test('初回登録の画面は、管理者のセッションを破棄するがフラグは書かない', () => {
    const text = readFileSync(join(clientRoot, 'classes', REGISTER_VIEW), 'utf-8')
    expect(text).toContain('gkill_api.logout(')
    expect(text).not.toContain('mark_explicit_logout')
  })
  test.each(callers.map((file) => [file.slice(clientRoot.length + 1)]))('%s', (file) => {
    const text = readFileSync(join(clientRoot, file), 'utf-8')
    expect(text).toContain('mark_explicit_logout()')
  })
})

describe('同じ PC の自動ログイン', () => {
  beforeEach(() => localStorage.clear())
  afterEach(() => localStorage.clear())

  function makeApi(sessionID: string) {
    return {
      get_session_id: vi.fn(() => ''),
      get_default_page_from_cookie: vi.fn(() => 'rykv'),
      local_auto_login: vi.fn().mockResolvedValue({ messages: [], errors: [], session_id: sessionID, user_id: sessionID ? 'testuser' : '' }),
    }
  }

  function mount(api: ReturnType<typeof makeApi>) {
    const emits = vi.fn()
    useLoginView({
      props: { gkill_api: api, app_content_height: 600, app_content_width: 800 } as unknown as Parameters<typeof useLoginView>[0]['props'],
      emits: emits as unknown as Parameters<typeof useLoginView>[0]['emits'],
    })
    return emits
  }

  test('フラグが無ければ問い合わせ、セッションが返れば成功として渡す', async () => {
    const api = makeApi('session-from-server')
    const emits = mount(api)
    await flush()
    expect(api.local_auto_login).toHaveBeenCalledTimes(1)
    expect(emits).toHaveBeenCalledWith('successed_login', 'session-from-server')
  })

  test('対象がいない（セッションが空）なら何もしない', async () => {
    const api = makeApi('')
    const emits = mount(api)
    await flush()
    expect(api.local_auto_login).toHaveBeenCalledTimes(1)
    expect(emits).not.toHaveBeenCalledWith('successed_login', expect.anything())
  })

  test('明示的にログアウトしたブラウザでは問い合わせない', async () => {
    mark_explicit_logout()
    const api = makeApi('session-from-server')
    const emits = mount(api)
    await flush()
    expect(api.local_auto_login).not.toHaveBeenCalled()
    expect(emits).not.toHaveBeenCalledWith('successed_login', expect.anything())
  })
})

// 問い合わせ中は入力欄とボタンを止めて「ログインしています…」を出す（login-view.vue が is_logging_in を見る）。
// 自動ログインの問い合わせの間に入力欄が使える状態で出ると、手動で打ち始めた途端に画面が移る
describe('ログインの問い合わせ中の表示', () => {
  beforeEach(() => localStorage.clear())
  afterEach(() => localStorage.clear())

  function makeApi(answer: Promise<unknown>) {
    return {
      get_session_id: vi.fn(() => ''),
      get_default_page_from_cookie: vi.fn(() => 'rykv'),
      local_auto_login: vi.fn(() => answer),
    }
  }

  function mountView(api: ReturnType<typeof makeApi>) {
    const emits = vi.fn()
    const view = useLoginView({
      props: { gkill_api: api, app_content_height: 600, app_content_width: 800 } as unknown as Parameters<typeof useLoginView>[0]['props'],
      emits: emits as unknown as Parameters<typeof useLoginView>[0]['emits'],
    })
    return { emits, view }
  }

  test('自動ログインの問い合わせは setup の中で同期に立ち、成功したら画面を移るまで立てたまま', async () => {
    let answer: (v: unknown) => void = () => {}
    const api = makeApi(new Promise((r) => { answer = r }))
    const { emits, view } = mountView(api)
    expect(view.is_logging_in.value).toBe(true)
    answer({ messages: [], errors: [], session_id: 'session-from-server', user_id: 'testuser' })
    await flush()
    expect(emits).toHaveBeenCalledWith('successed_login', 'session-from-server')
    expect(view.is_logging_in.value).toBe(true)
  })

  test('初回登録の直後（?user_id= 付き）は、そのユーザIDを入れた状態で開く', () => {
    mock_route_query.value = { user_id: 'testuser' }
    try {
      const { view } = mountView(makeApi(new Promise(() => {})))
      expect(view.user_id.value).toBe('testuser')
    } finally {
      mock_route_query.value = {}
    }
  })

  test('?user_id= が無ければユーザIDは空', () => {
    const { view } = mountView(makeApi(new Promise(() => {})))
    expect(view.user_id.value).toBe('')
  })

  test('自動ログインの対象がいなければ自動ログイン中の表示をやめる（手動で入れるようにする）', async () => {
    const api = makeApi(Promise.resolve({ messages: [], errors: [], session_id: '', user_id: '' }))
    const { view } = mountView(api)
    await flush()
    expect(view.is_logging_in.value).toBe(false)
  })

  test('自動ログインが断られたり通信に失敗したりしても自動ログイン中の表示をやめる', async () => {
    const refused = mountView(makeApi(Promise.resolve({ messages: [], errors: [{ error_code: 'ERR000001' }], session_id: '', user_id: '' })))
    const failed = mountView(makeApi(Promise.reject(new Error('network'))))
    await flush()
    expect(refused.view.is_logging_in.value).toBe(false)
    expect(failed.view.is_logging_in.value).toBe(false)
  })

  test('明示的にログアウトしたブラウザでは立てない', async () => {
    mark_explicit_logout()
    const { view } = mountView(makeApi(Promise.resolve({ messages: [], errors: [], session_id: 'x', user_id: 'testuser' })))
    expect(view.is_logging_in.value).toBe(false)
    await flush()
    expect(view.is_logging_in.value).toBe(false)
  })

  test('問い合わせ中は手動のログインを重ねて送らない', async () => {
    const api = makeApi(new Promise(() => {}))
    const { view } = mountView(api)
    expect(view.is_logging_in.value).toBe(true)
    expect(await view.try_login('testuser')).toBe(false)
    expect(view.is_logging_in.value).toBe(true)
  })
})

// ログイン画面は最初は隠してあり、requested_show_login_view が届くと出る（login-page.vue）。
// ログイン済みなのに出すと、gkill を開くたびに、起動時の画面へ移るまでログイン画面が見える
describe('ログイン済みならログイン画面を出さない', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.mocked(router.replace).mockReset()
  })
  afterEach(() => localStorage.clear())

  function setup(sessionID: string) {
    const emits = vi.fn()
    useLoginView({
      props: {
        gkill_api: {
          get_session_id: vi.fn(() => sessionID),
          has_default_page_cookie: vi.fn(() => true),
          get_default_page_from_cookie: vi.fn(() => 'rykv'),
          local_auto_login: vi.fn(() => new Promise(() => {})),
        },
        app_content_height: 600,
        app_content_width: 800,
      } as unknown as Parameters<typeof useLoginView>[0]['props'],
      emits: emits as unknown as Parameters<typeof useLoginView>[0]['emits'],
    })
    return emits
  }

  test('ログイン済みなら、起動時の画面へ移るだけでログイン画面は出さない', async () => {
    const emits = setup('session-in-cookie')
    await flush()
    expect(router.replace).toHaveBeenCalledWith('/rykv')
    expect(emits).not.toHaveBeenCalledWith('requested_show_login_view')
  })

  test('ログイン済みでなければ、setup の中で同期に出す（プログレスを挟まない）', () => {
    const emits = setup('')
    expect(emits).toHaveBeenCalledWith('requested_show_login_view')
    expect(router.replace).not.toHaveBeenCalled()
  })

  test('起動時の画面へ移れなかったらログイン画面を出し、例外はそのまま投げる', async () => {
    const error = new Error('chunk load failed')
    vi.mocked(router.replace).mockRejectedValue(error)
    // check_logined は setup の中から待たずに呼ばれるので、投げ直した例外は unhandledRejection に届く
    const existing = process.listeners('unhandledRejection')
    process.removeAllListeners('unhandledRejection')
    const on_rejection = vi.fn()
    process.on('unhandledRejection', on_rejection)
    try {
      const emits = setup('session-in-cookie')
      await flush()
      await flush()
      expect(emits).toHaveBeenCalledWith('requested_show_login_view')
      expect(on_rejection.mock.calls[0]?.[0]).toBe(error)
    } finally {
      process.removeListener('unhandledRejection', on_rejection)
      existing.forEach((listener) => process.on('unhandledRejection', listener))
    }
  })
})

// 起動時の画面の Cookie は、設定を取得したときにしか書かれない。ログインの直後、取得する前（「準備中」の間）に
// ページが読み直されると、セッションだけがある状態でログイン画面が開く。そのまま Cookie のデフォルト値へ進むと、
// 記録ビューから始まるはずのアカウント（ADR-0423）が、ライフログビューから始まっていた
describe('ログイン済みで、起動時の画面の Cookie がまだ無いとき', () => {
  const api = GkillAPI.get_instance()
  const clear_cookies = () => ['gkill_session', 'gkill_default_page'].forEach((key) => { document.cookie = `${key}=; path=/; max-age=0` })
  const get_application_config = vi.spyOn(api, 'get_application_config')
  beforeEach(() => {
    clear_cookies()
    vi.mocked(router.replace).mockReset()
    get_application_config.mockReset().mockImplementation(async () => {
      api.set_default_page_to_cookie('simple_record_view')
      return {} as Awaited<ReturnType<typeof api.get_application_config>>
    })
    api.set_session_id('session-in-cookie')
  })
  afterEach(clear_cookies)

  function open_login_view() {
    useLoginView({
      props: { gkill_api: api, app_content_height: 600, app_content_width: 800 } as unknown as Parameters<typeof useLoginView>[0]['props'],
      emits: vi.fn() as unknown as Parameters<typeof useLoginView>[0]['emits'],
    })
  }

  test('設定を取得してから、設定された画面へ移る', async () => {
    expect(api.has_default_page_cookie()).toBe(false)
    open_login_view()
    await flush()
    expect(get_application_config).toHaveBeenCalledTimes(1)
    expect(vi.mocked(router.replace).mock.calls).toEqual([['/simple_record_view']])
    expect(api.get_session_id()).toBe('session-in-cookie')
  })

  test('Cookie があれば、設定を取得せずにすぐ移る', async () => {
    api.set_default_page_to_cookie('mi')
    expect(api.has_default_page_cookie()).toBe(true)
    open_login_view()
    await flush()
    expect(get_application_config).not.toHaveBeenCalled()
    expect(vi.mocked(router.replace).mock.calls).toEqual([['/mi']])
  })
})
