/**
 * useRykvColumns の地図の日付ピッカー（requested_change_map_date のハンドラ）の検証。
 *
 * 地図の日付表示をクリックして開くピッカーで選んだ日は、ライフログビューでは
 * 「地図に映す日」だけを切り替える。検索条件と一覧は動かさない
 * （ダッシュボードが表示日ごと移すのと対照的。dashboard-view-date-navigation.test.ts）。
 *
 * ハンドラ onGpsLogMapRequestedChangeDate は地図で選んだ日とマーカーだけを書く。同じ地図から出る
 * requested_focus_time のハンドラ onGpsLogMapRequestedFocusTime と取り違えて focused_time を書くと、
 * 型検査は通ったまま「地図で別の日を選んだだけでフォーカス列がその時刻へスクロールし、
 * 地図に映す日は変わらない」がエラーも警告も出ずに起きる。2つのハンドラの違いをここで固定する。
 *
 * focused_time はコンポーザブルの外へ出ていないので、その watch がフォーカス列に対して呼ぶ
 * scroll_to_time（引数が focused_time）を観測点にする。
 */
import { describe, test, expect, vi } from 'vitest'
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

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
// 本番同様に gkill-api を先に評価させる
import '@/classes/api/gkill-api'
import { useRykvColumns } from '@/classes/use-rykv-columns'
import type { RykvColumnsViewProps } from '@/pages/views/rykv-columns-view-props'
import type { RykvColumnsViewEmits } from '@/pages/views/rykv-columns-view-emits'
import {
  createColumnViewMockApi,
  makeColumnQuery,
  makeColumnViewProps,
  setupColumns,
  flushAsync,
} from '../../helpers/rykv-mi-harness'

const noop_emits = (() => { }) as unknown as RykvColumnsViewEmits

function createView() {
  const { api, pending_get_kyous } = createColumnViewMockApi()
  const raw_props = makeColumnViewProps(api, {})
  const props = raw_props as unknown as RykvColumnsViewProps
  const view = useRykvColumns({ props, emits: noop_emits })
  return { api, pending_get_kyous, view }
}

// 列を1本組み、地図に映す日を既知の日に揃えてから試験する。
// setupColumns は inited=true にするので、focused_time の watch はフォーカス列の scroll_to_time へ届く
async function createViewWithColumn() {
  const { pending_get_kyous, view } = createView()
  const query_a = makeColumnQuery('col-a')
  query_a.calendar_start_time = new Date(2026, 8, 1)
  query_a.calendar_end_time = new Date(2026, 8, 30)
  const fakes = setupColumns(view, [query_a], [[]])

  const initial_map_time = new Date(2026, 8, 20, 12, 0, 0)
  view.onGpsLogMapRequestedChangeDate(initial_map_time)
  await flushAsync()
  fakes.get('col-a')!.scroll_to_time.mockClear()
  const searches_before = pending_get_kyous.length

  return { pending_get_kyous, view, fakes, query_a, initial_map_time, searches_before }
}

describe('useRykvColumns 地図の日付ピッカー（onGpsLogMapRequestedChangeDate）', () => {
  // **範囲はその日の丸ごとにする。開始と終了を同じ時刻にしてはいけない。**
  // GPSLog の取得は両端を含む厳密な範囲比較なので（GPX 実装も、出力 HTML の
  // 埋め込みを読む側も）、幅0の範囲ではその瞬間ちょうどの点しか当たらず軌跡が出ない。
  // 例外もエラーも出ないので、ここでしか気づけない
  test('地図に映す日をその日の丸ごとにし、マーカーを選んだ時刻へ立てる', async () => {
    const { view } = await createViewWithColumn()
    const picked = new Date(2016, 4, 15, 13, 45, 30)
    const day_start = new Date(2016, 4, 15, 0, 0, 0, 0)
    const day_end = new Date(2016, 4, 15, 23, 59, 59, 999)

    view.onGpsLogMapRequestedChangeDate(picked)
    await flushAsync()

    expect(view.gps_log_map_start_time.value!.getTime(), '地図の開始がその日の先頭になっていない')
      .toBe(day_start.getTime())
    expect(view.gps_log_map_end_time.value!.getTime(), '地図の終了がその日の末尾になっていない')
      .toBe(day_end.getTime())
    expect(view.gps_log_map_marker_time.value.getTime(), '地図のマーカー時刻が移っていない')
      .toBe(picked.getTime())
    expect(view.gps_log_map_end_time.value!.getTime(), '範囲の幅が0のままでは軌跡が1本も出ない')
      .toBeGreaterThan(view.gps_log_map_start_time.value!.getTime())
  })

  // 記録をクリックしたときも同じ。その日の軌跡が出て、クリックした記録の時刻にマーカーが立つ
  test('記録をクリックしたら、その日の範囲とその時刻のマーカーになる', async () => {
    const { view } = await createViewWithColumn()
    const related_time = new Date(2016, 4, 15, 13, 45, 30)

    view.onColumnClickedKyou(0, { id: 'k1', related_time } as unknown as never)
    await flushAsync()

    expect(view.gps_log_map_start_time.value!.getTime(), '範囲の開始がその日の先頭になっていない')
      .toBe(new Date(2016, 4, 15, 0, 0, 0, 0).getTime())
    expect(view.gps_log_map_end_time.value!.getTime(), '範囲の終了がその日の末尾になっていない')
      .toBe(new Date(2016, 4, 15, 23, 59, 59, 999).getTime())
    expect(view.gps_log_map_marker_time.value.getTime(), 'マーカーがクリックした記録の時刻にない')
      .toBe(related_time.getTime())
  })

  test('focused_time は触らず、フォーカス列をスクロールさせない', async () => {
    // onGpsLogMapRequestedFocusTime と取り違えて focused_time を書くと、
    // その watch がフォーカス列へ scroll_to_time(選んだ日) を呼ぶので、ここが失敗する
    const { view, fakes } = await createViewWithColumn()

    view.onGpsLogMapRequestedChangeDate(new Date(2016, 4, 15))
    await flushAsync()

    expect(fakes.get('col-a')!.scroll_to_time, '地図の日を変えただけで focused_time が動き、フォーカス列がスクロールした').not.toHaveBeenCalled()
  })

  test('検索条件と一覧は動かさない（検索を飛ばさない）', async () => {
    const { pending_get_kyous, view, query_a, searches_before } = await createViewWithColumn()
    const start_before = query_a.calendar_start_time!.getTime()
    const end_before = query_a.calendar_end_time!.getTime()

    view.onGpsLogMapRequestedChangeDate(new Date(2016, 4, 15))
    await flushAsync()

    expect(view.querys.value[0].calendar_start_time!.getTime(), '列の検索期間（開始）が動いた').toBe(start_before)
    expect(view.querys.value[0].calendar_end_time!.getTime(), '列の検索期間（終了）が動いた').toBe(end_before)
    expect(pending_get_kyous.length, '地図の日を変えただけで検索が飛んだ').toBe(searches_before)
  })

  test('対照: requested_focus_time のハンドラは focused_time を移して列をスクロールし、地図の日は動かさない', async () => {
    // 2つのハンドラが同じ振る舞いなら、上の3本は取り違えを見つけられない。違いをここで固定する
    const { view, fakes, initial_map_time } = await createViewWithColumn()
    const time = new Date(2026, 8, 20, 15, 45, 0)

    view.onGpsLogMapRequestedFocusTime(time)
    await flushAsync()

    expect(fakes.get('col-a')!.scroll_to_time, 'focused_time が動いていない').toHaveBeenCalledTimes(1)
    expect((fakes.get('col-a')!.scroll_to_time.mock.calls[0][0] as Date).getTime()).toBe(time.getTime())
    expect(view.gps_log_map_start_time.value!.getTime(), '地図のスライダー操作で地図の開始日が動いた').toBe(new Date(2026, 8, 20, 0, 0, 0, 0).getTime())
    expect(view.gps_log_map_end_time.value!.getTime()).toBe(new Date(2026, 8, 20, 23, 59, 59, 999).getTime())
    expect(view.gps_log_map_marker_time.value.getTime()).toBe(initial_map_time.getTime())
  })
})

// 経路・訪問・記録は同じ期間を見る。選んだ日は1つだけ持ち、列の条件の期間は動かさない
describe('useRykvColumns 地図で選んだ日', () => {
  const SEPTEMBER = [new Date(2026, 8, 1), new Date(2026, 8, 30)]
  const AUGUST = [new Date(2026, 7, 1), new Date(2026, 7, 31)]
  const DAY = [new Date(2026, 8, 20), new Date(2026, 8, 20, 23, 59, 59, 999)]

  function createViewWithTwoColumns() {
    const { view } = createView()
    const query_a = makeColumnQuery('col-a')
    query_a.calendar_start_time = SEPTEMBER[0]
    query_a.calendar_end_time = SEPTEMBER[1]
    const query_b = makeColumnQuery('col-b')
    query_b.calendar_start_time = AUGUST[0]
    query_b.calendar_end_time = AUGUST[1]
    setupColumns(view, [query_a, query_b], [[], []])
    return view
  }

  function expect_period(view: ReturnType<typeof createViewWithTwoColumns>, period: Array<Date>, is_day_picked: boolean) {
    expect([view.gps_log_map_start_time.value, view.gps_log_map_end_time.value]).toEqual(period)
    expect(view.is_gps_log_map_day_picked.value).toBe(is_day_picked)
  }

  test('選ぶまでは検索した条件の期間。選んだあと外すと、その期間へ戻る', () => {
    const view = createViewWithTwoColumns()
    expect_period(view, SEPTEMBER, false)
    view.onGpsLogMapRequestedChangeDate(new Date(2026, 8, 20, 12, 0, 0))
    expect_period(view, DAY, true)
    view.clear_gps_log_map_day()
    expect_period(view, SEPTEMBER, false)
  })

  test('検索し直すと、検索した条件の期間へ戻る', async () => {
    const view = createViewWithTwoColumns()
    view.onGpsLogMapRequestedChangeDate(new Date(2026, 8, 20, 12, 0, 0))
    view.reload_list(0)
    await flushAsync()
    expect_period(view, SEPTEMBER, false)
  })

  test('ほかの列を検索し直しても、選んだ日のまま', async () => {
    const view = createViewWithTwoColumns()
    view.onGpsLogMapRequestedChangeDate(new Date(2026, 8, 20, 12, 0, 0))
    view.reload_list(1)
    await flushAsync()
    expect_period(view, DAY, true)
  })

  test('別の列に移ると、その列の条件の期間になり、戻っても選んだ日は残らない', async () => {
    const view = createViewWithTwoColumns()
    view.onGpsLogMapRequestedChangeDate(new Date(2026, 8, 20, 12, 0, 0))
    view.onColumnClickedListView(1)
    await flushAsync()
    expect_period(view, AUGUST, false)
    view.onColumnClickedListView(0)
    await flushAsync()
    expect_period(view, SEPTEMBER, false)
  })

  test('別の列の記録を押したときは、列が変わっても押した記録の日になる', async () => {
    const view = createViewWithTwoColumns()
    view.onColumnClickedKyou(1, { id: 'k1', related_time: new Date(2026, 8, 20, 12, 0, 0) } as unknown as never)
    await flushAsync()
    expect(view.focused_column_index.value).toBe(1)
    expect_period(view, DAY, true)
  })
})

// import.meta.url は vitest の変換後は file スキームにならないので使えない。
// package.json のある場所まで上へ辿ってリポジトリルートを決める（column-view-init-source-scan.test.ts と同じ）
function find_repo_root(): string {
  let dir = process.cwd()
  for (let i = 0; i < 10; i++) {
    if (existsSync(join(dir, 'package.json')) && existsSync(join(dir, 'src', 'client'))) {
      return dir
    }
    const parent = dirname(dir)
    if (parent === dir) {
      break
    }
    dir = parent
  }
  throw new Error(`リポジトリルートが見つからない: cwd=${process.cwd()}`)
}

describe('rykv-columns-view.vue の地図のイベントの接続', () => {
  // テンプレートのイベントの指定を取り違えても型検査は通る（どちらのハンドラも Date を1つ取る）。
  // 2つのイベントがそれぞれ自分のハンドラへ届いていることをソースで固定する
  function read_gps_log_map_tag(): string {
    const source = readFileSync(join(find_repo_root(), 'src/client/pages/views/rykv-columns-view.vue'), 'utf8')
    const start = source.indexOf('<GPSLogMap')
    expect(start, 'GPSLogMap が見つからない').toBeGreaterThan(-1)
    const end = source.indexOf('/>', start)
    expect(end, 'GPSLogMap の閉じが見つからない').toBeGreaterThan(start)
    return source.slice(start, end)
  }

  test('requested_change_map_date は onGpsLogMapRequestedChangeDate へ接続されている', () => {
    const tag = read_gps_log_map_tag()
    const attr = /@requested_change_map_date="([^"]*)"/.exec(tag)
    expect(attr, '地図の日付ピッカーのイベントが受けられていない').not.toBeNull()
    expect(attr![1]).toMatch(/\bonGpsLogMapRequestedChangeDate\(/)
    expect(attr![1], '日付ピッカーがフォーカス時刻のハンドラへ接続されている').not.toMatch(/\bonGpsLogMapRequestedFocusTime\b/)
  })

  test('requested_clear_map_date は clear_gps_log_map_day へ接続されている', () => {
    expect(read_gps_log_map_tag()).toMatch(/@requested_clear_map_date="\(\) => clear_gps_log_map_day\(\)"/)
  })

  test('requested_focus_time は onGpsLogMapRequestedFocusTime へ接続されている', () => {
    const tag = read_gps_log_map_tag()
    const attr = /@requested_focus_time="([^"]*)"/.exec(tag)
    expect(attr, '地図のスライダーのイベントが受けられていない').not.toBeNull()
    expect(attr![1]).toMatch(/\bonGpsLogMapRequestedFocusTime\(/)
    expect(attr![1], 'スライダーが地図の日付変更のハンドラへ接続されている').not.toMatch(/\bonGpsLogMapRequestedChangeDate\b/)
  })
})
