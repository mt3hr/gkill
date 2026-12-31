/**
 * Query Composable tests.
 * Tests query builders that manage search/filter state.
 *
 * FindKyouQuery は use_* フラグ全廃後の null かどうかの判定で動く:
 *   - null = フィルタ未使用 / 非nullの空配列 [] = フィルタ有効だが空指定
 *   - チェックボックスのUI状態は各コンポーザブルのローカルref
 *     （クエリ上の null 判定から導出。query_id が同じ間はオフ(null)着信でも
 *       ローカルの入力値を保持し、query_id が変われば着信値でリセットする）
 */
import { vi } from 'vitest'
import { nextTick, reactive } from 'vue'
import moment from 'moment'

vi.mock('@/i18n', () => ({
  default: { global: { t: (key: string) => key, locale: 'ja' } },
  i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

vi.mock('@/classes/api/gkill-api', () => ({
  GkillAPI: {
    get_instance: vi.fn(() => ({
      get_session_id: vi.fn(() => 'mock-session'),
      generate_uuid: vi.fn(() => 'mock-uuid'),
      get_all_tag_names: vi.fn().mockResolvedValue({ tag_names: [], messages: [], errors: [] }),
      get_all_rep_names: vi.fn().mockResolvedValue({ rep_names: [], messages: [], errors: [] }),
    })),
    get_gkill_api: vi.fn(() => ({
      get_session_id: vi.fn(() => 'mock-session'),
    })),
  },
}))

vi.mock('@/classes/delete-gkill-cache', () => ({
  default: vi.fn().mockResolvedValue(undefined),
  delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
}))

import '@/classes/api/gkill-api'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { deep_equals } from '@/classes/deep-equals'
import { useKeywordQuery } from '@/classes/use-keyword-query'
import { useTimeIsQuery } from '@/classes/use-time-is-query'
import { useCalendarQuery } from '@/classes/use-calendar-query'
import { useMapQuery } from '@/classes/use-map-query'
import { usePeriodOfTimeQuery } from '@/classes/use-period-of-time-query'

import { useTagQuery } from '@/classes/use-tag-query'
import { useRepQuery } from '@/classes/use-rep-query'

// 生成テストの対象。以前は動的 import を try/catch で包んで失敗してもエラーを出さずにスキップしていた
// （import に失敗しても「1本でも通れば成功」）ので、静的 import に置き換えて全本を固定する
const query_composables: Array<[string, unknown]> = [
  ['useCalendarQuery', useCalendarQuery],
  ['useTagQuery', useTagQuery],
  ['useMapQuery', useMapQuery],
  ['useRepQuery', useRepQuery],
  ['usePeriodOfTimeQuery', usePeriodOfTimeQuery],
  ['useTimeIsQuery', useTimeIsQuery],
]

// Build minimal mock props that satisfy what query composables access
function createMockQueryProps() {
  const mockAppConfig: Record<string, unknown> = {
    tag_struct: { is_checked: false, indeterminate: false, children: [], key: '', tag_name: '', check_when_inited: false },
    rep_struct: { is_checked: false, indeterminate: false, children: [], key: '', rep_name: '' },
    device_struct: { is_checked: false, indeterminate: false, children: [], key: '', device_name: '' },
    rep_type_struct: { is_checked: false, indeterminate: false, children: [], key: '', rep_type_name: '' },
    google_map_api_key: '',
    clone() { return { ...this, clone: this.clone } },
  }
  return {
    gkill_api: {
      get_google_map_api_key: vi.fn(() => ''),
      get_session_id: vi.fn(() => 'mock-session'),
    },
    find_kyou_query: new FindKyouQuery(),
    application_config: mockAppConfig,
    inited: false,
  }
}

describe('Query Composables', () => {
  test.each(query_composables)('%s は生成できる', (_name, factory) => {
    const result = (factory as (options: unknown) => unknown)({ props: createMockQueryProps(), emits: vi.fn() })
    expect(result).toBeDefined()
    expect(Object.keys(result as object).length).toBeGreaterThan(0)
  })
})

// ── 挙動テスト用の補助関数 ──

// ApplicationConfig の実物は req_res との循環importを引き込むため、
// コンポーザブルが触るフィールドだけ持つ fake を使う
function make_fake_application_config(): Record<string, unknown> {
  const config: Record<string, unknown> = {
    tag_struct: { key: '', tag_name: '', check_when_inited: false, is_checked: false, indeterminate: false, is_force_hide: false, children: [] },
    google_map_api_key: '',
  }
  config.clone = () => ({ ...config })
  return config
}

// props watcher（async含む）を消化する
async function flush_watchers(times = 4): Promise<void> {
  for (let i = 0; i < times; i++) {
    await nextTick()
  }
}

describe('useKeywordQuery: words の null 判定', () => {
  function create_view(initial: FindKyouQuery) {
    const props = reactive({ find_kyou_query: initial })
    const view = useKeywordQuery({ props: props as never, emits: vi.fn() as never })
    return { props, view }
  }

  test('チェックオン(words非null)の条件が渡ると true になり、オフ(null)が渡ると false になる。keywords文字列は失われない', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    expect(view.get_use_words(), 'デフォルトクエリは words=null(未使用)').toBe(false)

    const q_on = new FindKyouQuery()
    q_on.query_id = 'q1'
    q_on.words = []
    q_on.not_words = []
    q_on.keywords = '写真'
    props.find_kyou_query = q_on
    await flush_watchers()
    expect(view.get_use_words()).toBe(true)
    expect(view.get_keywords()).toBe('写真')

    const q_off = q_on.clone()
    q_off.words = null
    q_off.not_words = null
    props.find_kyou_query = q_off
    await flush_watchers()
    expect(view.get_use_words()).toBe(false)
    // keywords はUI専用の非nullフィールドとしてクエリ上に残る（オフでも入力は消えない）
    expect(view.get_keywords()).toBe('写真')

    // 即時トグルで再び有効化しても値が復活している
    const q_re_on = q_off.clone()
    q_re_on.words = []
    q_re_on.not_words = []
    props.find_kyou_query = q_re_on
    await flush_watchers()
    expect(view.get_use_words()).toBe(true)
    expect(view.get_keywords()).toBe('写真')
  })
})

describe('useKeywordQuery: And / Or / 意味 の3択', () => {
  function create_view(initial: FindKyouQuery, overrides: Record<string, unknown> = {}) {
    const application_config = new ApplicationConfig()
    application_config.is_semantic_search_available = true
    const props = reactive({
      find_kyou_query: initial,
      application_config,
      is_semantic_selectable: true,
      semantic_pending_count: 0,
      ...overrides,
    })
    const emits = vi.fn()
    const view = useKeywordQuery({ props: props as never, emits: emits as never })
    return { props, view, emits }
  }

  function make_semantic_query(text: string): FindKyouQuery {
    const query = new FindKyouQuery()
    query.query_id = 'q1'
    query.semantic_text = text
    query.keywords = text
    return query
  }

  test('モデルが無ければ「意味」を出さず And / Or の2択にする。使えない場所（集計など）でも同じ', () => {
    expect(create_view(new FindKyouQuery()).view.is_show_semantic.value).toBe(true)
    expect(create_view(new FindKyouQuery(), { application_config: new ApplicationConfig() }).view.is_show_semantic.value).toBe(false)
    expect(create_view(new FindKyouQuery(), { is_semantic_selectable: undefined }).view.is_show_semantic.value).toBe(false)
  })

  test('「意味」の条件が来たら「意味」を選ぶ。ワード検索とは同時に使わない', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_semantic_query('旅行の計画')
    await flush_watchers()
    expect(view.search_logic.value).toBe('semantic')
    expect(view.use_words.value, '見出しのチェックも付く').toBe(true)
    expect(view.get_semantic_text()).toBe('旅行の計画')
    expect(view.get_use_words()).toBe(false)
  })

  test('モデルが無ければ、「意味」の条件が来ても「意味」を出さず、同じ文のワード検索として扱う', async () => {
    const { props, view } = create_view(new FindKyouQuery(), { application_config: new ApplicationConfig(), semantic_pending_count: 3 })
    props.find_kyou_query = make_semantic_query('旅行の計画')
    await flush_watchers()
    expect(view.is_show_semantic.value, 'モデルが無いのに「意味」が出ている').toBe(false)
    expect(view.search_logic.value).toBe('or')
    expect(view.use_words.value, 'キーワードの見出しまで外れている').toBe(true)
    expect(view.get_keywords()).toBe('旅行の計画')
    expect(view.get_use_words()).toBe(true)
    expect(view.get_semantic_text()).toBeNull()
    expect(view.is_show_semantic_pending_count.value).toBe(false)
  })

  test('切り替えると、親が読み直すためのイベントを出す', async () => {
    const { props, view, emits } = create_view(new FindKyouQuery())
    const query = new FindKyouQuery()
    query.query_id = 'q1'
    query.words = []
    query.not_words = []
    query.keywords = '写真'
    props.find_kyou_query = query
    await flush_watchers()
    expect(view.search_logic.value).toBe('or')
    emits.mockClear()

    view.onChangedSearchLogic('semantic')
    expect(emits).toHaveBeenCalledWith('request_update_and_search', false)
    expect(view.get_semantic_text()).toBe('写真')
    expect(view.get_use_words()).toBe(false)

    view.onChangedSearchLogic('and')
    expect(view.search_logic.value).toBe('and')
    expect(view.get_semantic_text()).toBeNull()
    expect(view.get_use_words()).toBe(true)
    expect(view.get_use_word_and_search()).toBe(true)
  })

  test('見出しのチェックを外して付け直しても「意味」のまま。クリアと別の列では戻る', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    const semantic = make_semantic_query('旅行の計画')
    props.find_kyou_query = semantic
    await flush_watchers()

    const unchecked = semantic.clone()
    unchecked.semantic_text = null
    props.find_kyou_query = unchecked
    await flush_watchers()
    expect(view.use_words.value).toBe(false)
    expect(view.get_semantic_text(), '外している間は送らない').toBeNull()
    expect(view.search_logic.value).toBe('semantic')

    const cleared = unchecked.clone()
    cleared.keywords = ''
    props.find_kyou_query = cleared
    await flush_watchers()
    expect(view.search_logic.value, 'クリアしたのに「意味」が残っている').toBe('or')

    props.find_kyou_query = semantic.clone()
    await flush_watchers()
    const other_column = unchecked.clone()
    other_column.query_id = 'q2'
    props.find_kyou_query = other_column
    await flush_watchers()
    expect(view.search_logic.value, '別の列へ「意味」を持ち越している').toBe('or')
  })

  function make_similar_query(id: string): FindKyouQuery {
    const query = new FindKyouQuery()
    query.query_id = 'q1'
    query.similar_kyou_id = id
    return query
  }

  test('「類似」は、データがあるときだけ選べる。「意味」のモデルの有無とは別に決める', () => {
    const only_similar = new ApplicationConfig()
    only_similar.is_similar_search_available = true
    const { view } = create_view(new FindKyouQuery(), { application_config: only_similar })
    expect(view.is_show_similar.value).toBe(true)
    expect(view.is_show_semantic.value).toBe(false)
    expect(create_view(new FindKyouQuery()).view.is_show_similar.value).toBe(false)
    expect(create_view(new FindKyouQuery(), { application_config: only_similar, is_semantic_selectable: undefined }).view.is_show_similar.value).toBe(false)
  })

  test('「類似」の条件が来たら「類似」を選ぶ。使えない環境でも隠さず、外せるようにする', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_similar_query('kyou-a')
    await flush_watchers()
    expect(view.search_logic.value).toBe('similar')
    expect(view.is_show_similar.value).toBe(true)
    expect(view.use_words.value).toBe(true)
    expect(view.get_similar_kyou_id()).toBe('kyou-a')
    expect(view.get_use_words()).toBe(false)
    expect(view.get_semantic_text()).toBeNull()
  })

  test('切り替えても、ID を文として探さない。文を ID として使わない', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_semantic_query('旅行の計画')
    await flush_watchers()
    view.onChangedSearchLogic('similar')
    expect(view.get_similar_kyou_id(), 'まだ ID を書いていない。"" は0件で、null（絞り込みなし）ではない').toBe('')
    expect(view.get_semantic_text()).toBeNull()
    view.similar_kyou_id.value = ' http://localhost:9999/kyou?kyou_id=kyou-a '
    view.onChangedSimilarKyouId()
    expect(view.get_similar_kyou_id()).toBe('kyou-a')
    expect(view.get_keywords()).toBe('旅行の計画')
    for (const logic of ['semantic', 'and', 'or'] as const) {
      view.onChangedSearchLogic(logic)
      expect(view.get_similar_kyou_id()).toBeNull()
      expect(view.get_keywords()).toBe('旅行の計画')
    }
  })

  test('クリアすると ID も消える。見出しのチェックを外しただけなら残る', async () => {
    const { props, view, emits } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_similar_query('kyou-a')
    await flush_watchers()
    const unused = make_similar_query('')
    unused.similar_kyou_id = null

    view.use_words.value = false
    props.find_kyou_query = unused
    await flush_watchers()
    expect(view.get_similar_kyou_id(), '外しているあいだは送らない').toBeNull()
    view.use_words.value = true
    expect(view.get_similar_kyou_id()).toBe('kyou-a')

    // 親が条件を全部消したとき。欄のチェックは付いたまま、条件だけが変わる
    props.find_kyou_query = unused.clone()
    await flush_watchers()
    expect(view.search_logic.value).toBe('or')
    expect(view.similar_kyou_id.value).toBe('')

    props.find_kyou_query = make_similar_query('kyou-b')
    await flush_watchers()
    view.onClickedClear()
    expect(emits).toHaveBeenCalledWith('request_clear_keyword_query')
    expect(view.similar_kyou_id.value).toBe('')
    expect(view.search_logic.value).toBe('or')
  })

  test('未作成の件数は「意味」を選んでいて1件以上のときだけ出す', async () => {
    const { props, view } = create_view(new FindKyouQuery(), { semantic_pending_count: 3 })
    expect(view.is_show_semantic_pending_count.value, 'ワード検索では出さない').toBe(false)
    props.find_kyou_query = make_semantic_query('旅行の計画')
    await flush_watchers()
    expect(view.is_show_semantic_pending_count.value).toBe(true)
    props.semantic_pending_count = 0
    expect(view.is_show_semantic_pending_count.value).toBe(false)
  })
})

describe('useTimeIsQuery: timeis_words / timeis_tags の null 判定とローカル保持', () => {
  function create_view(initial: FindKyouQuery) {
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: initial,
      inited: true,
    })
    const view = useTimeIsQuery({ props: props as never, emits: vi.fn() as never })
    return { props, view }
  }

  test('null判定からチェック状態が導出される（グループ・タグの絞り込みの2階層）', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    expect(view.get_use_timeis()).toBe(false)
    expect(view.get_use_timeis_tags()).toBe(false)

    const q_on = new FindKyouQuery()
    q_on.query_id = 'q1'
    q_on.timeis_words = []
    q_on.timeis_not_words = []
    q_on.timeis_tags = ['タグA']
    props.find_kyou_query = q_on
    await flush_watchers()
    expect(view.get_use_timeis()).toBe(true)
    expect(view.get_use_timeis_tags()).toBe(true)
  })

  test('同一query_idのオフ(null)着信ではローカルのキーワードを保持し、query_idが変わればリセットする', async () => {
    const { props, view } = create_view(new FindKyouQuery())

    const q_on = new FindKyouQuery()
    q_on.query_id = 'q1'
    q_on.timeis_words = []
    q_on.timeis_not_words = []
    q_on.timeis_keywords = '作業'
    props.find_kyou_query = q_on
    await flush_watchers()
    expect(view.get_use_timeis()).toBe(true)
    expect(view.get_timeis_keywords()).toBe('作業')

    // チェックオフ: クエリ上は null（キーワード文字列も親からは空で来る想定の最悪ケース）
    const q_off = new FindKyouQuery()
    q_off.query_id = 'q1'
    props.find_kyou_query = q_off
    await flush_watchers()
    expect(view.get_use_timeis()).toBe(false)
    expect(view.get_timeis_keywords(), '同一query_id内の即時トグルで値が復活する').toBe('作業')

    // 別列（query_id変化）へは着信値でリセット
    const q2 = new FindKyouQuery()
    q2.query_id = 'q2'
    props.find_kyou_query = q2
    await flush_watchers()
    expect(view.get_timeis_keywords()).toBe('')
  })
})

// 切り替えは「押すたびに反転」ではなく「選んだほうを入れる」。反転に戻すと、
// 表示とずれた一瞬に押したとき、選んだのと逆が入る
describe('And / Or の切り替え: タグ・状況・状況タグ', () => {
  function create_timeis_view() {
    const emits = vi.fn()
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: new FindKyouQuery(),
      inited: true,
    })
    return { view: useTimeIsQuery({ props: props as never, emits: emits as never }), props, emits }
  }

  function create_tag_view() {
    const emits = vi.fn()
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: new FindKyouQuery(),
      is_use_toggleable: true,
      inited: true,
    })
    return { view: useTagQuery({ props: props as never, emits: emits as never }), props, emits }
  }

  test('タグ: 選んだほうが入り、親へ知らせる', () => {
    const { view, emits } = create_tag_view()
    view.onChangedSearchLogic('and')
    expect(view.get_is_and_search()).toBe(true)
    expect(emits).toHaveBeenLastCalledWith('request_update_and_search_tags', true)
    view.onChangedSearchLogic('and')
    expect(view.get_is_and_search(), '同じほうを選んだら反転した').toBe(true)
    view.onChangedSearchLogic('or')
    expect(view.get_is_and_search()).toBe(false)
    expect(emits).toHaveBeenLastCalledWith('request_update_and_search_tags', false)
  })

  test('状況のワードと状況タグ: 別々に選べる', () => {
    const { view, emits } = create_timeis_view()
    view.onChangedTimeisWordsSearchLogic('and')
    expect(view.get_use_and_search_timeis_words()).toBe(true)
    expect(view.get_use_and_search_timeis_tags(), '状況タグまで変わった').toBe(false)
    expect(emits).toHaveBeenLastCalledWith('request_update_and_search_timeis_word', true)

    view.onChangedTimeisTagsSearchLogic('and')
    view.onChangedTimeisWordsSearchLogic('or')
    expect(view.get_use_and_search_timeis_words()).toBe(false)
    expect(view.get_use_and_search_timeis_tags(), '状況のワードまで変わった').toBe(true)
    expect(emits).toHaveBeenCalledWith('request_update_and_search_timeis_tags', true)
  })

  test('列を切り替えると、その列の条件の And / Or になる', async () => {
    const tag = create_tag_view()
    const timeis = create_timeis_view()
    const query = new FindKyouQuery()
    query.query_id = 'q-and'
    query.tags_and = true
    query.timeis_words = []
    query.timeis_words_and = true
    query.timeis_tags = []
    query.timeis_tags_and = true
    tag.props.find_kyou_query = query
    timeis.props.find_kyou_query = query.clone()
    await flush_watchers()
    expect(tag.view.is_and_search.value).toBe(true)
    expect(timeis.view.cloned_query.value.timeis_words_and).toBe(true)
    expect(timeis.view.cloned_query.value.timeis_tags_and).toBe(true)
  })
})

describe('useCalendarQuery: calendar日付の null 判定とローカル保持', () => {
  function create_view(initial: FindKyouQuery) {
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: initial,
      inited: true,
    })
    const view = useCalendarQuery({ props: props as never, emits: vi.fn() as never })
    return { props, view }
  }

  function make_dated_query(query_id: string): FindKyouQuery {
    const query = new FindKyouQuery()
    query.query_id = query_id
    query.calendar_start_time = new Date(2026, 6, 1)
    query.calendar_end_time = new Date(2026, 6, 3, 23, 59, 59, 999)
    return query
  }

  test('日付非null着信で立ち、日付レンジが構築される', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    expect(view.get_use_calendar(), 'デフォルトクエリは両方null(未使用)').toBe(false)

    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()
    expect(view.get_use_calendar()).toBe(true)
    expect(moment(view.get_start_time()).format('YYYY-MM-DD')).toBe('2026-07-01')
    expect(moment(view.get_end_time()).format('YYYY-MM-DD')).toBe('2026-07-03')
  })

  test('同一query_idの両null着信では日付選択もチェック状態も触らず、query_idが変わればリセットする', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()

    // 同一列での両null着信（チェックオフ / ピッカーでの選択解除）
    const q_off = new FindKyouQuery()
    q_off.query_id = 'q1'
    props.find_kyou_query = q_off
    await flush_watchers()
    expect(view.get_use_calendar(), '着信クエリでチェックを外すと同じ日付の2回クリックでチェックが勝手に外れる').toBe(true)
    expect(moment(view.get_start_time()).format('YYYY-MM-DD'), '同一query_id内の即時トグルで値が復活する').toBe('2026-07-01')

    // 別列（query_id変化）へは着信値（null=選択なし）でリセット
    const q2 = new FindKyouQuery()
    q2.query_id = 'q2'
    props.find_kyou_query = q2
    await flush_watchers()
    expect(view.get_use_calendar()).toBe(false)
    expect(view.get_start_time()).toBeNull()
    expect(view.get_end_time()).toBeNull()
  })

  test('同じ日付の連続クリック（Vuetifyのレンジ解除）でチェックは外れない', async () => {
    const { props, view } = create_view(new FindKyouQuery())

    // 単一日選択の状態。同日なので dates は1要素で保持される
    const single_day = new FindKyouQuery()
    single_day.query_id = 'q1'
    single_day.calendar_start_time = new Date(2026, 7, 1)
    single_day.calendar_end_time = new Date(2026, 7, 1, 23, 59, 59, 999)
    props.find_kyou_query = single_day
    await flush_watchers()
    expect(view.dates.value).toHaveLength(1)
    expect(view.get_use_calendar()).toBe(true)

    // 同じ日付をもう一度クリックすると Vuetify が空配列を返す
    view.clicked_date([])
    expect(view.get_start_time()).toBeNull()
    expect(view.get_end_time()).toBeNull()
    expect(view.get_use_calendar(), '選択が空になってもカレンダー条件は有効なまま').toBe(true)

    // 列のクエリが null/null で返ってきてもチェックは外れない
    const echo = new FindKyouQuery()
    echo.query_id = 'q1'
    props.find_kyou_query = echo
    await flush_watchers()
    expect(view.get_use_calendar()).toBe(true)
    expect(view.get_start_time()).toBeNull()
  })

  test('クリアはローカルの日付選択を捨てる', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()

    view.clicked_clear_calendar_button()
    expect(view.get_start_time(), 'デフォルト期間が未設定だと渡ってくる値はnull/nullなので、ここで消さないと古い選択が残る').toBeNull()
    expect(view.get_end_time()).toBeNull()
  })
})

describe('useCalendarQuery: 期間の開始時刻・終了時刻', () => {
  function create_view(initial: FindKyouQuery) {
    const emits = vi.fn()
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: initial,
      inited: true,
    })
    const view = useCalendarQuery({ props: props as never, emits: emits as never })
    return { props, view, emits }
  }

  function make_dated_query(query_id: string): FindKyouQuery {
    const query = new FindKyouQuery()
    query.query_id = query_id
    query.calendar_start_time = new Date(2026, 6, 1)
    query.calendar_end_time = new Date(2026, 6, 3, 23, 59, 59, 999)
    return query
  }

  // ここが後方互換の基準。デフォルトが変わると、保存済みの全列の検索結果が、エラーも出ずに変わってしまう
  test('時刻を指定しなければ従来どおり 00:00:00.000 / 23:59:59.999', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()

    expect(view.start_time_string.value, '日の境界ちょうどは未指定なので欄は空のまま').toBeNull()
    expect(view.end_time_string.value).toBeNull()
    expect(moment(view.get_start_time()).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-07-01 00:00:00.000')
    expect(moment(view.get_end_time()).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-07-03 23:59:59.999')
  })

  test('開始時刻を入れるとその時刻ちょうどになる', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()

    view.start_time_string.value = '09:00'
    await flush_watchers()
    expect(moment(view.get_start_time()).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-07-01 09:00:00.000')
  })

  // VTimePicker に秒の UI が無いので、HH:mm は「その分の末尾まで」と読む。
  // 18:30:00.000 にすると、ちょうど 18:30 の記録1件しか入らない
  test('終了時刻は指定された分の末尾まで', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()

    view.end_time_string.value = '18:30'
    await flush_watchers()
    expect(moment(view.get_end_time()).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-07-03 18:30:59.999')
  })

  test('時刻付きで着信した列を開き直すと時刻欄が埋まる', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    const query = new FindKyouQuery()
    query.query_id = 'q1'
    query.calendar_start_time = new Date(2026, 6, 1, 9, 0, 0, 0)
    query.calendar_end_time = new Date(2026, 6, 3, 18, 30, 59, 999)
    props.find_kyou_query = query
    await flush_watchers()

    expect(view.start_time_string.value).toBe('09:00')
    expect(view.end_time_string.value).toBe('18:30')
  })

  test('時刻だけ動かしても検索をやり直す', async () => {
    const { props, view, emits } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()
    emits.mockClear()

    view.start_time_string.value = '09:00'
    await flush_watchers()
    const call = emits.mock.calls.find((args) => args[0] === 'request_update_dates')
    expect(call, '時刻だけの変更でも request_update_dates が出る').toBeTruthy()
    expect(moment(call?.[1]).format('HH:mm:ss.SSS')).toBe('09:00:00.000')
  })

  test('日付が選ばれていなければ時刻を動かしても何も出さない', async () => {
    const { view, emits } = create_view(new FindKyouQuery())
    await flush_watchers()
    emits.mockClear()

    view.start_time_string.value = '09:00'
    await flush_watchers()
    expect(emits.mock.calls.filter((args) => args[0] === 'request_update_dates')).toHaveLength(0)
  })

  test('props からの逆同期では emit しない（やり取りが終わらなくなる）', async () => {
    const { props, view, emits } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()
    emits.mockClear()

    const query = new FindKyouQuery()
    query.query_id = 'q2'
    query.calendar_start_time = new Date(2026, 6, 1, 9, 0, 0, 0)
    query.calendar_end_time = new Date(2026, 6, 3, 18, 30, 59, 999)
    props.find_kyou_query = query
    await flush_watchers()

    expect(view.start_time_string.value).toBe('09:00')
    expect(emits.mock.calls.filter((args) => args[0] === 'request_update_dates')).toHaveLength(0)
  })

  test('クリアは時刻欄も空にする', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()
    view.start_time_string.value = '09:00'
    view.end_time_string.value = '18:30'
    await flush_watchers()

    view.clicked_clear_calendar_button()
    expect(view.start_time_string.value).toBeNull()
    expect(view.end_time_string.value).toBeNull()
  })
})

describe('useCalendarQuery: 期間の開始日・終了日の欄', () => {
  function create_view(initial: FindKyouQuery) {
    const emits = vi.fn()
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: initial,
      inited: true,
    })
    const view = useCalendarQuery({ props: props as never, emits: emits as never })
    return { props, view, emits }
  }

  function make_dated_query(query_id: string): FindKyouQuery {
    const query = new FindKyouQuery()
    query.query_id = query_id
    query.calendar_start_time = new Date(2026, 6, 1)
    query.calendar_end_time = new Date(2026, 6, 3, 23, 59, 59, 999)
    return query
  }

  async function create_dated_view() {
    const created = create_view(new FindKyouQuery())
    created.props.find_kyou_query = make_dated_query('q1')
    await flush_watchers()
    created.emits.mockClear()
    return created
  }

  function find_update_dates(emits: ReturnType<typeof vi.fn>) {
    return emits.mock.calls.filter((args) => args[0] === 'request_update_dates')
  }

  test('カレンダーの選択が日付欄へ反映される', async () => {
    const { view } = await create_dated_view()
    expect(view.start_date_string.value).toBe('2026-07-01')
    expect(view.end_date_string.value).toBe('2026-07-03')

    view.clicked_date([new Date(2026, 7, 10), new Date(2026, 7, 20)])
    expect(view.start_date_string.value, 'カレンダーをクリックしても欄が追従する').toBe('2026-08-10')
    expect(view.end_date_string.value).toBe('2026-08-20')
  })

  test('開始日を打ち直すと選択も検索も動く', async () => {
    const { view, emits } = await create_dated_view()

    view.updated_start_date('2026-06-20')

    expect(view.dates.value).toHaveLength(2)
    expect(view.start_date_string.value).toBe('2026-06-20')
    expect(view.end_date_string.value, '直していない側は動かない').toBe('2026-07-03')
    const calls = find_update_dates(emits)
    expect(calls).toHaveLength(1)
    expect(moment(calls[0][1]).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-06-20 00:00:00.000')
    expect(moment(calls[0][2]).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-07-03 23:59:59.999')
  })

  test('終了日を打ち直すと選択も検索も動く', async () => {
    const { view, emits } = await create_dated_view()

    view.updated_end_date('2026-07-31')

    expect(view.start_date_string.value, '直していない側は動かない').toBe('2026-07-01')
    expect(view.end_date_string.value).toBe('2026-07-31')
    const calls = find_update_dates(emits)
    expect(calls).toHaveLength(1)
    expect(moment(calls[0][2]).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-07-31 23:59:59.999')
  })

  test('打った日の月がカレンダーに出る', async () => {
    const { view } = await create_dated_view()

    view.updated_start_date('2024-03-05')

    expect(view.calendar_year.value, '月が動かないと欄とカレンダーが連動して見えない').toBe(2024)
    expect(view.calendar_month.value, 'VDatePicker の month は0始まり').toBe(2)
  })

  test('時刻を入れてあれば日付欄からの指定にも使われる', async () => {
    const { view, emits } = await create_dated_view()
    view.start_time_string.value = '09:00'
    await flush_watchers()
    emits.mockClear()

    view.updated_start_date('2026-06-20')

    const calls = find_update_dates(emits)
    expect(moment(calls[0][1]).format('YYYY-MM-DD HH:mm:ss.SSS')).toBe('2026-06-20 09:00:00.000')
  })

  test('開始日が終了日より後なら、入力した側の1日にそろえる', async () => {
    const { view } = await create_dated_view()

    view.updated_start_date('2026-07-10')

    expect(view.dates.value, '同じ日は1要素。2要素だとVDatePickerがレンジ完了と判断する').toHaveLength(1)
    expect(view.start_date_string.value).toBe('2026-07-10')
    expect(view.end_date_string.value, 'そろえた結果が欄にも出る').toBe('2026-07-10')
  })

  test('日付欄を空にすると範囲ごと消える', async () => {
    const { view, emits } = await create_dated_view()

    view.updated_start_date(null)

    expect(view.dates.value).toHaveLength(0)
    expect(view.get_start_time()).toBeNull()
    expect(view.get_end_time()).toBeNull()
    const calls = find_update_dates(emits)
    expect(calls).toHaveLength(1)
    expect(calls[0][1]).toBeNull()
    expect(calls[0][2]).toBeNull()
  })

  // type="date" は年を4桁0埋めで返すので、年を打っている途中は "0002-07-01" が流れてくる
  test('打ちかけの年では検索をやり直さない', async () => {
    const { view, emits } = await create_dated_view()

    view.updated_start_date('0002-07-01')

    expect(view.dates.value[0], '打ちかけで選択を動かすと、打ち終わる前に検索が何度も走る')
      .toStrictEqual(new Date(2026, 6, 1))
    expect(find_update_dates(emits)).toHaveLength(0)
  })

  test('同じ日を打ち直しても検索をやり直さない', async () => {
    const { view, emits } = await create_dated_view()

    view.updated_start_date('2026-07-01')

    expect(find_update_dates(emits)).toHaveLength(0)
  })

  test('props からの逆同期では emit しない（やり取りが終わらなくなる）', async () => {
    const { props, view, emits } = await create_dated_view()

    const query = new FindKyouQuery()
    query.query_id = 'q2'
    query.calendar_start_time = new Date(2026, 8, 1)
    query.calendar_end_time = new Date(2026, 8, 5, 23, 59, 59, 999)
    props.find_kyou_query = query
    await flush_watchers()

    expect(view.start_date_string.value).toBe('2026-09-01')
    expect(view.end_date_string.value).toBe('2026-09-05')
    expect(find_update_dates(emits)).toHaveLength(0)
  })

  test('クリアは日付欄も空にする', async () => {
    const { view } = await create_dated_view()

    view.clicked_clear_calendar_button()

    expect(view.start_date_string.value).toBeNull()
    expect(view.end_date_string.value).toBeNull()
  })
})

describe('useTagQuery / useRepQuery: 見出しのチェック（tags / reps の null 判定）', () => {
  function make_rep_application_config(): Record<string, unknown> {
    const config: Record<string, unknown> = {
      tag_struct: { key: '', tag_name: '', check_when_inited: false, is_checked: false, indeterminate: false, is_force_hide: false, children: [] },
      rep_struct: { key: '', rep_name: '', check_when_inited: false, is_checked: false, indeterminate: false, children: [] },
      device_struct: { key: '', device_name: '', check_when_inited: false, is_checked: false, indeterminate: false, children: [] },
      rep_type_struct: { key: '', rep_type_name: '', check_when_inited: false, is_checked: false, indeterminate: false, children: [] },
    }
    config.clone = () => ({ ...config })
    return config
  }

  function create_tag_view(initial: FindKyouQuery, is_use_toggleable: boolean) {
    const emits = vi.fn()
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: initial,
      inited: true,
      is_use_toggleable: is_use_toggleable,
    })
    const view = useTagQuery({ props: props as never, emits: emits as never })
    return { props, view, emits }
  }

  function create_rep_view(initial: FindKyouQuery, is_use_toggleable: boolean) {
    const emits = vi.fn()
    const props = reactive({
      application_config: make_rep_application_config(),
      find_kyou_query: initial,
      inited: true,
      is_use_toggleable: is_use_toggleable,
    })
    const view = useRepQuery({ props: props as never, emits: emits as never })
    return { props, view, emits }
  }

  test('外せるタグの見出しは、tags に null が渡ると外れ、非null で付く。付け外しを上げる', async () => {
    const off = new FindKyouQuery()
    off.tags = null
    const { props, view, emits } = create_tag_view(off, true)
    expect(view.get_use_tag(), 'tags=null で開いた列は見出しが外れている').toBe(false)

    const on = new FindKyouQuery()
    on.tags = ['TagA']
    props.find_kyou_query = on
    await flush_watchers()
    expect(view.get_use_tag()).toBe(true)

    view.use_tag.value = false
    view.onChangedUseTag()
    expect(emits).toHaveBeenCalledWith('request_update_use_tag', false)
  })

  test('外せないタグの見出し（検索条件エディタ）は tags が null でも立ったままで、何も上げない', async () => {
    const off = new FindKyouQuery()
    off.tags = null
    const { view, emits } = create_tag_view(off, false)
    expect(view.get_use_tag()).toBe(true)
    view.onChangedUseTag()
    expect(emits).not.toHaveBeenCalledWith('request_update_use_tag', expect.anything())
  })

  test('外せる記録保存場所の見出しは、reps に null が渡ると外れ、非null で付く。付け外しを上げる', async () => {
    const { props, view, emits } = create_rep_view(new FindKyouQuery(), true)
    expect(view.get_use_rep(), 'コンストラクタのデフォルト値の reps は [] なので立っている').toBe(true)

    const off = new FindKyouQuery()
    off.reps = null
    props.find_kyou_query = off
    await flush_watchers()
    expect(view.get_use_rep()).toBe(false)

    view.use_rep.value = true
    view.onChangedUseRep()
    expect(emits).toHaveBeenCalledWith('request_update_use_rep', true)
  })

  test('外せない記録保存場所の見出しは reps が null でも立ったまま', async () => {
    const off = new FindKyouQuery()
    off.reps = null
    const { view } = create_rep_view(off, false)
    expect(view.get_use_rep()).toBe(true)
  })
})

describe('useMapQuery: 地図3値の null 判定とローカル保持', () => {
  function create_view(initial: FindKyouQuery) {
    const props = reactive({
      gkill_api: { get_google_map_api_key: () => '' },
      application_config: make_fake_application_config(),
      find_kyou_query: initial,
    })
    const emits = vi.fn()
    const view = useMapQuery({ props: props as never, emits: emits as never })
    return { props, view, emits }
  }

  test('非nullが渡るとチェックが付いて座標が同期され、nullが渡ると座標を保持してチェックだけ外れる', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    expect(view.get_use_map()).toBe(false)

    const q_on = new FindKyouQuery()
    q_on.query_id = 'q1'
    q_on.map_latitude = 10.5
    q_on.map_longitude = 20.25
    q_on.map_radius = 300
    props.find_kyou_query = q_on
    await flush_watchers()
    expect(view.get_use_map()).toBe(true)
    expect(view.get_latitude()).toBe(10.5)
    expect(view.get_longitude()).toBe(20.25)
    expect(view.get_radius()).toBe(300)

    const q_off = new FindKyouQuery()
    q_off.query_id = 'q1'
    props.find_kyou_query = q_off
    await flush_watchers()
    expect(view.get_use_map()).toBe(false)
    expect(view.get_latitude(), 'null着信(未使用)ではローカル座標を保持する').toBe(10.5)
    expect(view.get_longitude()).toBe(20.25)
    expect(view.get_radius()).toBe(300)
  })

  test('3値そろわない半端な着信ではチェックが立たない', async () => {
    // サーバのゲート(HasMapFilter)は緯度・経度・半径の3値そろって初めて有効。
    // 緯度だけで立ててしまうと「チェックは入っているのに絞り込まれない」表示になる
    const { props, view } = create_view(new FindKyouQuery())

    const q_partial = new FindKyouQuery()
    q_partial.query_id = 'q1'
    q_partial.map_latitude = 10.5
    props.find_kyou_query = q_partial
    await flush_watchers()
    expect(view.get_use_map(), '緯度だけではサーバが地図フィルタを適用しない').toBe(false)

    const q_no_radius = new FindKyouQuery()
    q_no_radius.query_id = 'q2'
    q_no_radius.map_latitude = 10.5
    q_no_radius.map_longitude = 20.25
    props.find_kyou_query = q_no_radius
    await flush_watchers()
    expect(view.get_use_map(), '半径が無ければ地図フィルタは成立しない').toBe(false)
  })

  function make_map_query(query_id: string, latitude: number | null): FindKyouQuery {
    const q = new FindKyouQuery()
    q.query_id = query_id
    q.map_latitude = latitude
    q.map_longitude = latitude === null ? null : 20.25
    q.map_radius = latitude === null ? null : 300
    return q
  }

  function click_map(view: ReturnType<typeof useMapQuery>, latitude: number, longitude: number): void {
    view.handle_map_click({ latLng: { lat: () => latitude, lng: () => longitude } } as never)
  }

  test('チェックしただけでは絞り込まず、地図を押したらそこで絞り込む', () => {
    const { view } = create_view(make_map_query('q1', null))
    view.use_map.value = true
    expect(view.get_use_map(), '場所を選んでいないのに、最初に映る場所の周辺だけに絞られる').toBe(false)
    expect(view.is_area_selected.value).toBe(false)
    expect(view.circle.value.visible, '絞り込んでいないのに範囲の円を出さない').toBe(false)

    click_map(view, 10.5, 20.25)
    expect(view.get_use_map()).toBe(true)
    expect(view.get_latitude()).toBe(10.5)
    expect(view.get_longitude()).toBe(20.25)
    expect(view.circle.value.visible).toBe(true)
  })

  test('場所を選ぶ前にほかの条件を変えても、チェックは外れない', async () => {
    const { props, view } = create_view(make_map_query('q1', null))
    view.use_map.value = true

    const q_keyword = make_map_query('q1', null)
    q_keyword.keywords = 'テスト'
    props.find_kyou_query = q_keyword
    await flush_watchers()
    expect(view.use_map.value).toBe(true)
    expect(view.get_use_map()).toBe(false)
  })

  test('別の列へ移ったら、チェックも選んだ場所も引き継がない', async () => {
    const { props, view } = create_view(make_map_query('q1', 10.5))
    expect(view.get_use_map()).toBe(true)

    props.find_kyou_query = make_map_query('q2', null)
    await flush_watchers()
    expect(view.use_map.value).toBe(false)
    view.use_map.value = true
    expect(view.get_use_map(), '前の列で選んだ場所で絞り込んでしまう').toBe(false)
  })

  test('最初から場所の条件があれば、その場所で絞り込み、円を出す', () => {
    const { view } = create_view(make_map_query('q1', 10.5))
    expect(view.get_use_map()).toBe(true)
    expect(view.get_latitude()).toBe(10.5)
    expect(view.get_longitude()).toBe(20.25)
    expect(view.get_radius()).toBe(300)
    expect(view.circle.value.visible, 'どこで絞り込んでいるか分からない').toBe(true)
  })

  test('チェックを外して入れ直すと、選んだ場所で絞り込む', async () => {
    const { props, view } = create_view(make_map_query('q1', 10.5))
    view.use_map.value = false
    props.find_kyou_query = make_map_query('q1', null)
    await flush_watchers()
    view.use_map.value = true
    expect(view.get_use_map()).toBe(true)
    expect(view.get_latitude()).toBe(10.5)
  })

  test('クリアすると、場所を選ぶ前のチェックも、選んだ場所も戻る', () => {
    const { view, emits } = create_view(make_map_query('q1', null))
    view.use_map.value = true
    view.onClickedClear()
    expect(view.use_map.value, '条件が変わらないクリアでは props が届かないので、自分で外す').toBe(false)
    expect(emits).toHaveBeenCalledWith('request_clear_map_query')

    view.use_map.value = true
    click_map(view, 10.5, 20.25)
    view.onClickedClear()
    view.use_map.value = true
    expect(view.get_use_map()).toBe(false)
  })

  test('全体を戻す操作では、場所を選ぶ前のチェックだけを外す', () => {
    const { view } = create_view(make_map_query('q1', null))
    view.use_map.value = true
    view.uncheck_if_area_not_selected()
    expect(view.use_map.value).toBe(false)

    const selected = create_view(make_map_query('q1', 10.5)).view
    selected.uncheck_if_area_not_selected()
    expect(selected.get_use_map(), '選んだ場所の条件は、届いた条件に従う').toBe(true)
  })
})

describe('usePeriodOfTimeQuery: week_of_days の null 判定', () => {
  function create_view(initial: FindKyouQuery) {
    const props = reactive({
      application_config: make_fake_application_config(),
      find_kyou_query: initial,
    })
    const view = usePeriodOfTimeQuery({ props: props as never, emits: vi.fn() as never })
    return { props, view }
  }

  test('week_of_days に非nullが渡ると true になり、nullが渡ると false になる', async () => {
    const { props, view } = create_view(new FindKyouQuery())
    expect(view.get_use_period_of_time()).toBe(false)

    const q_on = new FindKyouQuery()
    q_on.query_id = 'q1'
    q_on.period_of_time_week_of_days = [1, 2]
    props.find_kyou_query = q_on
    await flush_watchers()
    expect(view.get_use_period_of_time()).toBe(true)
    expect(view.get_period_of_time_week_of_days()).toEqual([1, 2])

    const q_off = new FindKyouQuery()
    q_off.query_id = 'q1'
    props.find_kyou_query = q_off
    await flush_watchers()
    expect(view.get_use_period_of_time()).toBe(false)
    expect(view.week_of_days.value, 'null着信でローカルの選択は空に戻る').toEqual([])
  })

  // 時間帯にチェックを入れた直後は曜日が未選択で、そのまま [] を送ると「0件指定」になる
  // （曜日を押すまで対象なし）。画面の未選択は全曜日(=曜日制限なし)として送り、
  // 1つ押せばその曜日だけになる。「水を1回押しても出ない」の調査で見つけた
  test('曜日が未選択なら全曜日(制限なし)を送り、1つ押せばその曜日だけになる', async () => {
    const emits = vi.fn()
    const props = reactive({ application_config: make_fake_application_config(), find_kyou_query: new FindKyouQuery() })
    const view = usePeriodOfTimeQuery({ props: props as never, emits: emits as never })

    expect(view.get_period_of_time_week_of_days(), '未選択は [] ではなく全7曜日').toEqual([0, 1, 2, 3, 4, 5, 6])

    view.week_of_days.value = [3]
    await flush_watchers()
    expect(view.get_period_of_time_week_of_days(), '1つ押せばその曜日だけ').toEqual([3])
    expect(emits).toHaveBeenLastCalledWith('request_update_period_of_time', null, null, [3])

    view.week_of_days.value = []
    await flush_watchers()
    expect(view.get_period_of_time_week_of_days(), '全部外せばまた全曜日').toEqual([0, 1, 2, 3, 4, 5, 6])
    expect(emits).toHaveBeenLastCalledWith('request_update_period_of_time', null, null, [0, 1, 2, 3, 4, 5, 6])
  })

  // 時刻欄を空に戻す手段は欄の中の ×（clearable）だけ（ADR-0419）。
  // × が入れるのは "" で、null ではない ―― null を入れると
  // get_period_of_time_*_time_second の === "" 判定で検出できず、NaN の秒が条件に入る
  test('時刻の × で未指定（null）へ戻る', async () => {
    const emits = vi.fn()
    const props = reactive({ application_config: make_fake_application_config(), find_kyou_query: new FindKyouQuery() })
    const view = usePeriodOfTimeQuery({ props: props as never, emits: emits as never })

    view.period_of_time_start_time_string.value = '09:00'
    view.period_of_time_end_time_string.value = '18:00'
    await flush_watchers()
    expect(view.get_period_of_time_start_time_second()).not.toBeNull()
    expect(view.get_period_of_time_end_time_second()).not.toBeNull()

    view.period_of_time_start_time_string.value = ''
    view.period_of_time_end_time_string.value = ''
    await flush_watchers()
    expect(view.get_period_of_time_start_time_second(), '× で開始時刻が未指定へ戻らない').toBeNull()
    expect(view.get_period_of_time_end_time_second(), '× で終了時刻が未指定へ戻らない').toBeNull()
    expect(emits).toHaveBeenLastCalledWith('request_update_period_of_time', null, null, [0, 1, 2, 3, 4, 5, 6])
  })

  test('全7曜日が戻ってきてもローカルの未選択は保つ（次の1押しが「その曜日だけ」になる）', async () => {
    const props = reactive({ application_config: make_fake_application_config(), find_kyou_query: new FindKyouQuery() })
    const view = usePeriodOfTimeQuery({ props: props as never, emits: vi.fn() as never })

    // 時間帯チェック直後のやり取り: 全曜日で検索した結果が props に戻る
    const q_all = new FindKyouQuery()
    q_all.query_id = 'q1'
    q_all.period_of_time_week_of_days = [0, 1, 2, 3, 4, 5, 6]
    props.find_kyou_query = q_all
    await flush_watchers()
    expect(view.get_use_period_of_time()).toBe(true)
    expect(view.week_of_days.value, '全点灯へ書き換えない').toEqual([])
    expect(view.get_period_of_time_week_of_days()).toEqual([0, 1, 2, 3, 4, 5, 6])

    // 利用者が明示的に全部押した状態も、全曜日の条件が戻ってきても変えない
    view.week_of_days.value = [6, 5, 4, 3, 2, 1, 0]
    await flush_watchers()
    const q_all2 = new FindKyouQuery()
    q_all2.query_id = 'q1'
    q_all2.period_of_time_week_of_days = [6, 5, 4, 3, 2, 1, 0]
    props.find_kyou_query = q_all2
    await flush_watchers()
    expect(view.week_of_days.value).toEqual([6, 5, 4, 3, 2, 1, 0])

    // 全曜日でない着信（保存条件の復元・別の列へのフォーカス切替）は従来どおり上書きする
    const q_some = new FindKyouQuery()
    q_some.query_id = 'q2'
    q_some.period_of_time_week_of_days = [1, 2]
    props.find_kyou_query = q_some
    await flush_watchers()
    expect(view.week_of_days.value).toEqual([1, 2])
    expect(view.get_period_of_time_week_of_days()).toEqual([1, 2])

    // 旧UIが保存した [] (0件指定) は、そのまま復元すると未選択=全曜日として次回送られる
    const q_empty = new FindKyouQuery()
    q_empty.query_id = 'q3'
    q_empty.period_of_time_week_of_days = []
    props.find_kyou_query = q_empty
    await flush_watchers()
    expect(view.week_of_days.value).toEqual([])
    expect(view.get_period_of_time_week_of_days()).toEqual([0, 1, 2, 3, 4, 5, 6])
  })
})

// FindKyouQuery 本体の null 判定の意味（全クエリコンポーザブルの前提）
describe('FindKyouQuery null判定の意味', () => {
  test('コンストラクタのデフォルト値: nullable群はnull、tags/repsは[](有効・チェック0個=0件)', () => {
    const query = new FindKyouQuery()
    expect(query.words).toBeNull()
    expect(query.not_words).toBeNull()
    expect(query.timeis_words).toBeNull()
    expect(query.timeis_not_words).toBeNull()
    expect(query.timeis_tags).toBeNull()
    expect(query.rep_types).toBeNull()
    expect(query.map_latitude).toBeNull()
    expect(query.map_longitude).toBeNull()
    expect(query.map_radius).toBeNull()
    expect(query.calendar_start_time).toBeNull()
    expect(query.calendar_end_time).toBeNull()
    expect(query.playing_time).toBeNull()
    expect(query.period_of_time_start_time_second).toBeNull()
    expect(query.period_of_time_end_time_second).toBeNull()
    expect(query.period_of_time_week_of_days).toBeNull()
    expect(query.mi_board_name, 'null=「すべて」').toBeNull()
    // 旧 use_tags=true+tags=[] / use_reps=true+reps=[] の厳密等価
    // （ダッシュボード等がコンストラクタのデフォルト値のままサーバへ送るため）
    expect(query.tags).toEqual([])
    expect(query.reps).toEqual([])
  })

  test('clone は null と [] を相互変換しない', () => {
    const query = new FindKyouQuery()
    query.words = []
    query.timeis_tags = null
    query.tags = null
    query.reps = ['rep1']
    const cloned = query.clone()
    expect(cloned.words).toEqual([])
    expect(cloned.words, '配列はコピーされ参照を共有しない').not.toBe(query.words)
    expect(cloned.timeis_tags).toBeNull()
    expect(cloned.tags).toBeNull()
    expect(cloned.reps).toEqual(['rep1'])
  })

  test('parse_find_kyou_query は旧形式(use_*入り)を正規化し、旧キーを残さない', () => {
    const legacy = {
      query_id: 'q-legacy',
      use_words: true, keywords: '写真 -除外', words: null, not_words: null,
      use_tags: false, tags: ['旅行'],
      use_reps: true, reps: null,
      use_calendar: false, calendar_start_time: '2026-07-01T00:00:00.000Z',
      use_map: false, map_latitude: 35, map_longitude: 139, map_radius: 500,
      use_timeis: false, timeis_words: ['作業'],
      use_mi_board_name: false, mi_board_name: 'ボード',
      use_update_time: false, update_time: '2020-01-01T00:00:00.000Z',
    }
    const parsed = FindKyouQuery.parse_find_kyou_query(legacy)
    expect(parsed.words, 'use=trueで値がnullなら[]にする(空指定という旧挙動を保つ)').toEqual([])
    expect(parsed.not_words).toEqual([])
    expect(parsed.reps).toEqual([])
    expect(parsed.tags, 'use=falseならnull(未使用)').toBeNull()
    expect(parsed.calendar_start_time).toBeNull()
    expect(parsed.map_latitude).toBeNull()
    expect(parsed.timeis_words).toBeNull()
    expect(parsed.mi_board_name).toBeNull()
    const keys = Object.keys(parsed)
    expect(keys.filter((key) => key.startsWith('use_')), '旧キーがインスタンスへ混入するとdeep_equalsのキー数比較が合わなくなる').toEqual([])
    expect(keys).not.toContain('update_time')
  })

  test('parse_find_kyou_query は新形式JSONを変えずに復元する(localStorageへの保存と読み込み)', () => {
    const query = new FindKyouQuery()
    query.query_id = 'q-roundtrip'
    query.keywords = '写真'
    query.words = ['写真']
    query.not_words = []
    query.tags = ['旅行']
    query.reps = null
    query.rep_types = ['mi']
    query.timeis_tags = []
    query.calendar_start_time = new Date(2026, 6, 1)
    query.calendar_end_time = new Date(2026, 6, 3, 23, 59, 59, 999)
    query.map_latitude = 35.65
    query.map_longitude = 139.74
    query.map_radius = 500
    query.playing_time = new Date(2026, 6, 2, 12, 0)
    query.period_of_time_week_of_days = []
    query.mi_board_name = 'ボードA'

    const restored = FindKyouQuery.parse_find_kyou_query(JSON.parse(JSON.stringify(query)))
    expect(deep_equals(restored, query), 'JSONにして戻したときに null/[]/日付が変わってはいけない').toBe(true)
  })
})
