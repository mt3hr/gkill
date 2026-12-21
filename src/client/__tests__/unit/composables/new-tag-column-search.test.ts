/**
 * 「利用者がその場で作ったタグを、開いている列の検索条件へ足す」処理の接続を
 * rykv / mi の**両方のビューに対して**確かめる。
 *
 * コンポーザブル単体の試験は registered-tag-column-filter.test.ts が持っているので、
 * ここが見るのは接続そのもの ―― 判定が emit より前に行われること、
 * 条件を足した列を再検索しないこと（ADR-0424）、条件が localStorage へ保存されること、
 * フォーカス列ならサイドバーの focused_query も新しい条件へ揃うこと。
 *
 * rykv と mi はコピー由来の対称実装なので、片方だけ接続が抜けても
 * 「rykvでは残るが mi では消える」という気付きにくいズレになる。
 */
import { describe, test, expect, vi, beforeEach } from 'vitest'
import { nextTick } from 'vue'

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
  new_reload_batch: vi.fn(() => 12345),
  refresh_kyou: vi.fn().mockResolvedValue(null),
  refresh_kyou_in_list: vi.fn().mockResolvedValue(undefined),
}))

// GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の循環importがあるため、
// 本番同様に gkill-api を先に評価させる
import '@/classes/api/gkill-api'
import { useRykvColumns } from '@/classes/use-rykv-columns'
import { useMiColumns } from '@/classes/use-mi-columns'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { Tag } from '@/classes/datas/tag'
import {
  createColumnViewMockApi,
  makeViewApplicationConfig,
  setupColumns,
  flushAsync,
} from '../../helpers/rykv-mi-harness'

/** タグツリーに「既知タグ」だけがある状態 */
function make_tag_struct(): unknown {
  return {
    key: '__root__',
    name: '',
    tag_name: '',
    is_dir: true,
    children: [
      { key: '既知タグ', name: '既知タグ', tag_name: '既知タグ', children: null },
    ],
  }
}

function make_tag(tag_name: string): Tag {
  const tag = new Tag()
  tag.tag = tag_name
  return tag
}

/** タグで絞っている列。デフォルトクエリが「絞らない」を具体的なタグの一覧にした状態を再現する */
function make_tag_filtered_query(query_id: string, tags: Array<string> | null, tags_and = false): FindKyouQuery {
  const query = new FindKyouQuery()
  query.query_id = query_id
  query.tags = tags
  query.tags_and = tags_and
  query.reps = null
  return query
}

interface ColumnViewUnderTest {
  querys: { value: Array<FindKyouQuery> }
  match_kyous_list: { value: Array<Array<unknown>> }
  focused_query: { value: FindKyouQuery }
  focused_column_index: { value: number }
  crudRelayHandlers: { registered_tag: (tag: Tag) => void }
  note_saved_tag_names: (tag_names: Array<string>) => void
}

interface ViewCase {
  name: string
  saved_querys_key: 'set_saved_rykv_find_kyou_querys' | 'set_saved_mi_find_kyou_querys'
  create: (emits: (event: string, ...args: unknown[]) => void) => {
    api: ReturnType<typeof createColumnViewMockApi>['api']
    pending_get_kyous: ReturnType<typeof createColumnViewMockApi>['pending_get_kyous']
    view: ColumnViewUnderTest
  }
}

const view_cases: ViewCase[] = [
  {
    name: 'useRykvColumns',
    saved_querys_key: 'set_saved_rykv_find_kyou_querys',
    create: (emits_spy) => {
      const { api, pending_get_kyous } = createColumnViewMockApi()
      const props = {
        gkill_api: api,
        application_config: makeViewApplicationConfig({ tag_struct: make_tag_struct() }),
        app_title_bar_height: 50,
        app_content_height: 600,
        app_content_width: 800,
      } as unknown as Parameters<typeof useRykvColumns>[0]['props']
      const emits = emits_spy as unknown as Parameters<typeof useRykvColumns>[0]['emits']
      return { api, pending_get_kyous, view: useRykvColumns({ props, emits }) as unknown as ColumnViewUnderTest }
    },
  },
  {
    name: 'useMiColumns',
    saved_querys_key: 'set_saved_mi_find_kyou_querys',
    create: (emits_spy) => {
      const { api, pending_get_kyous } = createColumnViewMockApi()
      const props = {
        gkill_api: api,
        application_config: makeViewApplicationConfig({ tag_struct: make_tag_struct() }),
        app_title_bar_height: 50,
        app_content_height: 600,
        app_content_width: 800,
      } as unknown as Parameters<typeof useMiColumns>[0]['props']
      const emits = emits_spy as unknown as Parameters<typeof useMiColumns>[0]['emits']
      return { api, pending_get_kyous, view: useMiColumns({ props, emits }) as unknown as ColumnViewUnderTest }
    },
  },
]

describe.each(view_cases)('$name 新規タグの列条件への反映', ({ create, saved_querys_key }) => {
  let emits_spy: ReturnType<typeof vi.fn>

  beforeEach(() => {
    emits_spy = vi.fn()
  })

  test('未知タグを付けると、その列の tags へ足す。再検索はしない', async () => {
    const { pending_get_kyous, view } = create(emits_spy)
    setupColumns(view, [make_tag_filtered_query('col-a', ['no tags'])], [[]])

    view.crudRelayHandlers.registered_tag(make_tag('新タグ'))
    await nextTick()
    await flushAsync()

    expect(view.querys.value[0].tags).toEqual(['no tags', '新タグ'])
    // 目当ての記録は、このあと届く registered_kyou を使ってその場で差し込まれる
    expect(pending_get_kyous.length, '条件を足しただけで列を再検索している').toBe(0)
  })

  test('メモ帳の保存で付いた未知タグも、その列の tags へ足す。既知タグと重複は足さない', async () => {
    const { pending_get_kyous, view } = create(emits_spy)
    setupColumns(view, [make_tag_filtered_query('col-a', ['no tags'])], [[]])

    // メモ帳はタグを registered_tag で出さず、名前だけを渡す
    view.note_saved_tag_names(['新タグ', '既知タグ', '新タグ', ''])
    await nextTick()
    await flushAsync()

    expect(view.querys.value[0].tags).toEqual(['no tags', '新タグ'])
    expect(pending_get_kyous.length, '条件を足しただけで列を再検索している').toBe(0)
  })

  test('フォーカス列の条件を足したら、サイドバーの focused_query も新しい条件へ揃える', async () => {
    const { view } = create(emits_spy)
    setupColumns(view, [make_tag_filtered_query('col-a', ['no tags'])], [[]])

    view.crudRelayHandlers.registered_tag(make_tag('新タグ'))
    await nextTick()
    await flushAsync()

    // 古いまま残すと、次にサイドバーから検索したとき古い条件が列を上書きして、足したタグが消える
    expect(view.focused_query.value.query_id).toBe('col-a')
    expect(view.focused_query.value.tags).toEqual(['no tags', '新タグ'])
  })

  test('フォーカスしていない列だけを書き換えたら、focused_query は動かさない', async () => {
    const { view } = create(emits_spy)
    setupColumns(view, [
      make_tag_filtered_query('col-null', null),
      make_tag_filtered_query('col-or', ['no tags']),
    ], [[], []])

    view.crudRelayHandlers.registered_tag(make_tag('新タグ'))
    await nextTick()
    await flushAsync()

    expect(view.querys.value[1].tags).toEqual(['no tags', '新タグ'])
    expect(view.focused_query.value.query_id).toBe('col-null')
    expect(view.focused_query.value.tags).toBeNull()
  })

  test('列の同一性(query_id)は保たれる', async () => {
    const { view } = create(emits_spy)
    setupColumns(view, [make_tag_filtered_query('col-a', ['no tags'])], [[]])

    view.crudRelayHandlers.registered_tag(make_tag('新タグ'))
    await nextTick()
    await flushAsync()

    expect(view.querys.value[0].query_id).toBe('col-a')
  })

  test('新タグ入りの条件が保存される（再検索しないので自分で保存する）', async () => {
    const { api, view } = create(emits_spy)
    setupColumns(view, [make_tag_filtered_query('col-a', ['no tags'])], [[]])

    view.crudRelayHandlers.registered_tag(make_tag('新タグ'))
    await nextTick()
    await flushAsync()

    // 保存を忘れると、次回起動時だけ列の条件が古く戻り、足したタグの記録が消える
    const saved = api[saved_querys_key] as ReturnType<typeof vi.fn>
    expect(saved, '条件だけ書き換えて保存していない').toHaveBeenCalled()
    const last_saved = saved.mock.calls[saved.mock.calls.length - 1][0] as Array<FindKyouQuery>
    expect(last_saved[0].tags).toEqual(['no tags', '新タグ'])
  })

  test('既知のタグでは列も保存も動かない（利用者が外したチェックを尊重する）', async () => {
    const { api, pending_get_kyous, view } = create(emits_spy)
    setupColumns(view, [make_tag_filtered_query('col-a', ['no tags'])], [[]])

    view.crudRelayHandlers.registered_tag(make_tag('既知タグ'))
    await nextTick()
    await flushAsync()

    expect(view.querys.value[0].tags).toEqual(['no tags'])
    expect(pending_get_kyous.length).toBe(0)
    expect(api[saved_querys_key] as ReturnType<typeof vi.fn>).not.toHaveBeenCalled()
  })

  test('tags が null の列と tags_and の列は書き換えない', async () => {
    const { pending_get_kyous, view } = create(emits_spy)
    setupColumns(view, [
      make_tag_filtered_query('col-null', null),
      make_tag_filtered_query('col-and', ['no tags'], true),
      make_tag_filtered_query('col-or', ['no tags']),
    ], [[], [], []])

    view.crudRelayHandlers.registered_tag(make_tag('新タグ'))
    await nextTick()
    await flushAsync()

    expect(view.querys.value[0].tags).toBeNull()
    // AND 列に足すと ["no tags","新タグ"] の積が必ず空になり、列が丸ごと消える
    expect(view.querys.value[1].tags).toEqual(['no tags'])
    expect(view.querys.value[2].tags).toEqual(['no tags', '新タグ'])
    expect(pending_get_kyous.length).toBe(0)
  })

  test('親への registered_tag の中継は止めない（タグツリーの同期はそちらが行う）', async () => {
    const { view } = create(emits_spy)
    setupColumns(view, [make_tag_filtered_query('col-a', ['no tags'])], [[]])

    view.crudRelayHandlers.registered_tag(make_tag('新タグ'))
    await nextTick()
    await flushAsync()

    expect(emits_spy).toHaveBeenCalledWith('registered_tag', expect.objectContaining({ tag: '新タグ' }))
  })
})
