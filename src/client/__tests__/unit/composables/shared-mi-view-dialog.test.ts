/**
 * useSharedMiView のダイアログまわり。
 *
 * 共有ページも rykv / mi / dashboard と同じ RykvDialogHost を持つ。開いた直後の再取得は
 * id キーの「再取得中」表示を一覧の行にも出すので、開くたびに親の一覧が読み込み中に
 * 見えていた（2026-09-14 修正）。4画面のうちここだけテストが無かったので固定する。
 */
import { describe, expect, test, vi } from 'vitest'
import { nextTick } from 'vue'

vi.mock('@/i18n', () => ({
  default: { global: { t: (key: string) => key, locale: 'ja' } },
  i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/classes/kyou-reload', () => ({
  new_reload_batch: vi.fn(() => 0),
  refresh_kyou: vi.fn().mockResolvedValue(null),
  refresh_kyou_in_list: vi.fn().mockResolvedValue(undefined),
}))

// GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の循環importがあるため、
// 本番同様に gkill-api を先に評価させる
import '@/classes/api/gkill-api'
import { refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import { useSharedMiView } from '@/classes/use-shared-mi-view'
import type { Kyou } from '@/classes/datas/kyou'

async function flush(): Promise<void> {
  for (let i = 0; i < 10; i++) {
    await Promise.resolve()
  }
}

function build(api_overrides: Record<string, unknown> = {}) {
  const api = {
    generate_uuid: vi.fn(() => 'dialog-1'),
    delete_updated_gkill_caches: vi.fn().mockResolvedValue(undefined),
    get_kyous: vi.fn().mockResolvedValue({ kyous: [], messages: [], errors: [] }),
    ...api_overrides,
  }
  const emits = vi.fn()
  const view = useSharedMiView({
    props: { gkill_api: api, share_title: '共有', app_content_height: 600 } as never,
    emits: emits as never,
  })
  return { api, emits, view }
}

describe('useSharedMiView ダイアログ', () => {
  test('開いた直後には取得し直さず、開いた時点の Kyou をそのまま出す', async () => {
    const { view } = build()
    await flush()
    vi.mocked(refresh_kyou).mockClear()
    vi.mocked(refresh_kyou_in_list).mockClear()
    const kyou = { id: 'kyou-1', clone: () => ({ id: 'kyou-1' }) } as unknown as Kyou

    view.open_rykv_dialog('kyou', kyou)
    await flush()

    expect(vi.mocked(refresh_kyou)).not.toHaveBeenCalled()
    expect(vi.mocked(refresh_kyou_in_list)).not.toHaveBeenCalled()
    expect(view.opened_dialogs.value).toHaveLength(1)
    expect(view.opened_dialogs.value[0].kyou.id).toBe('kyou-1')
    expect(view.opened_dialogs.value[0].kind).toBe('kyou')
  })

  test('closed で該当ダイアログだけ閉じる', async () => {
    const { api, view } = build()
    await flush()
    api.generate_uuid.mockReturnValueOnce('dialog-1').mockReturnValueOnce('dialog-2')
    view.open_rykv_dialog('kyou', { id: 'kyou-1', clone: () => ({ id: 'kyou-1' }) } as unknown as Kyou)
    view.open_rykv_dialog('add_tag', { id: 'kyou-2', clone: () => ({ id: 'kyou-2' }) } as unknown as Kyou)
    expect(view.opened_dialogs.value).toHaveLength(2)

    view.close_rykv_dialog('dialog-1')

    expect(view.opened_dialogs.value.map(dialog => dialog.id)).toEqual(['dialog-2'])
  })
})

/**
 * 件数カレンダーで日を押したときの一覧のスクロール。
 * 以前は、押した日より後の予定が無いと null のまま scroll_to_kyou へ渡し、
 * 画面に「予期しないエラー」（ERR900101）が出ていた。
 */
describe('useSharedMiView 押した日へのスクロール', () => {
  const kyou_1 = { id: 'kyou-1', related_time: new Date(2024, 0, 1, 10, 0, 0) } as unknown as Kyou
  const kyou_2 = { id: 'kyou-2', related_time: new Date(2024, 0, 5, 10, 0, 0) } as unknown as Kyou

  async function focus(kyous: Kyou[], time: Date) {
    const { view } = build()
    await flush()
    const scroll_to_kyou = vi.fn()
    view.kyou_list_view.value = { scroll_to_kyou }
    view.match_kyous.value = kyous
    view.focused_time.value = time
    await nextTick()
    return scroll_to_kyou
  }

  test('押した日以降の最初の予定へ移る', async () => {
    const scroll_to_kyou = await focus([kyou_1, kyou_2], new Date(2024, 0, 3))
    expect(scroll_to_kyou).toHaveBeenCalledTimes(1)
    expect(scroll_to_kyou.mock.calls[0][0].id).toBe('kyou-2')
  })

  test('最後の予定より後の日を押しても、一覧の位置を変えない', async () => {
    const scroll_to_kyou = await focus([kyou_1, kyou_2], new Date(2099, 0, 1))
    expect(scroll_to_kyou).not.toHaveBeenCalled()
  })

  test('予定が1件も無いときも何もしない', async () => {
    const scroll_to_kyou = await focus([], new Date(2099, 0, 1))
    expect(scroll_to_kyou).not.toHaveBeenCalled()
  })
})

describe('useSharedMiView 読み込みの失敗', () => {
  test('取得に失敗しても、読み込み中の表示を残さない', async () => {
    const console_error = vi.spyOn(console, 'error').mockImplementation(() => { })
    const failure = new Error('load failed')
    const { view } = build({ get_kyous: vi.fn().mockRejectedValue(failure) })
    await flush()
    await nextTick()
    await flush()
    expect(view.is_loading.value).toBe(false)
    expect(console_error).toHaveBeenCalledWith(failure)
    console_error.mockRestore()
  })
})
