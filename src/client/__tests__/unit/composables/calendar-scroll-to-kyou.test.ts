/**
 * 件数カレンダーの「カレンダー表示」で記録を押したとき、フォーカス列をその記録まで送る処理の接続を
 * rykv / mi の**両方の列**で確かめる（onCalendarRequestedScrollToKyou）。
 *
 * 送り方は一覧の既存の scroll_to_kyou（id で行を探して scrollToIndex）。
 * カレンダーが渡すのは focused_kyous_list（= フォーカス列の配列）の行なので、送る先はフォーカス列だけ。
 * 別の列を送ると、その列には同じ記録が無いか、あっても見ている列が動かない（エラーも出ない）。
 * rykv と mi はコピー由来の対称実装なので、片方だけ接続が抜けても気付きにくい。
 */
import { describe, test, expect, vi } from 'vitest'

vi.mock('@/i18n', () => ({
  default: { global: { t: (key: string) => key, locale: 'ja' } },
  i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/router', () => ({ default: { replace: vi.fn(), push: vi.fn() } }))
vi.mock('@/classes/delete-gkill-cache', () => ({
  default: vi.fn().mockResolvedValue(undefined),
  delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_all_tag_names_cache: vi.fn().mockResolvedValue(undefined),
  delete_gkill_attached_datas_cache: vi.fn().mockResolvedValue(undefined),
}))
vi.mock('@/classes/use-dialog-history-stack', () => ({
  reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))
vi.mock('@/classes/use-scoped-enter-for-kftl', () => ({ useScopedEnterForKFTL: vi.fn() }))
vi.mock('@/classes/use-scoped-ctrl-v-for-clipboard', () => ({ useScopedCtrlVForClipboard: vi.fn() }))
vi.mock('@/classes/kyou-reload', () => ({
  build_mi_reload_query: vi.fn((query: unknown) => query),
  new_reload_batch: vi.fn(() => 0),
  refresh_kyou: vi.fn().mockResolvedValue(null),
  refresh_kyou_in_list: vi.fn().mockResolvedValue(undefined),
}))

// GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の循環importがあるため、
// 本番同様に gkill-api を先に評価させる
import '@/classes/api/gkill-api'
import { useRykvColumns } from '@/classes/use-rykv-columns'
import { useMiColumns } from '@/classes/use-mi-columns'
import type { Kyou } from '@/classes/datas/kyou'
import {
  createColumnViewMockApi,
  makeColumnQuery,
  makeViewApplicationConfig,
  setupColumns,
  flushAsync,
  type ColumnViewLike,
} from '../../helpers/rykv-mi-harness'

interface ColumnViewUnderTest extends ColumnViewLike {
  onCalendarRequestedScrollToKyou: (kyou: Kyou) => void
}

function make_props(api: unknown): Record<string, unknown> {
  return {
    gkill_api: api,
    application_config: makeViewApplicationConfig(),
    app_title_bar_height: 50,
    app_content_height: 600,
    app_content_width: 800,
  }
}

const noop_emits = () => { }

const view_cases: Array<{ name: string, create: () => ColumnViewUnderTest }> = [
  {
    name: 'useRykvColumns',
    create: () => {
      const { api } = createColumnViewMockApi()
      return useRykvColumns({
        props: make_props(api) as unknown as Parameters<typeof useRykvColumns>[0]['props'],
        emits: noop_emits as unknown as Parameters<typeof useRykvColumns>[0]['emits'],
      }) as unknown as ColumnViewUnderTest
    },
  },
  {
    name: 'useMiColumns',
    create: () => {
      const { api } = createColumnViewMockApi()
      return useMiColumns({
        props: make_props(api) as unknown as Parameters<typeof useMiColumns>[0]['props'],
        emits: noop_emits as unknown as Parameters<typeof useMiColumns>[0]['emits'],
      }) as unknown as ColumnViewUnderTest
    },
  },
]

function make_kyou(id: string): Kyou {
  return { id, data_type: 'kmemo', related_time: new Date(2026, 10, 15, 9, 0, 0) } as unknown as Kyou
}

describe.each(view_cases)('$name カレンダーで押した記録まで列を送る', ({ create }) => {
  test('フォーカス列の一覧の scroll_to_kyou へ、押した記録をそのまま渡す', async () => {
    const view = create()
    const kyou = make_kyou('k1')
    const fakes = setupColumns(view, [makeColumnQuery('col-a'), makeColumnQuery('col-b')], [[], [kyou]])
    view.focused_column_index.value = 1
    await flushAsync()

    view.onCalendarRequestedScrollToKyou(kyou)

    expect(fakes.get('col-b')!.scroll_to_kyou).toHaveBeenCalledTimes(1)
    expect(fakes.get('col-b')!.scroll_to_kyou.mock.calls[0][0]).toBe(kyou)
    expect(fakes.get('col-a')!.scroll_to_kyou, 'フォーカスしていない列は動かさない').not.toHaveBeenCalled()
  })

  test('初期化が終わる前は何もしない（列の一覧がまだ無い）', async () => {
    const view = create()
    const kyou = make_kyou('k1')
    const fakes = setupColumns(view, [makeColumnQuery('col-a')], [[kyou]])
    view.inited.value = false
    await flushAsync()

    view.onCalendarRequestedScrollToKyou(kyou)

    expect(fakes.get('col-a')!.scroll_to_kyou).not.toHaveBeenCalled()
  })
})
