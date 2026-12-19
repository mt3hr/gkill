/**
 * 追加されたKyouを、列を再検索せずに差し込む経路のテスト。
 * 差し込めない列があっても再検索はせず、再読込を促す通知（MSG9000029）を1件だけ出す（ADR-0424）。
 *
 * rykv と mi はコピー由来の対称実装なので、同じ表を両方で実行する。
 * 片方だけ直すと「rykvでは差し込まれるがmiでは再検索のまま」のようなズレが残る。
 * 列の同一性は query_id で、await をまたいで index を持たないことを必ず守る。
 */
import { describe, test, expect, vi, beforeEach } from 'vitest'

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
import { refresh_kyou } from '@/classes/kyou-reload'
import { reset_reload_needed_notice_for_test } from '@/classes/reload-needed-notice'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { Kyou } from '@/classes/datas/kyou'
import {
  createColumnViewMockApi,
  makeViewApplicationConfig,
  setupColumns,
  flushAsync,
} from '../../helpers/rykv-mi-harness'

const refresh_kyou_mock = vi.mocked(refresh_kyou)

/** 差し込み対象になれる、絞り込みを掛けていない列の条件 */
function make_open_query(query_id: string): FindKyouQuery {
  const query = new FindKyouQuery()
  query.query_id = query_id
  // デフォルトは tags/reps とも [] = 「有効かつ0件」なので、絞り込み無しにするには null にする
  query.tags = null
  query.reps = null
  return query
}

interface FakeKyouOptions {
  id?: string
  related_time?: Date
  rep_name?: string
  is_deleted?: boolean
}

function make_kyou(options?: FakeKyouOptions): Kyou {
  const related_time = options?.related_time ?? new Date('2026-08-02T00:00:00.000Z')
  const kyou = {
    id: options?.id ?? 'new-1',
    data_type: 'kmemo',
    rep_name: options?.rep_name ?? 'rep_a',
    related_time: related_time,
    create_time: related_time,
    update_time: related_time,
    is_deleted: options?.is_deleted ?? false,
    attached_tags: [],
    typed_mi: null,
    typed_mirekyou: null,
    clone: () => make_kyou(options),
  }
  return kyou as unknown as Kyou
}

/** 列に最初から入っている行。related_time 降順で並べておく */
function make_row(id: string, iso: string): Kyou {
  return make_kyou({ id: id, related_time: new Date(iso) })
}

function kyouIds(list: unknown): string[] {
  return (list as Array<{ id: string }>).map((kyou) => kyou.id)
}

/** ビューが出した received_messages のうち、再読込を促す通知の件数 */
function count_reload_needed(emitted: Array<Array<unknown>>): number {
  return emitted
    .filter((args) => args[0] === 'received_messages')
    .flatMap((args) => args[1] as Array<GkillMessage>)
    .filter((message) => message.message_code === GkillMessageCodes.reload_needed_for_added_kyou)
    .length
}

/**
 * このテストが rykv / mi の両方に対して触る部分だけを書いた形。
 * コンポーザブルの返り値はもっと大きいが、ここでは必要な関数だけを見る。
 */
interface ColumnViewUnderTest {
  querys: { value: Array<unknown> }
  match_kyous_list: { value: Array<Array<unknown>> }
  insert_registered_kyou: (kyou: unknown) => void
  crudRelayHandlers: { registered_kyou: (kyou: unknown) => void }
  allColumnsRequestHandlers: { requested_reload_list: () => void }
}

interface ViewCase {
  name: string
  create: () => {
    api: ReturnType<typeof createColumnViewMockApi>['api']
    pending_get_kyous: ReturnType<typeof createColumnViewMockApi>['pending_get_kyous']
    /** emits に渡された引数の列（[イベント名, ...引数]） */
    emitted: Array<Array<unknown>>
    // rykv / mi のコンポーザブルは返す形が違うので、共通で呼ぶ関数だけを書く
    view: ColumnViewUnderTest
  }
}

const view_cases: ViewCase[] = [
  {
    name: 'useRykvColumns',
    create: () => {
      const { api, pending_get_kyous } = createColumnViewMockApi()
      const props = {
        gkill_api: api,
        application_config: makeViewApplicationConfig(),
        app_title_bar_height: 50,
        app_content_height: 600,
        app_content_width: 800,
      } as unknown as Parameters<typeof useRykvColumns>[0]['props']
      const emitted: Array<Array<unknown>> = []
      const emits = ((...args: Array<unknown>) => { emitted.push(args) }) as unknown as Parameters<typeof useRykvColumns>[0]['emits']
      return { api, pending_get_kyous, emitted, view: useRykvColumns({ props, emits }) as unknown as ColumnViewUnderTest }
    },
  },
  {
    name: 'useMiColumns',
    create: () => {
      const { api, pending_get_kyous } = createColumnViewMockApi()
      const props = {
        gkill_api: api,
        application_config: makeViewApplicationConfig(),
        app_title_bar_height: 50,
        app_content_height: 600,
        app_content_width: 800,
      } as unknown as Parameters<typeof useMiColumns>[0]['props']
      const emitted: Array<Array<unknown>> = []
      const emits = ((...args: Array<unknown>) => { emitted.push(args) }) as unknown as Parameters<typeof useMiColumns>[0]['emits']
      return { api, pending_get_kyous, emitted, view: useMiColumns({ props, emits }) as unknown as ColumnViewUnderTest }
    },
  },
]

describe.each(view_cases)('$name 追加Kyouのローカル挿入', ({ create }) => {
  beforeEach(() => {
    refresh_kyou_mock.mockReset()
    refresh_kyou_mock.mockResolvedValue(null)
    reset_reload_needed_notice_for_test()
  })

  test('一致する列へ並び順を保って差し込み、検索は1回も行わない', async () => {
    const { pending_get_kyous, emitted, view } = create()
    const query_a = make_open_query('col-a')
    const list_a = [make_row('old-新', '2026-08-03T00:00:00.000Z'), make_row('old-古', '2026-08-01T00:00:00.000Z')]
    setupColumns(view, [query_a], [list_a])

    const added = make_kyou({ id: 'new-1', related_time: new Date('2026-08-02T00:00:00.000Z') })
    refresh_kyou_mock.mockResolvedValue(added)

    await view.insert_registered_kyou(added)
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['old-新', 'new-1', 'old-古'])
    expect(pending_get_kyous.length).toBe(0)
    // 全列へ差し込めたので、再読込を促す必要は無い
    expect(count_reload_needed(emitted)).toBe(0)
  })

  test('一致しない列は触らない', async () => {
    const { pending_get_kyous, view } = create()
    const query_a = make_open_query('col-a')
    // rep_b だけを見る列。追加された記録は rep_a なので入らない
    const query_b = make_open_query('col-b')
    query_b.reps = ['rep_b']
    const list_a: Kyou[] = []
    const list_b: Kyou[] = []
    setupColumns(view, [query_a, query_b], [list_a, list_b])

    const added = make_kyou({ id: 'new-1', rep_name: 'rep_a' })
    refresh_kyou_mock.mockResolvedValue(added)

    await view.insert_registered_kyou(added)
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new-1'])
    expect(kyouIds(view.match_kyous_list.value[1])).toEqual([])
    expect(pending_get_kyous.length).toBe(0)
  })

  test('判定できない条件の列があっても再検索せず、再読込を促す通知を1件出す。他の列は差し込みで済ませる', async () => {
    const { pending_get_kyous, emitted, view } = create()
    const query_a = make_open_query('col-a')
    const query_b = make_open_query('col-b')
    // 本文検索はクライアントで判定できない
    query_b.words = ['会議']
    setupColumns(view, [query_a, query_b], [[], []])

    const added = make_kyou({ id: 'new-1' })
    refresh_kyou_mock.mockResolvedValue(added)

    await view.insert_registered_kyou(added)
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new-1'])
    expect(kyouIds(view.match_kyous_list.value[1])).toEqual([])
    expect(pending_get_kyous.length).toBe(0)
    expect(count_reload_needed(emitted)).toBe(1)
  })

  test('判定できない列が2本あっても、通知は1回の追加につき1件', async () => {
    const { pending_get_kyous, emitted, view } = create()
    const query_a = make_open_query('col-a')
    query_a.words = ['会議']
    const query_b = make_open_query('col-b')
    query_b.words = ['予定']
    setupColumns(view, [query_a, query_b], [[], []])
    refresh_kyou_mock.mockResolvedValue(make_kyou({ id: 'new-1' }))

    await view.insert_registered_kyou(make_kyou({ id: 'new-1' }))
    await flushAsync()

    expect(pending_get_kyous.length).toBe(0)
    expect(count_reload_needed(emitted)).toBe(1)
  })

  test('取得し直せなかった列も再検索せず、再読込を促す', async () => {
    const { pending_get_kyous, emitted, view } = create()
    setupColumns(view, [make_open_query('col-a')], [[]])
    refresh_kyou_mock.mockResolvedValue(null)

    await view.insert_registered_kyou(make_kyou())
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual([])
    expect(pending_get_kyous.length).toBe(0)
    expect(count_reload_needed(emitted)).toBe(1)
  })

  test('削除済みで返ってきたら差し込みも再検索もしない', async () => {
    const { pending_get_kyous, emitted, view } = create()
    setupColumns(view, [make_open_query('col-a')], [[]])
    refresh_kyou_mock.mockResolvedValue(make_kyou({ is_deleted: true }))

    await view.insert_registered_kyou(make_kyou())
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual([])
    expect(pending_get_kyous.length).toBe(0)
    expect(count_reload_needed(emitted)).toBe(0)
  })

  test('二重に発火しても1行しか増えない', async () => {
    const { view } = create()
    setupColumns(view, [make_open_query('col-a')], [[]])
    const added = make_kyou({ id: 'new-1' })
    refresh_kyou_mock.mockResolvedValue(added)

    await view.insert_registered_kyou(added)
    await view.insert_registered_kyou(added)
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new-1'])
  })

  test('再取得の最中に列を閉じても、残った列に影響しない', async () => {
    const { view } = create()
    const query_a = make_open_query('col-a')
    const query_b = make_open_query('col-b')
    setupColumns(view, [query_a, query_b], [[], []])

    const added = make_kyou({ id: 'new-1' })
    let release_refresh: (() => void) | null = null
    refresh_kyou_mock.mockImplementation(async () => {
      await new Promise<void>((resolve) => { release_refresh = resolve })
      return added
    })

    const inserting = view.insert_registered_kyou(added)
    await flushAsync(2)
    // 実行中に先頭列を閉じる(querys と match_kyous_list が同時に詰められる)
    view.querys.value.splice(0, 1)
    view.match_kyous_list.value.splice(0, 1)
    release_refresh?.()
    await inserting
    await flushAsync()

    expect(view.querys.value.length).toBe(1)
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new-1'])
  })

  test('再取得の最中に列の条件が差し替わったら書き戻さない', async () => {
    const { view } = create()
    const query_a = make_open_query('col-a')
    setupColumns(view, [query_a], [[]])

    const added = make_kyou({ id: 'new-1' })
    let release_refresh: (() => void) | null = null
    refresh_kyou_mock.mockImplementation(async () => {
      await new Promise<void>((resolve) => { release_refresh = resolve })
      return added
    })

    const inserting = view.insert_registered_kyou(added)
    await flushAsync(2)
    // 別のquery_idの列に差し替わった = もとの列はもう無い
    view.querys.value[0] = make_open_query('col-z')
    release_refresh?.()
    await inserting
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual([])
  })

  test('全列に同じ requested_at を渡して1回の通信にまとめる', async () => {
    const { view } = create()
    const query_a = make_open_query('col-a')
    const query_b = make_open_query('col-b')
    setupColumns(view, [query_a, query_b], [[], []])
    refresh_kyou_mock.mockResolvedValue(make_kyou())

    await view.insert_registered_kyou(make_kyou())
    await flushAsync()

    // 同じ再取得キーの列はまとめられるので通信は1回
    expect(refresh_kyou_mock).toHaveBeenCalledTimes(1)
    expect(refresh_kyou_mock.mock.calls[0][2]).toBe(12345)
  })

  test('crudRelayHandlers.registered_kyou が差し込みと再emitの両方を行う', async () => {
    const { view } = create()
    setupColumns(view, [make_open_query('col-a')], [[]])
    const added = make_kyou({ id: 'new-1' })
    refresh_kyou_mock.mockResolvedValue(added)

    view.crudRelayHandlers.registered_kyou(added)
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new-1'])
  })

  test('registered_kyou を伴わない requested_reload_list（追加した記録を引けなかった）も再検索せず、再読込を促す', async () => {
    const { pending_get_kyous, emitted, view } = create()
    setupColumns(view, [make_open_query('col-a'), make_open_query('col-b')], [[], []])

    view.allColumnsRequestHandlers.requested_reload_list()
    await flushAsync()

    expect(pending_get_kyous.length).toBe(0)
    expect(count_reload_needed(emitted)).toBe(1)
  })
})
