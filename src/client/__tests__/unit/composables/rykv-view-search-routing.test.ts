/**
 * useRykvColumns の「列×検索」ルーティングのテスト。
 * 期待仕様「検索時の列に検索時の結果が表示される」
 * 「同じ列で検索途中に条件が変更されたら、最後の検索条件の結果を表示する」を固定する。
 * get_kyous を deferred 化し、解決順を制御してレースを決定論的に再現する。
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
import { useRykvColumns } from '@/classes/use-rykv-columns'
import { refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { RykvColumnsViewProps } from '@/pages/views/rykv-columns-view-props'
import type { RykvColumnsViewEmits } from '@/pages/views/rykv-columns-view-emits'
import type { Kyou } from '@/classes/datas/kyou'
import {
  createColumnViewMockApi,
  makeColumnQuery,
  makeColumnViewProps,
  finish_application_config_load,
  setupColumns,
  flushAsync,
} from '../../helpers/rykv-mi-harness'

const noop_emits = (() => { }) as unknown as RykvColumnsViewEmits

function kyous(ids: string[]): Kyou[] {
  return ids.map((id) => ({ id })) as unknown as Kyou[]
}

function kyouIds(list: unknown): string[] {
  return (list as Array<{ id: string }>).map((kyou) => kyou.id)
}

function createView(config_overrides: Record<string, unknown> = {}) {
  const { api, pending_get_kyous } = createColumnViewMockApi()
  const raw_props = makeColumnViewProps(api, config_overrides)
  const props = raw_props as unknown as RykvColumnsViewProps
  const view = useRykvColumns({ props, emits: noop_emits })
  // init() は application_config.is_loaded の watch で起動する
  const start_init = () => finish_application_config_load(raw_props)
  return { api, pending_get_kyous, view, start_init }
}

describe('useRykvColumns 列×検索ルーティング', () => {
  test('別列の検索は自列にだけ書き、focused_queryを乗っ取らない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
    const list_a = kyous(['a1'])
    setupColumns(view, [query_a, query_b], [list_a, []])

    view.reload_list(1)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(1)

    pending_get_kyous[0].resolve({ kyous: kyous(['b1', 'b2']), messages: [], errors: [] })
    await flushAsync()

    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['a1'])
    expect(kyouIds(view.match_kyous_list.value[1])).toEqual(['b1', 'b2'])
    // フォーカスは列0のまま、サイドバーの表示対象も列0のまま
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

    // 1回目がリクエストを出しきってから2回目を送る。
    // 同じtickで2回送ると、1回目は SW キャッシュの掃除を待っている間に
    // 世代が進むので**リクエストを出さずに降りる**(通信が1回節約される)。
    // ここで見たいのは「応答が逆順に届いたときにどちらが勝つか」なので、
    // 2本を実際に飛ばした状態を作る
    view.reload_list(0)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(1)
    view.reload_list(0)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(2)

    // 新しい検索(2発目)が先に完了する
    pending_get_kyous[1].resolve({ kyous: kyous(['new']), messages: [], errors: [] })
    await flushAsync()
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new'])

    // 古い検索(1発目)が遅れて完了しても、結果は捨てられ上書きされない
    pending_get_kyous[0].resolve({ kyous: kyous(['old']), messages: [], errors: [] })
    await flushAsync()
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['new'])
    // スピナーは最後の検索の完了で消えたまま(古い応答が触らない)
    expect(fakes.get('col-a')!.get_is_loading()).toBe(false)
  })

  // 検索は期間がどれだけ広くても **1回** で取得する。
  //
  // 2026-08-18 に期間を細かく区切って複数回取得する実装を入れたが、08-19 に撤去した。
  // 1リクエストぶんの固定費(getAllTags は rykv のデフォルトクエリでは毎回実行される／
  // repのファンアウト／最新版アドレスのスナップショット)が区切りの数だけ掛かって
  // 総時間が伸びるうえ、1区切り目の結果を表示してからスピナーが回り続けるように見えた。
  test('検索は期間が広くても1回で取得する', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    // 以前は分割対象だった期間(数年)
    query_a.calendar_start_time = new Date('2020-01-01T00:00:00+09:00')
    query_a.calendar_end_time = new Date('2026-08-18T00:00:00+09:00')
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

  // miボードも同じ。分割の判定そのものが無いことを対で固定しておく
  test('miボードの列も期間が広くても1回で取得する', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    query_a.for_mi = true
    query_a.calendar_start_time = new Date('2020-01-01T00:00:00+09:00')
    query_a.calendar_end_time = new Date('2026-08-18T00:00:00+09:00')
    setupColumns(view, [query_a], [[]])

    view.reload_list(0)
    await flushAsync()
    pending_get_kyous[0].resolve({ kyous: kyous(['m1']), messages: [], errors: [] })
    await flushAsync()

    expect(pending_get_kyous.length, 'miボードを分割してしまっている').toBe(1)
    expect(kyouIds(view.match_kyous_list.value[0])).toEqual(['m1'])
  })

  // 「全件揃うまで鏡(行と件数)を出さない」の回帰ガード。
  // 検索中の列は空のままで、応答が届いて初めて行が入る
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

  test('検索中に列を閉じると、遅れて届いた結果はどこにも書かれない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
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

  test('サイドバー編集はquery_idの由来列に書き戻される(フォーカスがずれていても)', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
    setupColumns(view, [query_a, query_b], [[], []])

    // フォーカスは列0のまま、列1のquery_idを持つ編集が届く
    // (全列リロード等でサイドバーが列1の条件を表示していた状況)
    const edited = makeColumnQuery('col-b')
    edited.keywords = 'edited'
    view.onSidebarUpdatedQuery(edited)
    await flushAsync()

    expect(view.querys.value[0].query_id).toBe('col-a')
    expect(view.querys.value[0].keywords).toBe('')
    expect(view.querys.value[1].query_id).toBe('col-b')
    expect(view.querys.value[1].keywords).toBe('edited')
    // query_idが重複しない(重複すると結果の誤配送とVueのkey衝突が起きる)
    const ids = view.querys.value.map((query) => query.query_id)
    expect(new Set(ids).size).toBe(ids.length)

    pending_get_kyous[0].resolve({ kyous: kyous(['b-edited']), messages: [], errors: [] })
    await flushAsync()
    expect(kyouIds(view.match_kyous_list.value[1])).toEqual(['b-edited'])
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
    const query_b = makeColumnQuery('col-b')
    setupColumns(view, [query_a, query_b], [[], []])

    view.onColumnClickedListView(1)
    // 同tickの機械的なupdated_queryは無視される
    view.onSidebarUpdatedQuery(makeColumnQuery('col-b'))
    expect(pending_get_kyous.length).toBe(0)

    await flushAsync()

    // 次tick以降のユーザ編集は1回だけ検索になる
    const edited = makeColumnQuery('col-b')
    edited.keywords = 'user-edit'
    view.onSidebarUpdatedQuery(edited)
    await flushAsync()
    expect(pending_get_kyous.length).toBe(1)
    expect(pending_get_kyous[0].req.query.keywords).toBe('user-edit')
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
    // query_idは列のものを引き継ぐ(列のidentityは変えない)
    expect(view.querys.value[0].query_id).toBe('col-a')
  })

  test('列を閉じたら最近傍の列にフォーカスが移る', async () => {
    // 別の列を閉じてもフォーカス中の列を追い続ける
    {
      const { view } = createView()
      const query_a = makeColumnQuery('col-a')
      const query_b = makeColumnQuery('col-b')
      const query_c = makeColumnQuery('col-c')
      setupColumns(view, [query_a, query_b, query_c], [[], [], []])
      view.focused_column_index.value = 2
      view.focused_query.value = query_c

      await view.close_list_view(0)
      await flushAsync()

      expect(view.focused_column_index.value).toBe(1)
      expect(view.focused_query.value.query_id).toBe('col-c')
    }
    // フォーカス中の列自身を閉じたら右隣(同じ位置に来た列)へ
    {
      const { view } = createView()
      const query_a = makeColumnQuery('col-a2')
      const query_b = makeColumnQuery('col-b2')
      const query_c = makeColumnQuery('col-c2')
      setupColumns(view, [query_a, query_b, query_c], [[], [], []])
      view.focused_column_index.value = 1
      view.focused_query.value = query_b

      await view.close_list_view(1)
      await flushAsync()

      expect(view.focused_column_index.value).toBe(1)
      expect(view.focused_query.value.query_id).toBe('col-c2')
    }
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

  // reload_kyou が列の配列を作り直すと、focused_kyous_list
  // (= match_kyous_list[focused_column_index] へのエイリアス)が、エラーも出ずに切れ、
  // 件数カレンダーとDnoteが以後フォーカス列に追随しなくなる。
  // 以前は replace で `current_list.map(...)` を代入していたので実際に切れていた。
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

  // refresh_kyou は最初の await より前に実行中の一覧へ登録するので、列ごとの再取得を
  // 同じ tick で呼び出せば2列目以降が同じ通信にまとまる。1本ずつ await すると先に始めたものが
  // 終わって一覧から消えたあとに次が始まり、対象が載っている列の数だけフルの再取得が走る
  test('reload_kyouは列ごとの再取得を同じtickで全部呼び出す(1本ずつawaitしてまとめ損ねない)', async () => {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
    setupColumns(view, [query_a, query_b], [kyous(['a1']), kyous(['a1', 'b1'])])

    // 1列目の再取得をずっと実行中にしておく。直列 await だと2列目が呼ばれない
    vi.mocked(refresh_kyou_in_list).mockImplementation((() => new Promise<void>(() => { })) as never)
    vi.mocked(refresh_kyou_in_list).mockClear()
    view.reload_kyou({ id: 'a1' } as unknown as Kyou)

    expect(vi.mocked(refresh_kyou_in_list)).toHaveBeenCalledTimes(2)
    const requested_ats = vi.mocked(refresh_kyou_in_list).mock.calls.map((call) => (call[2] as { requested_at: number }).requested_at)
    expect(requested_ats[0]).toBe(requested_ats[1])
  })

  // サーバの get_kyou は打刻を必ず開始の行で返す。そのまま差し替えると、詳細やダイアログに出している
  // 「終了」の行が「開始」に変わる（mi-view-search-routing.test.ts の同名テストと対）
  test('reload_kyou は、詳細とダイアログに出している打刻の「終了」を「開始」に変えない', async () => {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
    setupColumns(view, [query_a, query_b], [[], []])
    const start_time = new Date(2024, 0, 1, 9, 0, 0)
    const end_time = new Date(2024, 0, 1, 10, 0, 0)
    const make_timeis_row = (data_type: string, related_time: Date): Kyou => {
      const row = { id: 'timeis-1', data_type, related_time, typed_timeis: { start_time, end_time } }
      return { ...row, clone: () => make_timeis_row(data_type, related_time) } as unknown as Kyou
    }
    vi.mocked(refresh_kyou).mockImplementation(async () => make_timeis_row('timeis_start', start_time))
    vi.mocked(refresh_kyou_in_list).mockClear()
    vi.mocked(refresh_kyou_in_list).mockResolvedValue(false)
    view.focused_kyou.value = make_timeis_row('timeis_end', end_time)
    view.open_rykv_dialog('kyou', make_timeis_row('timeis_end', end_time))

    view.reload_kyou({ id: 'timeis-1' } as unknown as Kyou)
    await flushAsync()

    for (const row of [view.focused_kyou.value as Kyou, view.opened_dialogs.value[0].kyou]) {
      expect(row.data_type).toBe('timeis_end')
      expect(row.related_time).toEqual(end_time)
    }
    // 一覧の行の種類は refresh_kyou_in_list が列の条件から決める。それぞれの列の条件を渡していること
    const passed_query_ids = vi.mocked(refresh_kyou_in_list).mock.calls
      .map((call) => call[2]?.column_query?.query_id)
    expect(passed_query_ids).toEqual(['col-a', 'col-b'])
  })

  test('フォーカス列以外の検索完了はカレンダー(focused_kyous_list)を差し替えない', async () => {
    const { pending_get_kyous, view } = createView()
    const query_a = makeColumnQuery('col-a')
    const query_b = makeColumnQuery('col-b')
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

  // 以前は期間のある条件のときしか地図の範囲を変えず、期間なしの検索では「今〜今」か、
  // 最後に押した記録の日のままだった（ADR-0433）
  test('期間のある検索では地図の経路をその期間に、期間の無い検索では全期間（null）にする', async () => {
    const { view } = createView({ rykv_hot_reload: true })
    const query = makeColumnQuery('col-a')
    setupColumns(view, [query], [[]])
    const start = new Date(2024, 0, 1)
    const end = new Date(2024, 0, 31, 23, 59, 59, 999)

    const with_period = query.clone()
    with_period.query_id = 'col-a'
    with_period.calendar_start_time = start
    with_period.calendar_end_time = end
    view.onSidebarUpdatedQuery(with_period)
    await flushAsync()
    expect(view.gps_log_map_start_time.value?.getTime()).toBe(start.getTime())
    expect(view.gps_log_map_end_time.value?.getTime()).toBe(end.getTime())

    const without_period = with_period.clone()
    without_period.query_id = 'col-a'
    without_period.calendar_start_time = null
    without_period.calendar_end_time = null
    view.onSidebarUpdatedQuery(without_period)
    await flushAsync()
    expect(view.gps_log_map_start_time.value).toBeNull()
    expect(view.gps_log_map_end_time.value).toBeNull()

    // 記録を押すとその日。検索ボタンで全期間へ戻る
    view.onRequestedFocusTime(new Date(2024, 0, 5, 12, 0, 0))
    expect(view.gps_log_map_start_time.value).not.toBeNull()
    view.query_editor_sidebar.value = { generate_query: () => without_period }
    view.onSidebarRequestedSearch(false)
    await flushAsync()
    expect(view.gps_log_map_start_time.value).toBeNull()
    expect(view.gps_log_map_end_time.value).toBeNull()
  })

  // 状況の条件では、打刻を直して同じ条件で検索し直しても、地図を取り直す（ADR-0436）
  test('地図には、選択中の列の検索の結果が届いた回数を渡す', async () => {
    const { pending_get_kyous, view } = createView()
    setupColumns(view, [makeColumnQuery('col-a'), makeColumnQuery('col-b')], [[], []])
    expect(view.gps_log_map_searched_count.value).toBe(0)
    view.reload_list(0)
    await flushAsync()
    expect(view.gps_log_map_searched_count.value, '結果が届く前に数えると、更新前の打刻で取ってしまう').toBe(0)
    pending_get_kyous[pending_get_kyous.length - 1].resolve({ kyous: [], messages: [], errors: [] })
    await flushAsync()
    expect(view.gps_log_map_searched_count.value).toBe(1)
    view.onColumnClickedListView(1)
    await flushAsync()
    expect(view.gps_log_map_searched_count.value).toBe(0)
  })

  // カレンダーも集計も開かずに地図だけを開くと一覧が空のままで、「記録」が必ず0件になっていた
  test('地図だけを開いていても、ヒートマップには選択中の列の記録を渡す', async () => {
    const { pending_get_kyous, view } = createView()
    setupColumns(view, [makeColumnQuery('col-a'), makeColumnQuery('col-b')], [kyous(['a1', 'a2']), kyous(['b1'])])
    view.is_show_gps_log_map.value = true
    await flushAsync()
    expect(kyouIds(view.focused_kyous_list.value), '経路では一覧を使わない').toEqual([])

    view.gps_log_map_mode.value = 'record'
    await flushAsync()
    expect(kyouIds(view.focused_kyous_list.value)).toEqual(['a1', 'a2'])

    view.onColumnClickedListView(1)
    await flushAsync()
    expect(kyouIds(view.focused_kyous_list.value)).toEqual(['b1'])

    view.reload_list(1)
    await flushAsync()
    pending_get_kyous[pending_get_kyous.length - 1].resolve({ kyous: kyous(['b1', 'b2']), messages: [], errors: [] })
    await flushAsync()
    expect(kyouIds(view.focused_kyous_list.value)).toEqual(['b1', 'b2'])
  })

  test('init(hot reload OFF)後、focused_queryが列0の保存済み条件に同期される', async () => {
    // 同期しないと検索ボタンがサイドバーのデフォルト値から条件を組み、保存済み条件を上書きする
    const { api, view, start_init } = createView({ rykv_hot_reload: false })
    const saved = makeColumnQuery('saved-col')
    saved.keywords = 'saved-keyword'
    api.get_saved_rykv_find_kyou_querys.mockReturnValue([saved])
    view.query_editor_sidebar.value = { get_default_query: () => new FindKyouQuery() }

    start_init()
    await flushAsync()

    expect(view.inited.value).toBe(true)
    expect(view.focused_query.value.query_id).toBe('saved-col')
    expect(view.focused_query.value.keywords).toBe('saved-keyword')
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

  test('フォーカス切替のflush中に届く機械的updated_queryは検索にならない(抑止のnextTick登録順回帰)', async () => {
    // 実物のサイドバーは focused_query の props 同期(=ウォッチャflush中)から
    // 機械的な updated_query を発火する。同期呼び出しでの再現はこのタイミングを
    // 通らないため、以前のテストは「抑止解除がflushより先に走る」回帰を見逃した。
    // (抑止はリアクティブ書き込みでflushが予約された後に解除を登録しないと、
    //  マイクロタスクFIFOで解除が先行し一度も働かない)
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

describe('「類似検索」を列で開く（mi 側と対）', () => {
  function createViewWithColumns() {
    const created = createView({ rykv_hot_reload: false })
    setupColumns(created.view, [makeColumnQuery('col-a'), makeColumnQuery('col-b')], [kyous(['a1']), kyous(['b1'])])
    created.view.query_editor_sidebar.value = { get_default_query: () => {
      const query = new FindKyouQuery()
      return query
    } } as never
    return created
  }
  const kyou = { id: 'origin-a', clone: () => kyou } as unknown as Kyou

  test('右端に列を足してそこだけを検索し、ダイアログは開かない。条件を変えても検索しない設定でも検索する', async () => {
    const { view, pending_get_kyous } = createViewWithColumns()
    view.open_rykv_dialog('similar_kyous', kyou)
    await flushAsync()

    expect(view.opened_dialogs.value).toHaveLength(0)
    expect(view.querys.value.map(query => query.similar_kyou_id)).toEqual([null, null, 'origin-a'])
    expect(view.focused_column_index.value).toBe(2)
    expect(pending_get_kyous).toHaveLength(1)
    expect(pending_get_kyous[0].req.query).toMatchObject({ similar_kyou_id: 'origin-a', sort_type: 'semantic_score', semantic_top_k: null, for_mi: false })

    pending_get_kyous[0].resolve({ kyous: kyous(['s1', 's2']), messages: [], errors: [] })
    await flushAsync()
    expect(view.match_kyous_list.value.map(kyouIds)).toEqual([['a1'], ['b1'], ['s1', 's2']])
  })

  test('同じ記録の列がもうあれば、足さずにそこへ移る。検索し直さない', async () => {
    const { view, pending_get_kyous } = createViewWithColumns()
    view.open_rykv_dialog('similar_kyous', kyou)
    await flushAsync()
    view.onColumnClickedListView(0)
    await flushAsync()
    expect(view.focused_column_index.value).toBe(0)

    view.open_rykv_dialog('similar_kyous', kyou)
    await flushAsync()
    expect(view.querys.value).toHaveLength(3)
    expect(view.focused_column_index.value).toBe(2)
    expect(pending_get_kyous).toHaveLength(1)
  })
})
