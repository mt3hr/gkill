/**
 * ページ用コンポーザブルの生成テスト。
 *
 * 以前は動的 import を try/catch で包み、import に失敗したコンポーザブルをエラーを出さずにスキップしていた
 * （「1本でも import できれば成功」）。依存の循環や失敗する import が起きても検出できない形だったので、
 * 4本を静的に import して、生成できることと返り値の形をそれぞれ固定する。
 * ページの実挙動は dashboard-page-reload.test.ts などの専用テストが見る。
 * useDashboardPage は vuetify の useTheme と router を引き込む（router は全ページ→CSS まで辿る）ので、
 * dashboard-page-reload.test.ts と同じ形で差し替える。
 */
import { describe, expect, test, vi } from 'vitest'

vi.mock('vuetify', () => ({
  useTheme: () => ({ global: { name: { value: 'gkill_theme' } } }),
}))

vi.mock('@/i18n', () => ({
  default: { global: { t: (key: string) => key, locale: 'ja' } },
  i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

vi.mock('@/classes/api/gkill-api', () => ({
  GkillAPI: {
    get_instance: vi.fn(() => ({
      get_session_id: vi.fn(() => 'mock-session'),
      generate_uuid: vi.fn(() => 'mock-uuid'),
      get_session_id_from_cookie_store: vi.fn().mockResolvedValue('mock-session'),
      check_auth: vi.fn(),
      set_use_dark_theme: vi.fn(),
      set_saved_application_config: vi.fn(),
      get_application_config: vi.fn().mockResolvedValue({
        application_config: { device: 'test', user_id: 'admin' },
        messages: [],
        errors: [],
      }),
    })),
    get_gkill_api: vi.fn(() => ({
      get_session_id: vi.fn(() => 'mock-session'),
      get_application_config: vi.fn().mockResolvedValue({
        application_config: { device: 'test', user_id: 'admin' },
        messages: [],
        errors: [],
      }),
    })),
  },
}))

vi.mock('@/classes/delete-gkill-cache', () => ({
  default: vi.fn().mockResolvedValue(undefined),
  delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_all_tag_names_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_attached_datas_cache: vi.fn().mockResolvedValue(undefined),
}))

vi.mock('@/classes/use-dialog-history-stack', () => ({
  reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))

// router は全ページを引き込むので、ページが使う replace / push だけ差し替える
vi.mock('@/router', () => ({
  default: { replace: vi.fn(), push: vi.fn() },
}))

vi.mock('vue-router', () => ({
  useRouter: vi.fn(() => ({
    push: vi.fn(),
    replace: vi.fn(),
    currentRoute: { value: { path: '/', query: {} } },
  })),
  useRoute: vi.fn(() => ({
    path: '/',
    query: {},
    params: {},
  })),
}))

import { useLoginPage } from '@/classes/use-login-page'
import { useSetNewPasswordPage } from '@/classes/use-set-new-password-page'
import { useRegisterFirstAccountPage } from '@/classes/use-register-first-account-page'
import { reset_feed_items, useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { useDashboardPage } from '@/classes/use-dashboard-page'
import { useSimpleRecordViewPage } from '@/classes/use-simple-record-view-page'
import { GkillAPI } from '@/classes/api/gkill-api'
import router from '@/router'

const page_composables: Array<[string, () => Record<string, unknown>]> = [
  ['useLoginPage', () => useLoginPage() as unknown as Record<string, unknown>],
  ['useSetNewPasswordPage', () => useSetNewPasswordPage() as unknown as Record<string, unknown>],
  ['useRegisterFirstAccountPage', () => useRegisterFirstAccountPage() as unknown as Record<string, unknown>],
  ['useDashboardPage', () => useDashboardPage() as unknown as Record<string, unknown>],
  ['useSimpleRecordViewPage', () => useSimpleRecordViewPage() as unknown as Record<string, unknown>],
]

describe('Page Composables', () => {
  test.each(page_composables)('%s は生成でき、state か handler を1つ以上返す', (_name, factory) => {
    const result = factory()
    expect(result).toBeDefined()
    expect(Object.keys(result).length).toBeGreaterThan(0)
  })
})

/** 右上に通知した（まだ消えていない）メッセージのコード */
function shown_message_codes(): Array<string> {
  return useGkillMessageFeed().feed_items.value.map((item) => item.code)
}

describe('useRegisterFirstAccountPage の登録が終わってから画面が移るまで', () => {
  test('プログレスを出し、右上に「準備中」を1回だけ通知する。移れなかったらプログレスを消す', () => {
    reset_feed_items()
    const page = useRegisterFirstAccountPage()
    expect(page.is_preparing.value).toBe(false)
    page.onUpdatedIsPreparing(true)
    expect(page.is_preparing.value).toBe(true)
    page.onUpdatedIsPreparing(false)
    expect(page.is_preparing.value).toBe(false)
    expect(shown_message_codes()).toEqual([GkillMessageCodes.now_preparing])
  })
})

describe('useLoginPage のログイン画面を隠す表示', () => {
  test('最初は隠しておき、requested_show_login_view が届いたら出す', () => {
    const page = useLoginPage()
    expect(page.is_loading.value).toBe(true)
    page.onRequestedShowLoginView()
    expect(page.is_loading.value).toBe(false)
  })
})

describe('useLoginPage のログイン成功後の遷移', () => {
  // デフォルト画面の Cookie は設定を取得したときにしか書かれない。そのブラウザで初めてログインしたときに
  // 設定を取らずに Cookie を読むと、設定に関係なく rykv へ飛ぶ（新しいアカウントとサンプルが
  // 記録ビューから始まらない。ADR-0423）。設定を取得してから Cookie を読むことを固定する
  test('設定を取得してデフォルト画面の Cookie を書いてから、その画面へ遷移する', async () => {
    vi.useFakeTimers()
    try {
      let cookie_default_page = ''
      const api = {
        set_session_id: vi.fn(),
        get_application_config: vi.fn(async () => {
          cookie_default_page = 'simple_record_view'
          return { application_config: {}, messages: [], errors: [] }
        }),
        get_default_page_from_cookie: vi.fn(() => cookie_default_page === '' ? 'rykv' : cookie_default_page),
      }
      vi.mocked(GkillAPI.get_instance).mockReturnValue(api as unknown as ReturnType<typeof GkillAPI.get_instance>)
      vi.mocked(router.replace).mockClear()

      const page = useLoginPage()
      page.onRequestedShowLoginView()
      page.onSuccessedLogin('session-1')
      // 移るまで1秒以上あるので、プログレスを出し、右上に「準備中」を通知しておく
      expect(page.is_loading.value).toBe(true)
      expect(shown_message_codes()).toContain(GkillMessageCodes.now_preparing)
      await vi.advanceTimersByTimeAsync(2000)

      expect(api.get_application_config).toHaveBeenCalledTimes(1)
      expect(router.replace).toHaveBeenCalledWith('/simple_record_view')
    } finally {
      vi.useRealTimers()
    }
  })

  test('画面を移れなかったときは、ログイン画面を作り直す', async () => {
    vi.useFakeTimers()
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined)
    try {
      vi.mocked(GkillAPI.get_instance).mockReturnValue({
        set_session_id: vi.fn(),
        get_application_config: vi.fn(async () => ({ application_config: {}, messages: [], errors: [] })),
        get_default_page_from_cookie: vi.fn(() => 'rykv'),
      } as unknown as ReturnType<typeof GkillAPI.get_instance>)
      vi.mocked(router.replace).mockRejectedValueOnce(new Error('failed to load page'))

      const page = useLoginPage()
      const login_view_key = page.login_view_key.value
      page.onSuccessedLogin('session-1')
      await vi.advanceTimersByTimeAsync(2000)

      // 作り直さないと、ログインのボタンが押せないまま残る（問い合わせ中のフラグは成功後に戻さない）
      expect(page.login_view_key.value).not.toBe(login_view_key)
    } finally {
      warn.mockRestore()
      vi.useRealTimers()
    }
  })
})
