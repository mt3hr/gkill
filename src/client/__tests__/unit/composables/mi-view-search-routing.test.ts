/**
 * useMiColumns の「列(ボード)×検索」ルーティングのテスト。
 * rykv-view-search-routing.test.ts と対になる(実装がコピー由来の対称実装のため、
 * 修正が片側にしか入っていないとここで失敗する)。
 * mi固有: カレンダー(focused_kyous_list)に別の列の結果が混ざらないことと open_or_focus_board の一致判定。
 */
import { describe, test, expect, vi } from 'vitest'
import { watch } from 'vue'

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
  new_reload_batch: vi.fn(() => 0),
  refresh_kyou: vi.fn().mockResolvedValue(null),
  refresh_kyou_in_list: vi.fn().mockResolvedValue(undefined),
}))

// GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の循環importがあるため、
// 本番同様に gkill-api を先に評価させる(mi-re-kyou-view.test.ts と同じ事情)
import '@/classes/api/gkill-api'
import { useMiColumns } from '@/classes/use-mi-columns'
import { refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import type { MiColumnsViewProps } from '@/pages/views/mi-columns-view-props'
import type { MiColumnsViewEmits } from '@/pages/views/mi-columns-view-emits'
import type { Kyou } from '@/classes/datas/kyou'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { MiSortType } from '@/classes/api/find_query/mi-sort-type'
import {
  createColumnViewMockApi,
  makeColumnQuery,
  makeColumnViewProps,
  finish_application_config_load,
  setupColumns,
  flushAsync,
} from '../../helpers/rykv-mi-harness'

const noop_emits = (() => { }) as unknown as MiColumnsViewEmits

function kyous(ids: string[]): Kyou[] {
  return ids.map((id) => ({ id })) as unknown as Kyou[]
}

function kyouIds(list: unknown): string[] {
  return (list as Array<{ id: string }>).map((kyou) => kyou.id)
}

function makeBoardColumnQuery(query_id: string, board_name: string): FindKyouQuery {
  const query = makeColumnQuery(query_id)
  // 非null=ボード絞り込みあり（null=「すべて」。use_mi_board_name フラグは全廃済み）
  query.mi_board_name = board_name
  return query
}

function createView(config_overrides: Record<string, unknown> = {}) {
  const { api, pending_get_kyous } = createColumnViewMockApi()
  const raw_props = makeColumnViewProps(api, config_overrides)
  const props = raw_props as unknown as MiColumnsViewProps
  const view = useMiColumns({ props, emits: noop_emits })
  // init() は application_config.is_loaded の watch で起動する
  const start_init = () => finish_application_config_load(raw_props)
  return { api, pending_get_kyous, view, start_init }
}

describe('useMiColumns 列(ボード)×検索ルーティング', () => {
  test('別列の検索は自列にだけ書き、focused_queryを乗っ取らない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeBoardColumnQuery('col-b', 'board-b')
    const list_a = kyous(['a1'])
    setupColumns(view, [query_a, query_b], [list_a, []])

    view.reload_list(1)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(1)

    pending_get_kyous[0].resolve({ kyous: kyous(['b1', 'b2']), messages: [], errors: [] })
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['a1'])
    expect(kyouIds(view.match_kyous_list.value[1])).toEqual(['b1', 'b2'])
    expect(view.focused_column_index.value).toBe(0)
    expect(view.focused_query.value.query_id).toBe('col-a')
  })

  test('意味検索の「未作成」の件数は列ごとに持ち、検索し直すと入れ替わり、閉じると消える', async () => {
    const { pending_get_kyous, view } = createView()
    setupColumns(view, [makeColumnQuery('col-a'), makeColumnQuery('col-b')], [[], []])
    expect(view.focused_semantic_pending_count.value).toBe(0)

    view.reload_list(0)
    await flushAsync()
    view.reload_list(1)
    await flushAsync()
    pending_get_kyous[0].resolve({ kyous: kyous(['a1']), messages: [], errors: [], semantic_pending_count: 5 })
    // この欄を返さない古いサーバの応答
    pending_get_kyous[1].resolve({ kyous: kyous(['b1']), messages: [], errors: [] })
    await flushAsync()
    expect(view.focused_semantic_pending_count.value, 'フォーカス列の件数').toBe(5)

    view.onColumnClickedListView(1)
    await flushAsync()
    expect(view.focused_semantic_pending_count.value, '別の列の件数を出している').toBe(0)
    view.onColumnClickedListView(0)
    await flushAsync()

    view.reload_list(0)
    await flushAsync()
    expect(view.focused_semantic_pending_count.value, '前の検索の件数が残っている').toBe(0)
    pending_get_kyous[2].resolve({ kyous: kyous(['a1']), messages: [], errors: [], semantic_pending_count: 2 })
    await flushAsync()
    expect(view.focused_semantic_pending_count.value).toBe(2)

    await view.close_list_view(0)
    await flushAsync()
    expect(view.focused_semantic_pending_count.value, '閉じた列の件数が残っている').toBe(0)
  })

  test('同じ列の連続検索は、応答が逆順に届いても最後の検索が勝つ', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const fakes = setupColumns(view, [query_a], [[]])

    view.reload_list(0)
    view.reload_list(0)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(2)

    pending_get_kyous[1].resolve({ kyous: kyous(['new']), messages: [], errors: [] })
    await flushAsync()
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new'])

    pending_get_kyous[0].resolve({ kyous: kyous(['old']), messages: [], errors: [] })
    await flushAsync()
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new'])
    expect(fakes.get('col-a')!.get_is_loading()).toBe(false)
  })

  test('検索中に列を閉じると、遅れて届いた結果はどこにも書かれない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeBoardColumnQuery('col-b', 'board-b')
    const list_b = kyous(['b1'])
    setupColumns(view, [query_a, query_b], [kyous(['a1']), list_b])

    view.reload_list(0)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(1)

    await view.close_list_view(0)
    await flushAsync()

    pending_get_kyous[0].resolve({ kyous: kyous(['late']), messages: [], errors: [] })
    await flushAsync()

    expect(view.querys.value.length).toBe(1)
    expect(view.querys.value[0].query_id).toBe('col-b')
    expect(view.match_kyous_list.value.length).toBe(1)
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['b1'])
    expect(view.focused_query.value.query_id).toBe('col-b')
  })

  test('サイドバー編集はquery_idの由来列に書き戻され、query_idが重複しない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeBoardColumnQuery('col-b', 'board-b')
    setupColumns(view, [query_a, query_b], [[], []])

    // フォーカスは列0のまま、列1のquery_idを持つ編集が届く
    const edited = makeBoardColumnQuery('col-b', 'board-b')
    edited.keywords = 'edited'
    view.onSidebarUpdatedQuery(edited)
    await flushAsync()

    expect(view.querys.value[0].query_id).toBe('col-a')
    expect(view.querys.value[0].keywords).toBe('')
    expect(view.querys.value[1].query_id).toBe('col-b')
    expect(view.querys.value[1].keywords).toBe('edited')
    const ids = view.querys.value.map((query) => query.query_id)
    expect(new Set(ids).size).toBe(ids.length)

    pending_get_kyous[0].resolve({ kyous: kyous(['b-edited']), messages: [], errors: [] })
    await flushAsync()
    expect(kyouIds(view.match_kyous_list.value[1])).toEqual(['b-edited'])
    // 列0のボード名表示の元になるクエリが列1の条件で書き換えられていない（null=「すべて」のまま）
    expect(view.querys.value[0].mi_board_name).toBeNull()
  })

  test('存在しない列宛てのサイドバー編集は捨てられる', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    setupColumns(view, [query_a], [[]])

    const stray = makeColumnQuery('closed-column')
    view.onSidebarUpdatedQuery(stray)
    await flushAsync()

    expect(pending_get_kyous.length).toBe(0)
    expect(view.querys.value.map((query) => query.query_id)).toEqual(['col-a'])
  })

  test('フォーカス切り替え直後の機械的なサイドバー更新は1回だけ無視され、次の編集は通る', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeBoardColumnQuery('col-b', 'board-b')
    setupColumns(view, [query_a, query_b], [[], []])

    view.onColumnClickedListView(1)
    view.onSidebarUpdatedQuery(makeBoardColumnQuery('col-b', 'board-b'))
    expect(pending_get_kyous.length).toBe(0)

    await flushAsync()

    const edited = makeBoardColumnQuery('col-b', 'board-b')
    edited.keywords = 'user-edit'
    view.onSidebarUpdatedQuery(edited)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(1)
    expect(pending_get_kyous[0].req.query.keywords).toBe('user-edit')
  })

  test('init(hot reload OFF)後、focused_queryが列0の保存済み条件に同期される', async () => {
    // 同期しないと検索ボタンがサイドバーのデフォルト値から条件を組み、保存済み条件を上書きする
    // (miではボード絞り込みの列が「すべて」列に変わる)
    const { api, view, start_init } = createView({ rykv_hot_reload: false })
    const saved = makeBoardColumnQuery('saved-col', 'saved-board')
    api.get_saved_mi_find_kyou_querys.mockReturnValue([saved])
    view.query_editor_sidebar.value = { get_default_query: () => new FindKyouQuery() }

    start_init()
    await flushAsync()

    expect(view.inited.value).toBe(true)
    expect(view.focused_query.value.query_id).toBe('saved-col')
    expect(view.focused_query.value.mi_board_name).toBe('saved-board')
  })

  test('フォーカス列以外の検索完了はカレンダー(focused_kyous_list)を差し替えない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeBoardColumnQuery('col-b', 'board-b')
    const list_a = kyous(['a1'])
    setupColumns(view, [query_a, query_b], [list_a, []])
    view.is_show_kyou_count_calendar.value = true
    view.focused_kyous_list.value = list_a

    view.reload_list(1)
    await flushAsync()
    pending_get_kyous[0].resolve({ kyous: kyous(['b1']), messages: [], errors: [] })
    await flushAsync()

    expect(kyouIds(view.focused_kyous_list.value)).toEqual(['a1'])
  })

  test('検索ボタンはサイドバーの現在値で検索する(hot reload OFF)', async () => {
    const { pending_get_kyous, view } = createView({ rykv_hot_reload: false })
    const query_a = makeColumnQuery('col-a')
    setupColumns(view, [query_a], [[]])

    const generate_query = vi.fn((query_id: string) => {
      const query = makeColumnQuery(query_id)
      query.keywords = 'edited-in-sidebar'
      return query
    })
    view.query_editor_sidebar.value = { generate_query }

    view.onSidebarRequestedSearch(false)
    await flushAsync()

    expect(generate_query).toHaveBeenCalledWith('col-a')
    expect(pending_get_kyous.length).toBe(1)
    expect(pending_get_kyous[0].req.query.keywords).toBe('edited-in-sidebar')
    expect(view.querys.value[0].query_id).toBe('col-a')
  })

  // refresh_kyou は最初の await より前に実行中の一覧へ登録するので、列ごとの再取得を
  // 同じ tick で呼び出せば2列目以降が同じ通信にまとまる。1本ずつ await すると先に始めたものが
  // 終わって一覧から消えたあとに次が始まり、対象が載っている列の数だけフルの再取得が走る
  test('reload_kyouは列ごとの再取得を同じtickで全部呼び出す(1本ずつawaitしてまとめ損ねない)', async () => {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeBoardColumnQuery('col-b', 'board-b')
    setupColumns(view, [query_a, query_b], [kyous(['a1']), kyous(['a1', 'b1'])])

    // 1列目の再取得をずっと実行中にしておく。直列 await だと2列目が呼ばれない
    vi.mocked(refresh_kyou_in_list).mockImplementation((() => new Promise<void>(() => { })) as never)
    vi.mocked(refresh_kyou_in_list).mockClear()
    view.reload_kyou({ id: 'a1' } as unknown as Kyou)

    expect(vi.mocked(refresh_kyou_in_list)).toHaveBeenCalledTimes(2)
    const requested_ats = vi.mocked(refresh_kyou_in_list).mock.calls.map((call) => (call[2] as { requested_at: number }).requested_at)
    expect(requested_ats[0]).toBe(requested_ats[1])
  })

  // ここから5件は rykv-view-search-routing.test.ts の同名テストと対（理由の説明は向こうにある）
  test('検索は期間が広くても1回で取得する', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    // 以前は分割対象だった期間(数年)
    query_a.calendar_start_time = new Date('2020-01-01T00:00:00+09:00')
    query_a.calendar_end_time = new Date('2026-08-18T00:00:00+09:00')
    query_a.for_mi = true
    setupColumns(view, [query_a], [[]])

    view.reload_list(0)
    await flushAsync()
    expect(pending_get_kyous.length, '検索が分割されている').toBe(1)

    pending_get_kyous[0].resolve({ kyous: kyous(['new1', 'old1', 'old2']), messages: [], errors: [] })
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new1', 'old1', 'old2'])
    // 追加の検索は飛ばない
    expect(pending_get_kyous.length, '2回目の検索が飛んでいる').toBe(1)
  })

  test('検索中の列に部分的な結果を出さない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const fakes = setupColumns(view, [query_a], [kyous(['before1', 'before2'])])

    view.reload_list(0)
    await flushAsync()

    // 取得している間は列が空。古い行も途中の行も見せない
    expect(view.match_kyous_list.value[0].length, '検索中に行が残っている').toBe(0)
    expect(fakes.get('col-a')!.get_is_loading(), '検索中なのにスピナーが出ていない').toBe(true)

    pending_get_kyous[0].resolve({ kyous: kyous(['a', 'b']), messages: [], errors: [] })
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['a', 'b'])
    expect(fakes.get('col-a')!.get_is_loading()).toBe(false)
  })

  test('reload_kyouは列の再検索と交錯しても新しい結果を古いリストで上書きしない', async () => {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
    const list_a = kyous(['a1'])
    const list_b = kyous(['b1'])
    setupColumns(view, [query_a, query_b], [list_a, list_b])

    // reload_kyou は replace を渡さず、refresh_kyou_in_list のデフォルトの in-place splice に任せる。
    // 「遅れて届いたreload結果が新しい検索結果を上書きしない」という保証は、
    // 書き戻し先が**dispatch時点で保持した配列**であることから来る:
    // 列が再検索されると match_kyous_list[i] は別の配列に差し替わるので、
    // 保持していた配列はもう誰も見ておらず、そこへ書いても表示は変わらない。
    type RefreshCall = { list: Array<{ id: string }>; resolve: () => void }
    const pending_refreshes: Array<RefreshCall> = []
    vi.mocked(refresh_kyou_in_list).mockImplementation(((
      list: Array<{ id: string }>,
      _kyou: unknown,
      _options: unknown,
    ) =>
      new Promise<void>((resolve) => {
        pending_refreshes.push({ list, resolve })
      })) as never)

    // リアクティブなrefに入れた配列はProxy越しに見えるので、元の list_a ではなく
    // 列から取り直したものと比べる
    const dispatched_list_a = view.match_kyous_list.value[0]
    view.reload_kyou({ id: 'a1' } as unknown as Kyou)
    await flushAsync()
    // 全列ぶんが同じtickで dispatch される(a1を含まない列1は実実装ではno-op)
    expect(pending_refreshes.length).toBe(2)
    // dispatch時点の配列を保持していること(ここが保証の根拠)
    expect(pending_refreshes[0].list).toBe(dispatched_list_a)

    // 列0の検索が完了してリストが差し替わった状況
    view.match_kyous_list.value[0] = kyous(['fresh'])

    // 遅れて届いたreload結果は、保持していた古い配列へ書き戻される(＝表示は変わらない)
    pending_refreshes[0].list.splice(0, 1, { id: 'a1', refreshed: true } as never)
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['fresh'])
    pending_refreshes[0].resolve()
    pending_refreshes[1].resolve()
    await flushAsync()

    // 交錯しなければ、該当行だけが新しいインスタンスに差し替わる
    view.reload_kyou({ id: 'b1' } as unknown as Kyou)
    await flushAsync()
    expect(pending_refreshes.length).toBe(4)
    pending_refreshes[2].resolve()
    await flushAsync()
    // 交錯していない列は、保持した配列がそのまま現在の列なので反映される
    expect(pending_refreshes[3].list).toBe(view.match_kyous_list.value[1])
    pending_refreshes[3].list.splice(0, 1, { id: 'b1', refreshed: true } as never)
    expect(kyouIds(view.match_kyous_list.value[1])).toEqual(['b1'])
    expect((view.match_kyous_list.value[1][0] as { refreshed?: boolean }).refreshed).toBe(true)
    pending_refreshes[3].resolve()
  })

  test('reload_kyouは列の配列を作り直さない(focused_kyous_listのエイリアスが切れない)', async () => {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    const list_a = kyous(['a1', 'a2'])
    setupColumns(view, [query_a], [list_a])
    view.is_show_kyou_count_calendar.value = true
    view.focused_kyous_list.value = view.match_kyous_list.value[0]

    const before = view.match_kyous_list.value[0]

    vi.mocked(refresh_kyou_in_list).mockImplementation((async () => { }) as never)
    view.reload_kyou({ id: 'a1' } as unknown as Kyou)
    await flushAsync()

    expect(view.match_kyous_list.value[0]).toBe(before)
    expect(view.focused_kyous_list.value).toBe(view.match_kyous_list.value[0])
  })

  test('reload_kyou中に列を閉じても、残った列に別列の内容が書き込まれない', async () => {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
    const list_b = kyous(['b1'])
    setupColumns(view, [query_a, query_b], [kyous(['a1']), list_b])

    type RefreshCall = { list: Array<{ id: string }>; resolve: () => void }
    const pending_refreshes: Array<RefreshCall> = []
    vi.mocked(refresh_kyou_in_list).mockImplementation(((
      list: Array<{ id: string }>,
      _kyou: unknown,
      _options: unknown,
    ) =>
      new Promise<void>((resolve) => {
        pending_refreshes.push({ list, resolve })
      })) as never)

    view.reload_kyou({ id: 'a1' } as unknown as Kyou)
    await flushAsync()
    // 全列ぶんが同じtickで dispatch される(列1は実実装ではno-op)
    expect(pending_refreshes.length).toBe(2)

    // 列0(col-a)がreload中に閉じられ、indexがずれた状況
    await view.close_list_view(0)
    await flushAsync()

    // 遅れて届いたreload結果は閉じた列の配列へ書き戻されるので、残った列は無傷
    pending_refreshes[0].list.splice(0, 1, { id: 'a1', refreshed: true } as never)
    expect(view.match_kyous_list.value.length).toBe(1)
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['b1'])
    pending_refreshes[0].resolve()
    pending_refreshes[1].resolve()
  })

  // 一覧に出ている行ではなく、詳細とダイアログに出している1行。サーバは打刻を必ず開始の行で返すので、
  // そのまま差し替えると、終了を出していたダイアログの日時が開始の日時に変わる
  test('reload_kyou は、詳細とダイアログに出している打刻の「終了」を「開始」に変えない', async () => {
    const { view } = createView()
    setupColumns(view, [makeColumnQuery('col-a')], [[]])
    const start_time = new Date(2024, 0, 1, 9, 0, 0)
    const end_time = new Date(2024, 0, 1, 10, 0, 0)
    const make_timeis_row = (data_type: string, related_time: Date): Kyou => {
      const row = { id: 'timeis-1', data_type, related_time, typed_timeis: { start_time, end_time } }
      return { ...row, clone: () => make_timeis_row(data_type, related_time) } as unknown as Kyou
    }
    vi.mocked(refresh_kyou).mockImplementation(async () => make_timeis_row('timeis_start', start_time))
    view.focused_kyou.value = make_timeis_row('timeis_end', end_time)
    view.open_rykv_dialog('kyou', make_timeis_row('timeis_end', end_time))

    view.reload_kyou({ id: 'timeis-1' } as unknown as Kyou)
    await flushAsync()

    for (const row of [view.focused_kyou.value as Kyou, view.opened_dialogs.value[0].kyou]) {
      expect(row.data_type).toBe('timeis_end')
      expect(row.related_time).toEqual(end_time)
    }
    // 列に出ていない記録なので、Mi の条件を渡して取り直さない（渡すと打刻にも Mi の取得を送る）
    expect(vi.mocked(refresh_kyou).mock.calls.map((call) => call[1])).toEqual([undefined, undefined])
  })

  test('列を閉じたら最近傍の列にフォーカスが移る', async () => {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeBoardColumnQuery('col-b', 'board-b')
    const query_c = makeBoardColumnQuery('col-c', 'board-c')
    setupColumns(view, [query_a, query_b, query_c], [[], [], []])
    view.focused_column_index.value = 2
    view.focused_query.value = query_c

    await view.close_list_view(0)
    await flushAsync()

    expect(view.focused_column_index.value).toBe(1)
    expect(view.focused_query.value.query_id).toBe('col-c')
  })

  test('open_or_focus_board: ボード列は mi_board_name の null 判定で一致する', async () => {
    const { view } = createView()
    // 「すべて」列は mi_board_name === null で表す（ボード名の文字列一致だけだと
    // null(すべて)列を見つけられないので、null判定とボード名一致の2段階で判定される）
    const query_all = makeColumnQuery('col-all')
    const query_board = makeBoardColumnQuery('col-x', 'board-x')
    const list_x = kyous(['x1'])
    setupColumns(view, [query_all, query_board], [[], list_x])

    view.open_or_focus_board('board-x')
    expect(view.focused_column_index.value).toBe(1)
    // カレンダーへ渡すリストは累積push型ではなく参照差し替え
    expect(kyouIds(view.focused_kyous_list.value)).toEqual(['x1'])

    // 2回開いても累積しない
    view.open_or_focus_board('board-x')
    expect(kyouIds(view.focused_kyous_list.value)).toEqual(['x1'])

    // 「すべて」を表す特別な値はロケールに依存しないハードコード値(ツリーのノードが持つkeyと同じ)。
    // これはボード絞り込みのない列として扱う
    view.open_or_focus_board('すべて')
    expect(view.focused_column_index.value).toBe(0)
  })

  test('open_or_focus_board: 未知のボードは新しい列として末尾に追加される', async () => {
    const { view } = createView({ rykv_hot_reload: false })
    const query_a = makeColumnQuery('col-a')
    setupColumns(view, [query_a], [[]])
    view.query_editor_sidebar.value = {
      get_default_query: () => new FindKyouQuery(),
    }

    view.open_or_focus_board('board-new')
    await flushAsync()

    expect(view.querys.value.length).toBe(2)
    const added = view.querys.value[1]
    expect(added.mi_board_name, '新列はボード絞り込みあり(非null)').toBe('board-new')
    // 新列のquery_idは新しく発行され、既存列と重複しない
    const ids = view.querys.value.map((query) => query.query_id)
    expect(new Set(ids).size).toBe(ids.length)
    expect(view.focused_column_index.value).toBe(1)
  })

  test('フォーカス切替のflush中に届く機械的updated_queryは検索にならない(抑止のnextTick登録順回帰)', async () => {
    // rykv-view-search-routing.test.ts の同名テストと対。実物のサイドバーは
    // focused_query の props 同期(=ウォッチャflush中)から機械的な updated_query を
    // 発火するため、同期呼び出しでは「抑止解除がflushより先に走る」回帰を検出できない
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
    setupColumns(view, [query_a, query_b], [[], []])

    const stop = watch(() => view.focused_query.value, (new_query) => {
      // 最悪ケース(余分なイベントの条件が元とずれていて、deep_equals の比較でも防げない)を再現する
      const echo = makeColumnQuery(new_query.query_id)
      echo.keywords = 'mechanical-echo-drift'
      view.onSidebarUpdatedQuery(echo)
    })

    view.onColumnClickedListView(1)
    await flushAsync()
    expect(pending_get_kyous.length, '列クリックの直後に発生する余分なイベントが検索になってはいけない').toBe(0)

    // 次のユーザ編集は1回だけ検索になり、search()内のfocused_query差し替えで発生する余分なイベントも検索にならない
    const edited = makeColumnQuery('col-b')
    edited.keywords = 'user-edit'
    view.onSidebarUpdatedQuery(edited)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(1)
    expect(pending_get_kyous[0].req.query.keywords).toBe('user-edit')
    stop()
  })
})

/**
 * 件数カレンダーで日を押したときの列のスクロール（共有の mi 画面は shared-mi-view-dialog.test.ts）。
 * 以前は、押した日より後の記録が列に無いと null のまま scroll_to_kyou へ渡し、
 * 画面に「予期しないエラー」（ERR900101）が出ていた。
 */
describe('useMiColumns 押した日へのスクロール', () => {
  const list = [
    { id: 'a1', data_type: 'mi_start', related_time: new Date(2024, 0, 1, 10, 0, 0) },
    { id: 'a2', data_type: 'mi_start', related_time: new Date(2024, 0, 5, 10, 0, 0) },
  ] as unknown as Kyou[]

  async function focus(time: Date) {
    const { view } = createView()
    const fakes = setupColumns(view, [makeColumnQuery('col-a')], [list])
    view.focused_kyous_list.value = list
    view.onRequestedFocusTime(time)
    await flushAsync()
    return fakes.get('col-a')!.scroll_to_kyou
  }

  test('押した日以降の最初の記録へ移る', async () => {
    const scroll_to_kyou = await focus(new Date(2024, 0, 3))
    expect(scroll_to_kyou).toHaveBeenCalledTimes(1)
    expect(scroll_to_kyou.mock.calls[0][0].id).toBe('a2')
  })

  // 期限順の列では、期限の無いタスクは末尾に並び、日時は作成日時になる。期限の日付として扱わない
  test('並び順の日時が未設定のタスクへは移らない', async () => {
    const tasks = [
      { id: 'limit-1', data_type: 'mi_limit', related_time: new Date(2024, 0, 1, 10, 0, 0) },
      { id: 'no-limit', data_type: 'mi_create', related_time: new Date(2024, 0, 5, 10, 0, 0) },
    ] as unknown as Kyou[]
    const { view } = createView()
    const query = makeColumnQuery('col-a')
    query.for_mi = true
    query.mi_sort_type = MiSortType.limit_time
    const fakes = setupColumns(view, [query], [tasks])
    view.focused_kyous_list.value = tasks
    view.onRequestedFocusTime(new Date(2024, 0, 3))
    await flushAsync()
    expect(fakes.get('col-a')!.scroll_to_kyou).not.toHaveBeenCalled()
  })

  test('最後の記録より後の日を押しても、列の位置を変えない', async () => {
    const scroll_to_kyou = await focus(new Date(2099, 0, 1))
    expect(scroll_to_kyou).not.toHaveBeenCalled()
  })
})
