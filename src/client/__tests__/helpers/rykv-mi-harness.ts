/**
 * useRykvColumns / useMiColumns の「列×検索」テスト用ハーネス。
 *
 * - get_kyous を deferred 化し、解決順を試験側が制御してレースを決定論的に再現する
 * - v-for テンプレートref (kyou_list_views) には query_id を返す fake を手動注入する
 * - saved querys / scroll indexs は in-memory に置き換える
 *
 * vi.mock はモジュールごとにホイストされるため、ここでは行わない。
 * 各テストファイル側で @/i18n・@/router・@/classes/delete-gkill-cache・
 * @/classes/kyou-reload 等を mock してからこのヘルパーを使うこと。
 */
import { vi } from 'vitest'
import { reactive } from 'vue'
import { createMockGkillAPI } from './mock-api'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'

export interface PendingGetKyous {
  req: { query: FindKyouQuery }
  resolve: (res: { kyous: unknown[]; messages: unknown[]; errors: unknown[] }) => void
}

/** 列ビュー(rykv/mi)用のモックAPI。get_kyous は resolve するまで完了しない */
export function createColumnViewMockApi() {
  let uuid_count = 0
  const pending_get_kyous: PendingGetKyous[] = []
  // キーは column_state_instance_key（空文字＝従来キー＝単独ページと1枚目）
  const saved = {
    rykv_querys: {} as Record<string, unknown[]>,
    mi_querys: {} as Record<string, unknown[]>,
    rykv_scrolls: {} as Record<string, number[]>,
    mi_scrolls: {} as Record<string, number[]>,
    known_tag_names: {} as Record<string, string[]>,
  }
  const api = {
    ...createMockGkillAPI(),
    // デフォルトモックは固定UUIDを返すため、query_idの一意性を試験できるよう連番にする
    generate_uuid: vi.fn(() => `generated-uuid-${++uuid_count}`),
    delete_updated_gkill_caches: vi.fn().mockResolvedValue(undefined),
    get_kyous: vi.fn(
      (req: { query: FindKyouQuery }) =>
        new Promise((resolve) => {
          pending_get_kyous.push({ req, resolve: resolve as PendingGetKyous['resolve'] })
        }),
    ),
    // 保存領域は本番と同じく**枝番ごと**に分ける。1つの箱にしてしまうと、
    // 2インスタンスが互いを上書きする不具合をテストが見逃す
    get_saved_rykv_find_kyou_querys: vi.fn((instance_key: string) => saved.rykv_querys[instance_key ?? ''] ?? []),
    set_saved_rykv_find_kyou_querys: vi.fn((querys: unknown[], instance_key: string) => {
      saved.rykv_querys[instance_key ?? ''] = querys.concat()
    }),
    get_saved_rykv_scroll_indexs: vi.fn((instance_key: string) => saved.rykv_scrolls[instance_key ?? ''] ?? []),
    set_saved_rykv_scroll_indexs: vi.fn((indexs: number[], instance_key: string) => {
      saved.rykv_scrolls[instance_key ?? ''] = indexs.concat()
    }),
    get_saved_mi_find_kyou_querys: vi.fn((instance_key: string) => saved.mi_querys[instance_key ?? ''] ?? []),
    set_saved_mi_find_kyou_querys: vi.fn((querys: unknown[], instance_key: string) => {
      saved.mi_querys[instance_key ?? ''] = querys.concat()
    }),
    get_saved_mi_scroll_indexs: vi.fn((instance_key: string) => saved.mi_scrolls[instance_key ?? ''] ?? []),
    set_saved_mi_scroll_indexs: vi.fn((indexs: number[], instance_key: string) => {
      saved.mi_scrolls[instance_key ?? ''] = indexs.concat()
    }),
    // 列の条件を保存したときのタグ名の一覧（saved-column-tag-reconcile.ts）。本番と同じく画面と枝番ごとに分ける
    get_saved_column_known_tag_names: vi.fn((view: string, instance_key: string) => {
      const tag_names = saved.known_tag_names[`${view}:${instance_key ?? ''}`]
      return tag_names ? { kind: 'snapshot', tag_names: tag_names.concat() } : { kind: 'legacy' }
    }),
    set_saved_column_known_tag_names: vi.fn((view: string, tag_names: string[], instance_key: string) => {
      saved.known_tag_names[`${view}:${instance_key ?? ''}`] = tag_names.concat()
    }),
  }
  return { api, pending_get_kyous }
}

export interface FakeKyouListView {
  get_query_id: () => string
  set_loading: ReturnType<typeof vi.fn>
  get_is_loading: () => boolean
  scroll_to: ReturnType<typeof vi.fn>
  scroll_to_time: ReturnType<typeof vi.fn>
  scroll_to_kyou: ReturnType<typeof vi.fn>
}

/** KyouListView の defineExpose 相当の fake */
export function makeFakeKyouListView(query_id: string): FakeKyouListView {
  let is_loading = false
  return {
    get_query_id: () => query_id,
    set_loading: vi.fn((loading: boolean) => {
      is_loading = loading
    }),
    get_is_loading: () => is_loading,
    scroll_to: vi.fn(),
    scroll_to_time: vi.fn(),
    scroll_to_kyou: vi.fn(),
  }
}

export function makeColumnQuery(query_id: string): FindKyouQuery {
  const query = new FindKyouQuery()
  query.query_id = query_id
  return query
}

/**
 * 列ビュー用の ApplicationConfig もどき。
 *
 * `is_loaded` はデフォルト false。列ビューの init() は
 * `watch(() => props.application_config.is_loaded)` で起動するので、
 * 初期化を起こすテストは props を reactive で組んでこれを true にすること
 * (`makeColumnViewProps` + `finish_application_config_load` を使う)。
 */
export function makeViewApplicationConfig(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    is_loaded: false,
    rykv_hot_reload: true,
    rykv_image_list_column_number: 3,
    device: 'test-device',
    user_id: 'testuser',
    is_show_share_footer: false,
    // 本物の ApplicationConfig は tag_struct を必ず持つ（コンストラクタで作る）。
    // 消すと、これを読む処理（新規タグの既知判定など）がテストでだけ例外になる
    tag_struct: { key: '__root__', name: '', tag_name: '', is_dir: true, children: [] },
    ...overrides,
  }
}

/**
 * 列ビュー(rykv / mi)の props。reactive で組むので、
 * `finish_application_config_load` の書き込みが init のwatchへ届く。
 */
export function makeColumnViewProps(
  api: unknown,
  config_overrides: Record<string, unknown> = {},
  extra: Record<string, unknown> = {},
): Record<string, unknown> {
  return reactive({
    gkill_api: api,
    application_config: makeViewApplicationConfig(config_overrides),
    app_title_bar_height: 50,
    app_content_height: 600,
    app_content_width: 800,
    // 単独ページとしての挙動がデフォルト。ポート(rudbeckia)に載せたケースは extra で上書きする。
    // いまはラッパ（use-rykv-view / use-mi-view）側の prop なので列は読まないが、
    // ポートのケースを書くテストが同じ表で props を組めるように残してある
    is_hosted_in_dialog: false,
    // 空文字＝従来キー（単独ページと1枚目）。2枚目以降のケースは extra で '2' などを渡す
    column_state_instance_key: '',
    // 列（use-rykv-columns / use-mi-columns）は「何ができるか」を props で受け取る。
    // 普段使う画面と同じ値をデフォルトにする（HTML 出力の場合は extra で上書きする）。
    // rykv と mi で props の集合が違う（mi に集計・マップ・列の「＋」が無く、
    // 代わりにボードの D&D とボードの列を開く可否がある）ので、両方の和集合を入れてある。
    // 相手が宣言していない prop は余剰プロパティとして無害
    application_config_load_failed: false,
    enable_context_menu: true,
    enable_add_column: true,
    enable_keyboard_shortcuts: true,
    is_readonly_mi_check: false,
    show_column_footer: true,
    show_rep_name: true,
    show_timeis_playing_end_button: true,
    is_dnote_available: true,
    is_map_available: true,
    is_sidebar_available: true,
    // mi だけが持つもの
    enable_open_board_column: true,
    enable_board_drag_drop: true,
    ...extra,
  })
}

/** ApplicationConfig の読み込み完了。列ビューの init() はこれで起動する */
export function finish_application_config_load(props: Record<string, unknown>): void {
  (props.application_config as Record<string, unknown>).is_loaded = true
}

/** composable の返り値のうちハーネスが触る部分 */
export interface ColumnViewLike {
  inited: { value: boolean }
  querys: { value: FindKyouQuery[] }
  match_kyous_list: { value: unknown[][] }
  focused_column_index: { value: number }
  focused_query: { value: FindKyouQuery }
  kyou_list_views: { value: FakeKyouListView[] }
  query_editor_sidebar: { value: unknown }
  is_restoring_columns?: { value: boolean }
  is_view_ready?: { value: boolean }
}

/**
 * init() を経由せず、列の状態を直接組み立てる。
 * 返り値は query_id → fake list view のマップ(スパイの検証用)
 */
export function setupColumns(
  view: ColumnViewLike,
  querys: FindKyouQuery[],
  lists: unknown[][],
): Map<string, FakeKyouListView> {
  const fakes = new Map<string, FakeKyouListView>()
  view.querys.value = querys
  view.match_kyous_list.value = lists
  view.kyou_list_views.value = querys.map((query) => {
    const fake = makeFakeKyouListView(query.query_id)
    fakes.set(query.query_id, fake)
    return fake
  })
  view.focused_column_index.value = 0
  view.focused_query.value = querys[0]
  view.inited.value = true
  return fakes
}

/**
 * init() 経由の試験用。列は init() が作るので、テンプレートrefだけを後から設定する。
 * setupColumns と違い querys / match_kyous_list には触らない。
 */
export function attachFakeKyouListViews(
  view: ColumnViewLike,
  query_ids: string[],
): Map<string, FakeKyouListView> {
  const fakes = new Map<string, FakeKyouListView>()
  view.kyou_list_views.value = query_ids.map((query_id) => {
    const fake = makeFakeKyouListView(query_id)
    fakes.set(query_id, fake)
    return fake
  })
  return fakes
}

/** microtask と setTimeout(0) を消化して nextTick / await を進める */
export async function flushAsync(times = 20): Promise<void> {
  for (let i = 0; i < times; i++) {
    await Promise.resolve()
    await new Promise((resolve) => setTimeout(resolve, 0))
  }
}
