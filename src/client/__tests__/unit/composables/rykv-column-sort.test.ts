/**
 * rykv の一覧の下にある「並び順」アイコン（ADR-0121）。
 *
 * 押したら再検索せず、手元の記録をその場で並べ替えて先頭へ戻し、列の条件として保存する。
 * 並びを日時順と決めつけている相手（集計・日付への移動・件数カレンダー）にも影響が出ないことを固定する。
 */
import { describe, test, expect, vi } from 'vitest'
import { createApp, defineComponent, h, reactive, toRaw } from 'vue'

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

// GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の循環importがあるため、
// 本番同様に gkill-api を先に評価させる
import '@/classes/api/gkill-api'
import { useRykvColumns } from '@/classes/use-rykv-columns'
import { useKyouListView } from '@/classes/use-kyou-list-view'
import { useKyouCountCalendar } from '@/classes/use-kyou-count-calendar'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { MiSortType } from '@/classes/api/find_query/mi-sort-type'
import type { RykvColumnsViewProps } from '@/pages/views/rykv-columns-view-props'
import type { RykvColumnsViewEmits } from '@/pages/views/rykv-columns-view-emits'
import type { KyouListViewProps } from '@/pages/views/kyou-list-view-props'
import type { KyouListViewEmits } from '@/pages/views/kyou-list-view-emits'
import type { KyouCountCalendarProps } from '@/pages/views/kyou-count-calendar-props'
import type { KyouCountCalendarEmits } from '@/pages/views/kyou-count-calendar-emits'
import type { Kyou } from '@/classes/datas/kyou'
import {
  createColumnViewMockApi,
  makeColumnQuery,
  makeColumnViewProps,
  setupColumns,
  flushAsync,
} from '../../helpers/rykv-mi-harness'

// 関連日時は a が新しく、作成日時は b が新しい
const row_a = { id: 'a', data_type: 'kmemo', related_time: new Date('2024-01-03T00:00:00Z'), create_time: new Date('2024-01-03T00:00:00Z'), update_time: new Date('2024-01-03T00:00:00Z') }
const row_b = { id: 'b', data_type: 'kmemo', related_time: new Date('2024-01-01T00:00:00Z'), create_time: new Date('2024-01-05T00:00:00Z'), update_time: new Date('2024-01-02T00:00:00Z') }
const rows = () => [{ ...row_a }, { ...row_b }] as unknown as Kyou[]
const ids = (list: ReadonlyArray<Kyou>) => list.map(kyou => kyou.id)

function createView() {
  const { api, pending_get_kyous } = createColumnViewMockApi()
  const props = makeColumnViewProps(api) as unknown as RykvColumnsViewProps
  const view = useRykvColumns({ props, emits: (() => { }) as unknown as RykvColumnsViewEmits })
  return { api, pending_get_kyous, view }
}

describe('rykv の並び順アイコン', () => {
  test('再検索せずに、配列を差し替えないまま並べ替え、先頭へ戻して保存する', async () => {
    const { api, pending_get_kyous, view } = createView()
    const query = makeColumnQuery('col-a')
    query.keywords = '旅行'
    const fakes = setupColumns(view, [query, makeColumnQuery('col-b')], [rows(), rows()])
    const list = toRaw(view.match_kyous_list.value[0])

    view.onColumnRequestedChangeSortType(0, KyouSortType.create_time_desc)
    await flushAsync()

    expect(pending_get_kyous, '再検索している').toHaveLength(0)
    expect(ids(view.match_kyous_list.value[0])).toEqual(['b', 'a'])
    expect(toRaw(view.match_kyous_list.value[0]), '配列を差し替えている').toBe(list)
    expect(ids(view.match_kyous_list.value[1]), '別の列まで並べ替えている').toEqual(['a', 'b'])
    expect(view.focused_query.value.sort_type).toBe(KyouSortType.create_time_desc)
    expect(view.focused_query.value.keywords, 'ほかの条件が変わっている').toBe('旅行')
    expect(fakes.get('col-a')!.scroll_to).toHaveBeenLastCalledWith(0)
    const saved = api.get_saved_rykv_find_kyou_querys('') as Array<{ sort_type: string }>
    expect(saved.map(q => q.sort_type)).toEqual(['create_time_desc', 'related_time_desc'])
  })

  test('フォーカスしていない列で押すと、その列だけが並べ替わってフォーカスが移る', async () => {
    const { pending_get_kyous, view } = createView()
    setupColumns(view, [makeColumnQuery('col-a'), makeColumnQuery('col-b')], [rows(), rows()])

    view.onColumnRequestedChangeSortType(1, KyouSortType.create_time_desc)
    await flushAsync()

    expect(pending_get_kyous).toHaveLength(0)
    expect(view.focused_column_index.value).toBe(1)
    expect(view.focused_query.value.query_id).toBe('col-b')
    expect(ids(view.match_kyous_list.value[0])).toEqual(['a', 'b'])
    expect(ids(view.match_kyous_list.value[1])).toEqual(['b', 'a'])
  })

  test('検索中に押すと、検索はやり直さず、届いた結果を新しい順で並べる', async () => {
    const { pending_get_kyous, view } = createView()
    setupColumns(view, [makeColumnQuery('col-a')], [[]])
    view.reload_list(0)
    await flushAsync()
    view.onColumnRequestedChangeSortType(0, KyouSortType.create_time_desc)
    await flushAsync()
    expect(pending_get_kyous).toHaveLength(1)

    pending_get_kyous[0].resolve({ kyous: rows(), messages: [], errors: [] })
    await flushAsync()
    expect(ids(view.match_kyous_list.value[0])).toEqual(['b', 'a'])
  })

  test('意味検索の列は、応答の近さで近い順に並べ替えられる', async () => {
    const { pending_get_kyous, view } = createView()
    const query = makeColumnQuery('col-a')
    query.semantic_text = '旅行'
    query.keywords = '旅行'
    setupColumns(view, [query], [[]])
    view.reload_list(0)
    await flushAsync()
    pending_get_kyous[0].resolve({ kyous: rows(), messages: [], errors: [], semantic_scores: { a: 0.81, b: 0.92 } } as never)
    await flushAsync()
    expect(ids(view.match_kyous_list.value[0])).toEqual(['a', 'b'])

    view.onColumnRequestedChangeSortType(0, KyouSortType.semantic_score)
    await flushAsync()
    expect(ids(view.match_kyous_list.value[0])).toEqual(['b', 'a'])
    expect(pending_get_kyous).toHaveLength(1)
  })

  test('集計には、どの並び順でも関連日時の新しい順で渡す', async () => {
    const { view } = createView()
    const query = makeColumnQuery('col-a')
    setupColumns(view, [query], [rows()])
    const reload = vi.fn().mockResolvedValue(undefined)
    view.dnote_view.value = { reload, abort: vi.fn() } as never
    view.onColumnRequestedChangeSortType(0, KyouSortType.create_time_desc)
    await flushAsync()
    view.is_show_dnote.value = true
    await flushAsync()
    expect(ids(view.focused_kyous_list.value)).toEqual(['b', 'a'])
    expect(reload).toHaveBeenCalled()
    expect(ids(reload.mock.lastCall![0])).toEqual(['a', 'b'])
  })
})

describe('KyouListView の並び順', () => {
  function createList(sort_type: KyouSortType, for_mi = false) {
    const emits = vi.fn()
    const query = makeColumnQuery('col-a')
    query.sort_type = sort_type
    query.for_mi = for_mi
    query.mi_sort_type = MiSortType.create_time
    const props = { query, matched_kyous: [], application_config: { rykv_image_list_column_number: 3 }, width: 400 } as unknown as KyouListViewProps
    const view = useKyouListView({ props, emits: emits as unknown as KyouListViewEmits })
    return { view, props, emits }
  }

  test('アイコンを押すと次の並び順を親へ伝え、今の並び順の名前と日時を出す', () => {
    const { view, emits } = createList(KyouSortType.create_time_desc)
    expect(view.sort_button_display.value.title_key).toBe('KYOU_SORT_CREATE_TIME_TITLE')
    expect(view.sort_time_type.value).toBe('create_time')
    view.onRequestedChangeSortType()
    expect(emits).toHaveBeenCalledWith('requested_change_sort_type', KyouSortType.update_time_desc)
  })

  test('関連日時順では、追加の日時を出さない', () => {
    expect(createList(KyouSortType.related_time_desc).view.sort_time_type.value).toBeNull()
  })

  test.each([false, true])('関連日時順でない列（for_mi=%s）でも、指定の日時以前でいちばん近い行へ移る', async (for_mi) => {
    const { view, props } = createList(KyouSortType.create_time_desc, for_mi)
    const row = (id: string, related_time: string) => ({ id, data_type: 'mi_create', related_time: new Date(related_time) }) as unknown as Kyou
    props.matched_kyous = [
      row('old', '2024-01-01T00:00:00Z'),
      row('future', '2024-01-09T00:00:00Z'),
      row('nearest', '2024-01-04T00:00:00Z'),
      row('older', '2024-01-02T00:00:00Z'),
    ]
    const scrollToIndex = vi.fn()
    view.kyou_list_view.value = { scrollToIndex } as unknown as typeof view.kyou_list_view.value
    expect(await view.scroll_to_time(new Date('2024-01-05T00:00:00Z'))).toBe(true)
    expect(scrollToIndex).toHaveBeenCalledWith(2)
  })
})

test('件数カレンダーの件数は、渡した記録の順番で変わらない', async () => {
  async function events_of(kyous: Kyou[]): Promise<unknown> {
    const props = reactive({ kyous, for_mi: false, is_active: true, enable_calendar_view: false }) as unknown as KyouCountCalendarProps
    let events: unknown = null
    const app = createApp(defineComponent({
      setup() {
        const calendar = useKyouCountCalendar({ props, emits: (() => { }) as unknown as KyouCountCalendarEmits })
        events = calendar.events
        return () => h('div')
      },
    }))
    app.mount(document.createElement('div'))
    await flushAsync()
    const value = JSON.parse(JSON.stringify((events as { value: unknown }).value)) as Array<unknown>
    app.unmount()
    return value.map(event => JSON.stringify(event)).sort()
  }
  const same_day = { ...row_a, id: 'c' } as unknown as Kyou
  const list = [...rows(), same_day]
  const expected = await events_of(list)
  expect(expected).not.toEqual([])
  expect(await events_of(list.slice().reverse())).toEqual(expected)
})
