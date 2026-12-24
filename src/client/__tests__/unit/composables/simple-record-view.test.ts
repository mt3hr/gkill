/**
 * 記録ビュー（simple_record_view。ADR-0423）の検証。
 *
 * 記録ビューは rykv の列の仕組みを使わない別実装なので、列の仕組みが守っている決まりのうち
 * 必要なものを自前で実装し直している。ここではそれが正しく動いていることを見る:
 *
 * 1. 検索条件の組み立て（`build_simple_record_view_query`）。タグを選んでいなければ絞らない（null）・
 *    期間は外す・強制的に隠すタグは適用する・ワードは全部を含む
 * 2. ApplicationConfig を読み終えるまで検索しない
 * 3. 後から始めた検索の結果を、先に始めた検索の結果が上書きしない
 * 4. 追加した記録は差し込む。ワードで絞っているときなど判定できないときも取得し直さず、
 *    再読込を促す通知を出す（ADR-0424）
 * 5. 削除は一覧から in-place で除く
 * 6. 「詳細表示」は rykv を開くだけ（条件は引き継がない）
 * 7. サイドバーはタグを初期チェックせず、選んだタグを条件として上げる
 */
import { describe, expect, test, vi, beforeEach, afterEach } from 'vitest'

// req_res は GkillAPIRequest を継承する。GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の
// 循環importがあるため、本番同様に gkill-api を先に評価させる
import '@/classes/api/gkill-api'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
// router は全ページを引き込むので、この画面が使う replace だけ差し替える
vi.mock('@/router', () => ({
    default: { replace: vi.fn(), push: vi.fn() },
}))
vi.mock('@/classes/use-dialog-history-stack', () => ({
    reset_dialog_history: vi.fn().mockResolvedValue(undefined),
}))
// 「検索」の長押し（キャッシュを更新して検索）で SW キャッシュを消す。呼ばれ方だけ見る
vi.mock('@/classes/delete-gkill-cache', () => ({
    default: vi.fn().mockResolvedValue(undefined),
    delete_gkill_kyou_caches: vi.fn().mockResolvedValue(undefined),
    delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
    delete_gkill_all_tag_names_cache: vi.fn().mockResolvedValue(undefined),
    delete_gkill_attached_datas_cache: vi.fn().mockResolvedValue(undefined),
}))
vi.mock('@/classes/use-scoped-enter-for-kftl', () => ({ useScopedEnterForKFTL: vi.fn() }))
vi.mock('@/classes/use-scoped-ctrl-v-for-clipboard', () => ({ useScopedCtrlVForClipboard: vi.fn() }))
// 再取得の手順そのものは kyou-reload.test.ts が見る。ここでは呼ばれ方だけ見る
vi.mock('@/classes/kyou-reload', () => ({
    new_reload_batch: vi.fn(() => 1),
    refresh_kyou: vi.fn(),
    refresh_kyou_in_list: vi.fn(),
}))

import { createApp, defineComponent, h, nextTick, reactive, toRaw } from 'vue'
import router from '@/router'
import { useSimpleRecordView } from '@/classes/use-simple-record-view'
import { useSimpleRecordViewQuerySidebar } from '@/classes/use-simple-record-view-query-sidebar'
import { build_simple_record_view_query, type SimpleRecordViewCondition } from '@/classes/simple-record-view-query'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import { GkillAPI } from '@/classes/api/gkill-api'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'
import { refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import { reset_reload_needed_notice_for_test } from '@/classes/reload-needed-notice'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { CheckState } from '@/pages/views/check-state'
import type { Kyou } from '@/classes/datas/kyou'
import type { FoldableStructModel } from '@/pages/views/foldable-struct-model'
import type { SimpleRecordViewProps } from '@/pages/views/simple-record-view-props'
import type { SimpleRecordViewEmits } from '@/pages/views/simple-record-view-emits'
import type { SimpleRecordViewQuerySidebarProps } from '@/pages/views/simple-record-view-query-sidebar-props'
import type { SimpleRecordViewQuerySidebarEmits } from '@/pages/views/simple-record-view-query-sidebar-emits'

const refresh_kyou_mock = vi.mocked(refresh_kyou)

/**
 * 条件組み立ての検査用: 見出しは3つとも付けた状態（ワードなし・タグなし・記録分類は設定の初期チェックのまま）に、
 * 見たいところだけ上書きする。サイドバーのデフォルト（見出しは3つとも外れている）は sidebar_condition() で書く
 */
function cond(overrides: Partial<SimpleRecordViewCondition> = {}): SimpleRecordViewCondition {
    return { tags: [], keywords: '', rep_types: null, use_keywords: true, use_rep_types: true, use_tags: true, ...overrides }
}

/** サイドバーが上げる条件のデフォルト（見出しは3つとも外れ、ツリーは設定の初期チェック）に、見たいところだけ上書きする */
function sidebar_condition(overrides: Partial<SimpleRecordViewCondition> = {}): SimpleRecordViewCondition {
    return { tags: ['TagA'], keywords: '', rep_types: ['Kmemo'], use_keywords: false, use_rep_types: false, use_tags: false, ...overrides }
}

function tag_node(tag_name: string, options?: { check_when_inited?: boolean, is_force_hide?: boolean }): TagStructElementData {
    const node = new TagStructElementData()
    node.id = tag_name
    node.key = tag_name
    node.name = tag_name
    node.tag_name = tag_name
    node.check_when_inited = options?.check_when_inited ?? false
    node.is_force_hide = options?.is_force_hide ?? false
    return node
}

function make_application_config(options?: { rykv_default_period?: number }): ApplicationConfig {
    const application_config = new ApplicationConfig()
    application_config.is_loaded = true
    application_config.rykv_default_period = options?.rykv_default_period ?? -1
    const root = tag_node('__root__')
    root.is_dir = true
    // TagA は初期チェックのタグ。記録ビューのタグのツリーもここから始まる（見出しを付けるまでは絞らない）
    root.children = [tag_node('TagA', { check_when_inited: true }), tag_node('TagB'), tag_node('TagHidden', { is_force_hide: true })]
    application_config.tag_struct = root
    // 保管場所は rykv のデフォルトと同じく設定のツリーから選ぶ（種類 × 端末）。ツリーが無いと reps が
    // コンストラクタのデフォルト値の []（=0件指定）のままになり、その場で差し込む処理の検査が「差し込まない」側だけを通って成功してしまう
    application_config.rep_type_struct = {
        key: '__root__', is_dir: true,
        children: [
            { key: 'Kmemo', rep_type_name: 'Kmemo', check_when_inited: true, is_dir: false, children: null },
            // 初期チェックしない記録分類。記録分類を選び直したときだけ取得する
            { key: 'Mi', rep_type_name: 'Mi', check_when_inited: false, is_dir: false, children: null },
        ],
    } as unknown as ApplicationConfig['rep_type_struct']
    application_config.device_struct = {
        key: '__root__', is_dir: true,
        children: [{ key: 'TestPC', device_name: 'TestPC', check_when_inited: true, is_dir: false, children: null }],
    } as unknown as ApplicationConfig['device_struct']
    application_config.rep_struct = {
        key: '__root__', is_dir: true,
        children: [
            { key: TEST_REP_NAME, rep_name: TEST_REP_NAME, ignore_check_rep_rykv: false, is_checked: false, is_dir: false, children: null },
            { key: TEST_MI_REP_NAME, rep_name: TEST_MI_REP_NAME, ignore_check_rep_rykv: false, is_checked: false, is_dir: false, children: null },
        ],
    } as unknown as ApplicationConfig['rep_struct']
    return application_config
}

// テスト用の合成値（種類_端末_日付の形）
const TEST_REP_NAME = 'Kmemo_TestPC_20240101'
const TEST_MI_REP_NAME = 'Mi_TestPC_20240101'

/** Kyou の実クラスは通信を伴うので、この画面が触るフィールドだけの構造フェイクを使う */
function make_kyou(id: string): Kyou {
    const now = new Date('2024-01-01T00:00:00Z')
    const kyou = {
        id: id,
        data_type: 'kmemo',
        rep_name: TEST_REP_NAME,
        related_time: now,
        create_time: now,
        update_time: now,
        is_deleted: false,
        attached_tags: [],
        clone: () => make_kyou(id),
    }
    return kyou as unknown as Kyou
}

interface Deferred<T> {
    promise: Promise<T>
    resolve: (value: T) => void
}

function deferred<T>(): Deferred<T> {
    let resolve: (value: T) => void = () => { }
    const promise = new Promise<T>((r) => { resolve = r })
    return { promise: promise, resolve: resolve }
}

function make_fake_api() {
    let uuid_counter = 0
    return {
        generate_uuid: vi.fn(() => `uuid-${++uuid_counter}`),
        delete_updated_gkill_caches: vi.fn().mockResolvedValue(undefined),
        get_kyous: vi.fn().mockResolvedValue({ kyous: [], messages: [], errors: [] }),
    }
}

let mounted_apps = new Array<ReturnType<typeof createApp>>()

function mount_view(options?: { is_loaded?: boolean, api?: ReturnType<typeof make_fake_api> }) {
    let view: ReturnType<typeof useSimpleRecordView> | null = null
    const emitted = new Array<{ event: string, args: Array<unknown> }>()
    const api = options?.api ?? make_fake_api()
    const application_config = make_application_config()
    application_config.is_loaded = options?.is_loaded ?? true
    const props = reactive({
        gkill_api: api as unknown as GkillAPI,
        application_config: application_config,
        app_title_bar_height: 50,
        app_content_height: 900,
        app_content_width: 1200,
        application_config_load_failed: false,
    }) as unknown as SimpleRecordViewProps
    const emits = ((event: string, ...args: Array<unknown>) => {
        emitted.push({ event: event, args: args })
    }) as unknown as SimpleRecordViewEmits
    const Host = defineComponent({
        setup() {
            view = useSimpleRecordView({ props, emits })
            return () => h('div')
        },
    })
    const app = createApp(Host)
    app.mount(document.createElement('div'))
    mounted_apps.push(app)
    return { view: view!, emitted: emitted, api: api, props: props }
}

async function flush(): Promise<void> {
    for (let i = 0; i < 6; i++) {
        await nextTick()
        await Promise.resolve()
    }
}

beforeEach(() => {
    vi.spyOn(GkillAPI, 'get_instance').mockReturnValue(make_fake_api() as unknown as GkillAPI)
    refresh_kyou_mock.mockReset()
    refresh_kyou_mock.mockResolvedValue(null)
    vi.mocked(router.replace).mockClear()
    reset_reload_needed_notice_for_test()
})

/** ビューが出した received_messages のうち、再読込を促す通知の件数 */
function count_reload_needed(emitted: Array<{ event: string, args: Array<unknown> }>): number {
    return emitted
        .filter((entry) => entry.event === 'received_messages')
        .flatMap((entry) => entry.args[0] as Array<GkillMessage>)
        .filter((message) => message.message_code === GkillMessageCodes.reload_needed_for_added_kyou)
        .length
}

afterEach(() => {
    for (const app of mounted_apps) {
        app.unmount()
    }
    mounted_apps = []
    vi.restoreAllMocks()
})

describe('build_simple_record_view_query', () => {
    test('タグを選んでいなければ絞らない（null）。初期チェックのタグがあっても列挙しない', () => {
        const query = build_simple_record_view_query(make_application_config(), cond(), 'query-1')
        expect(query.tags).toBeNull()
        expect(query.query_id).toBe('query-1')
        // 保管場所は rykv のデフォルトと同じく設定から選ぶ（隠した保管場所は記録ビューでも出さない）
        expect(query.reps).toEqual([TEST_REP_NAME])
    })

    test('選んだタグはどれかを含む（OR）で絞る', () => {
        const query = build_simple_record_view_query(make_application_config(), cond({ tags: ['TagB'] }), 'query-1')
        expect(query.tags).toEqual(['TagB'])
        expect(query.tags_and).toBe(false)
    })

    test('デフォルトの期間の設定があっても期間は外す（全期間）', () => {
        const query = build_simple_record_view_query(make_application_config({ rykv_default_period: 7 }), cond(), 'query-1')
        expect(query.calendar_start_time).toBeNull()
        expect(query.calendar_end_time).toBeNull()
    })

    test('強制的に隠すタグは適用する', () => {
        const query = build_simple_record_view_query(make_application_config(), cond(), 'query-1')
        expect(query.hide_tags).toEqual(['TagHidden'])
    })

    test('ワードは空白区切りで全部を含む。- の語は除外する。空なら絞らない', () => {
        const query = build_simple_record_view_query(make_application_config(), cond({ keywords: ' 散歩　写真 -雨 ' }), 'query-1')
        expect(query.words).toEqual(['散歩', '写真'])
        expect(query.not_words).toEqual(['雨'])
        expect(query.words_and).toBe(true)

        const empty = build_simple_record_view_query(make_application_config(), cond({ keywords: '   ' }), 'query-1')
        expect(empty.words).toBeNull()
        expect(empty.not_words).toBeNull()
    })

    test('記録分類を選んでいれば、保管場所をその分類で選び直す（null なら設定の初期チェックのまま）', () => {
        const by_default = build_simple_record_view_query(make_application_config(), cond(), 'query-1')
        expect(by_default.reps).toEqual([TEST_REP_NAME])

        const mi_only = build_simple_record_view_query(make_application_config(), cond({ rep_types: ['Mi'] }), 'query-1')
        expect(mi_only.rep_types_in_sidebar).toEqual(['Mi'])
        expect(mi_only.reps).toEqual([TEST_MI_REP_NAME])

        const both = build_simple_record_view_query(make_application_config(), cond({ rep_types: ['Kmemo', 'Mi'] }), 'query-1')
        expect(both.reps).toEqual([TEST_REP_NAME, TEST_MI_REP_NAME])
    })

    test('記録分類を全部外すと保管場所が0個になる（rykv と同じく0件）', () => {
        const query = build_simple_record_view_query(make_application_config(), cond({ rep_types: [] }), 'query-1')
        expect(query.reps).toEqual([])
    })

    test('見出しの「記録分類」を外すと分類では絞らない（全部の分類）。選んでいた分類は条件に入れない', () => {
        const query = build_simple_record_view_query(make_application_config(), cond({ rep_types: ['Kmemo'], use_rep_types: false }), 'query-1')
        expect(query.reps).toEqual([TEST_REP_NAME, TEST_MI_REP_NAME])
    })

    test('見出しの「記録分類」を外しても、「rykv で除外」した保管場所は出さない（reps を null にしない）', () => {
        const application_config = make_application_config()
        const mi_rep = application_config.rep_struct.children![1]
        mi_rep.ignore_check_rep_rykv = true
        const query = build_simple_record_view_query(application_config, cond({ use_rep_types: false }), 'query-1')
        expect(query.reps).toEqual([TEST_REP_NAME])
    })

    test('見出しの「キーワード」を外すと、ワードを入れていても絞らない（null）', () => {
        const query = build_simple_record_view_query(make_application_config(), cond({ keywords: '散歩', use_keywords: false }), 'query-1')
        expect(query.words).toBeNull()
        expect(query.not_words).toBeNull()
    })

    test('見出しの「タグ」を外すと、タグを選んでいても絞らない（null）。強制的に隠すタグは適用されたまま', () => {
        const query = build_simple_record_view_query(make_application_config(), cond({ tags: ['TagB'], use_tags: false }), 'query-1')
        expect(query.tags).toBeNull()
        expect(query.hide_tags).toEqual(['TagHidden'])
    })
})

describe('useSimpleRecordView', () => {
    test('ApplicationConfig を読み終えるまで検索しない。読み終えたら1回だけ検索する', async () => {
        const { api, props } = mount_view({ is_loaded: false })
        await flush()
        expect(api.get_kyous).not.toHaveBeenCalled()

        props.application_config.is_loaded = true
        await flush()
        expect(api.get_kyous).toHaveBeenCalledTimes(1)
    })

    test('後から始めた検索の結果を、先に始めた検索の結果が上書きしない', async () => {
        const api = make_fake_api()
        const first = deferred<{ kyous: Array<Kyou>, messages: Array<unknown>, errors: Array<unknown> }>()
        const second = deferred<{ kyous: Array<Kyou>, messages: Array<unknown>, errors: Array<unknown> }>()
        api.get_kyous.mockReset()
        api.get_kyous.mockReturnValueOnce({ kyous: [], messages: [], errors: [] } as never) // 初期検索
        api.get_kyous.mockReturnValueOnce(first.promise as never)
        api.get_kyous.mockReturnValueOnce(second.promise as never)
        const { view } = mount_view({ api: api })
        await flush()

        view.onRequestedSearch(cond({ tags: ['TagA'] }), false)
        await flush()
        view.onRequestedSearch(cond({ tags: ['TagB'] }), false)
        await flush()

        second.resolve({ kyous: [make_kyou('second')], messages: [], errors: [] })
        await flush()
        first.resolve({ kyous: [make_kyou('first')], messages: [], errors: [] })
        await flush()

        expect(view.match_kyous_list.value[0].map(kyou => kyou.id)).toEqual(['second'])
        expect(view.querys.value[0].tags).toEqual(['TagB'])
        expect(view.is_searching.value).toBe(false)
    })

    test('列の同一性（query_id）は検索し直しても変わらない', async () => {
        const { view } = mount_view()
        await flush()
        const query_id = view.querys.value[0].query_id
        view.onRequestedSearch(cond({ tags: ['TagB'], keywords: 'abc' }), false)
        await flush()
        expect(view.querys.value[0].query_id).toBe(query_id)
    })

    test('ワードで絞っているときに記録を足すと、判定できないが取得し直さず、再読込を促す', async () => {
        const { view, api, emitted } = mount_view()
        await flush()
        view.onRequestedSearch(cond({ keywords: '散歩' }), false)
        await flush()
        const calls_before = api.get_kyous.mock.calls.length

        view.simpleRecordViewHandlers.registered_kyou(make_kyou('added'))
        await flush()

        expect(api.get_kyous.mock.calls.length, '記録を足しただけで検索をしている').toBe(calls_before)
        expect(count_reload_needed(emitted)).toBe(1)
        // ページ側のボードツリー/タグツリーの追随のために上へも上げる
        expect(emitted.some(e => e.event === 'registered_kyou')).toBe(true)
    })

    test('タグで絞っているときに新しいタグを作ると、条件へ足す（registered_tag とメモ帳の保存の両方）。再検索はしない', async () => {
        const { view, api, emitted } = mount_view()
        await flush()
        view.onRequestedSearch(cond({ tags: ['TagA'] }), false)
        await flush()
        api.get_kyous.mockClear()

        const tag = { tag: '新タグ1' } as unknown as Parameters<typeof view.simpleRecordViewHandlers.registered_tag>[0]
        view.simpleRecordViewHandlers.registered_tag(tag)
        view.onSavedKyouByKftl(new Date('2024-01-01T00:00:00Z'), ['新タグ2', 'TagB'])

        // TagB は前からあるタグ。利用者が外しているので足さない
        expect(view.querys.value[0].tags).toEqual(['TagA', '新タグ1', '新タグ2'])
        expect(api.get_kyous).not.toHaveBeenCalled()
        expect(emitted.filter(e => e.event === 'saved_kyou_by_kftl')[0].args[1]).toEqual(['新タグ2', 'TagB'])
    })

    test('タグで絞っていなければ、新しいタグを作っても絞らないまま', async () => {
        const { view } = mount_view()
        await flush()
        view.onSavedKyouByKftl(new Date('2024-01-01T00:00:00Z'), ['新タグ'])
        expect(view.querys.value[0].tags).toBeNull()
        view.onRequestedSearch(cond({ tags: [] }), false)
        await flush()
        expect(view.querys.value[0].tags).toBeNull()
    })

    test('絞っていないときに記録を足すと、再検索せずに一覧へ差し込む（通知は出さない）', async () => {
        const { view, api, emitted } = mount_view()
        await flush()
        const calls_before = api.get_kyous.mock.calls.length
        const added = make_kyou('added')
        refresh_kyou_mock.mockResolvedValue(added)

        view.simpleRecordViewHandlers.registered_kyou(added)
        await flush()

        expect(api.get_kyous.mock.calls.length).toBe(calls_before)
        expect(view.match_kyous_list.value[0].map(kyou => kyou.id)).toEqual(['added'])
        expect(count_reload_needed(emitted)).toBe(0)
    })

    test('requested_reload_list（追加した記録を引けなかった）も再検索せず、再読込を促す', async () => {
        const { view, api, emitted } = mount_view()
        await flush()
        const calls_before = api.get_kyous.mock.calls.length

        view.simpleRecordViewHandlers.requested_reload_list()
        await flush()

        expect(api.get_kyous.mock.calls.length).toBe(calls_before)
        expect(count_reload_needed(emitted)).toBe(1)
    })

    test('削除は一覧の配列を作り直さずに除く', async () => {
        const api = make_fake_api()
        api.get_kyous.mockResolvedValue({ kyous: [make_kyou('a'), make_kyou('b')], messages: [], errors: [] })
        const { view } = mount_view({ api: api })
        await flush()
        const list = view.match_kyous_list.value[0]

        view.simpleRecordViewHandlers.deleted_kyou(make_kyou('a'))

        expect(view.match_kyous_list.value[0]).toBe(list)
        expect(list.map(kyou => kyou.id)).toEqual(['b'])
    })

    // サーバの get_kyou は打刻を必ず開始の行で返すので、そのまま差し替えると「終了」が「開始」に変わる
    test('記録の更新は再検索せず、一覧へは条件を渡して取り直し、ダイアログに出している打刻は「終了」のままにする', async () => {
        const start_time = new Date(2024, 0, 1, 9, 0, 0)
        const end_time = new Date(2024, 0, 1, 10, 0, 0)
        const make_timeis_row = (data_type: string, related_time: Date): Kyou => {
            const row = { ...make_kyou('timeis-1'), data_type, related_time, typed_timeis: { start_time, end_time } }
            return { ...row, clone: () => make_timeis_row(data_type, related_time) } as unknown as Kyou
        }
        const { view, api, emitted } = mount_view()
        await flush()
        api.get_kyous.mockClear()
        const refresh_in_list_mock = vi.mocked(refresh_kyou_in_list)
        refresh_in_list_mock.mockClear()
        refresh_kyou_mock.mockResolvedValue(make_timeis_row('timeis_start', start_time))
        view.open_rykv_dialog('kyou', make_timeis_row('timeis_end', end_time))
        view.open_rykv_dialog('kyou', make_kyou('other'))
        const updated = make_timeis_row('timeis_end', end_time)

        view.simpleRecordViewHandlers.updated_kyou(updated)
        await flush()

        expect(api.get_kyous, '記録を更新しただけで検索をしている').not.toHaveBeenCalled()
        // 一覧は配列を作り直さず、その一覧の条件で行を組み立て直す。通信は同じ値でまとめる
        expect(refresh_in_list_mock).toHaveBeenCalledTimes(1)
        const [list, refreshed_target, reload_options] = refresh_in_list_mock.mock.calls[0]
        expect(list).toBe(view.match_kyous_list.value[0])
        expect(refreshed_target.id).toBe('timeis-1')
        expect(reload_options).toEqual({ requested_at: 1, column_query: view.querys.value[0] })
        expect(refresh_kyou_mock.mock.calls.map(call => call[2])).toEqual([1])

        const [timeis_dialog, other_dialog] = view.opened_dialogs.value
        expect(timeis_dialog.kyou.data_type).toBe('timeis_end')
        expect(timeis_dialog.kyou.related_time).toEqual(end_time)
        expect(other_dialog.kyou.id).toBe('other')
        expect(emitted.some(e => e.event === 'updated_kyou')).toBe(true)
    })

    test('取り直しを待つ間に手前のダイアログを閉じても、残ったダイアログの中身を取り違えない', async () => {
        const { view } = mount_view()
        await flush()
        view.open_rykv_dialog('kyou', make_kyou('first'))
        view.open_rykv_dialog('kyou', make_kyou('a'))
        view.open_rykv_dialog('kyou', make_kyou('last'))
        const refreshed = make_kyou('a')
        refresh_kyou_mock.mockImplementation(async () => {
            view.opened_dialogs.value.splice(0, 1)
            return refreshed
        })

        view.simpleRecordViewHandlers.requested_reload_kyou(make_kyou('a'))
        await flush()

        expect(view.opened_dialogs.value.map(opened => opened.kyou.id)).toEqual(['a', 'last'])
        expect(toRaw(view.opened_dialogs.value[0].kyou)).toBe(refreshed)
    })

    // タグ・テキスト・通知の変更が出すのは requested_reload_kyou だけ
    test('requested_reload_kyou でも一覧とダイアログを取り直す。取り直しに失敗したら今の中身を残す', async () => {
        const { view, api } = mount_view()
        await flush()
        api.get_kyous.mockClear()
        vi.mocked(refresh_kyou_in_list).mockClear()
        view.open_rykv_dialog('kyou', make_kyou('a'))
        const before = view.opened_dialogs.value[0].kyou

        view.simpleRecordViewHandlers.requested_reload_kyou(make_kyou('a'))
        await flush()
        expect(vi.mocked(refresh_kyou_in_list)).toHaveBeenCalledTimes(1)
        expect(view.opened_dialogs.value[0].kyou).toBe(before)

        const refreshed = make_kyou('a')
        refresh_kyou_mock.mockResolvedValue(refreshed)
        view.simpleRecordViewHandlers.requested_reload_kyou(make_kyou('a'))
        await flush()
        expect(toRaw(view.opened_dialogs.value[0].kyou)).toBe(refreshed)
        expect(api.get_kyous).not.toHaveBeenCalled()
    })

    test('「検索」の長押しは、SW キャッシュを消してキャッシュを更新する検索にする', async () => {
        const { view, api } = mount_view()
        await flush()
        vi.mocked(delete_gkill_kyou_cache).mockClear()

        view.onRequestedSearch(cond(), true)
        await flush()
        const last_query = api.get_kyous.mock.calls[api.get_kyous.mock.calls.length - 1][0].query
        expect(last_query.update_cache).toBe(true)
        expect(delete_gkill_kyou_cache).toHaveBeenCalledWith(null)

        view.onRequestedSearch(cond(), false)
        await flush()
        const next_query = api.get_kyous.mock.calls[api.get_kyous.mock.calls.length - 1][0].query
        expect(next_query.update_cache, '普通の検索ではキャッシュを更新しない').toBe(false)
    })

    test('カレンダーは閉じた状態から始まり、アプリバーのボタンで開閉する', async () => {
        const { view } = mount_view()
        await flush()
        expect(view.is_show_kyou_count_calendar.value).toBe(false)
        await view.toggle_kyou_count_calendar()
        expect(view.is_show_kyou_count_calendar.value).toBe(true)
        await view.toggle_kyou_count_calendar()
        expect(view.is_show_kyou_count_calendar.value).toBe(false)
    })
})

describe('useSimpleRecordViewQuerySidebar', () => {
    /** FoldableStruct の get_selected_items と同じく、入れ物を除いたチェック済みの key を集める */
    function selected_items(root: FoldableStructModel): Array<string> {
        const items = new Array<string>()
        const walk = (node: FoldableStructModel) => {
            if (node.is_checked && !node.is_dir) {
                items.push(node.key)
            }
            node.children?.forEach(child => walk(child))
        }
        walk(root)
        return items
    }

    function mount_sidebar() {
        let sidebar: ReturnType<typeof useSimpleRecordViewQuerySidebar> | null = null
        const emitted = new Array<{ event: string, args: Array<unknown> }>()
        const props = reactive({
            gkill_api: make_fake_api() as unknown as GkillAPI,
            application_config: make_application_config(),
            app_content_height: 900,
        }) as unknown as SimpleRecordViewQuerySidebarProps
        const emits = ((event: string, ...args: Array<unknown>) => {
            emitted.push({ event: event, args: args })
        }) as unknown as SimpleRecordViewQuerySidebarEmits
        const Host = defineComponent({
            setup() {
                sidebar = useSimpleRecordViewQuerySidebar({ props, emits })
                return () => h('div')
            },
        })
        const app = createApp(Host)
        app.mount(document.createElement('div'))
        mounted_apps.push(app)
        const view = sidebar!
        view.foldable_struct_tags.value = {
            update_check: () => { },
            get_selected_items: () => selected_items(view.cloned_application_config.value.tag_struct),
        }
        view.foldable_struct_rep_types.value = {
            update_check: () => { },
            get_selected_items: () => selected_items(view.cloned_application_config.value.rep_type_struct),
        }
        return { sidebar: view, emitted: emitted }
    }

    function searches_of(emitted: Array<{ event: string, args: Array<unknown> }>) {
        return emitted.filter(e => e.event === 'requested_search')
    }

    test('見出しの「キーワード」「記録分類」「タグ」は3つとも外れて始まる。ツリーは設定の初期チェックから始める', () => {
        const { sidebar } = mount_sidebar()
        expect(sidebar.use_keywords.value).toBe(false)
        expect(sidebar.use_rep_types.value).toBe(false)
        expect(sidebar.use_tags.value).toBe(false)
        expect(selected_items(sidebar.cloned_application_config.value.tag_struct)).toEqual(['TagA'])
        expect(selected_items(sidebar.cloned_application_config.value.rep_type_struct)).toEqual(['Kmemo'])
        expect(sidebar.current_condition()).toEqual(sidebar_condition())
    })

    test('見出しを付け外しすると、条件として上げる', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.use_keywords.value = true
        sidebar.onChangedUseKeywords()
        sidebar.use_rep_types.value = true
        sidebar.onChangedUseRepTypes()
        sidebar.use_tags.value = true
        sidebar.onChangedUseTags()
        const searches = searches_of(emitted)
        expect(searches).toHaveLength(3)
        expect(searches[2].args[0]).toEqual(sidebar_condition({ use_keywords: true, use_rep_types: true, use_tags: true }))
    })

    test('タグの名前を押すとそのタグだけを選び、条件として上げる', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.use_tags.value = true
        sidebar.onClickedTags(new MouseEvent('click'), ['TagB'], CheckState.checked)
        const searches = searches_of(emitted)
        expect(searches.length).toBe(1)
        expect(searches[0].args).toEqual([sidebar_condition({ tags: ['TagB'], use_tags: true }), false])
    })

    test('記録分類のチェックを付け外しすると、条件として上げる。「クリア」で初期チェックへ戻し、見出しを外す', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.use_rep_types.value = true
        sidebar.onRequestedUpdateRepTypeCheckState(['Mi'], CheckState.checked)
        expect(searches_of(emitted)[0].args[0]).toEqual(sidebar_condition({ rep_types: ['Kmemo', 'Mi'], use_rep_types: true }))

        sidebar.onClickedRepTypes(new MouseEvent('click'), ['Mi'], CheckState.checked)
        expect(searches_of(emitted)[1].args[0]).toEqual(sidebar_condition({ rep_types: ['Mi'], use_rep_types: true }))

        sidebar.onClearRepTypes()
        expect(selected_items(sidebar.cloned_application_config.value.rep_type_struct)).toEqual(['Kmemo'])
        expect(searches_of(emitted)[2].args[0]).toEqual(sidebar_condition())
    })

    test('タグの「クリア」は、タグ構造の初期チェックへ戻し、見出しを外す', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.use_tags.value = true
        sidebar.onClickedTags(new MouseEvent('click'), ['TagB'], CheckState.checked)
        sidebar.onClearTags()
        expect(selected_items(sidebar.cloned_application_config.value.tag_struct)).toEqual(['TagA'])
        const searches = searches_of(emitted)
        expect(searches[searches.length - 1].args[0]).toEqual(sidebar_condition())
    })

    test('同じ選び方のままなら検索し直さない', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.onRequestedUpdateRepTypeCheckState(['Kmemo'], CheckState.checked)
        expect(searches_of(emitted)).toHaveLength(0)
    })

    test('「検索」の長押しはキャッシュを更新する検索として上げる', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.onRequestedSearch()
        sidebar.onRequestedSearchWithUpdateCache()
        expect(searches_of(emitted).map(e => e.args[1])).toEqual([false, true])
    })

    test('下端の「クリア」でワード・記録分類・タグを全部最初の状態へ戻し、見出しを3つとも外す', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.use_keywords.value = true
        sidebar.use_rep_types.value = true
        sidebar.use_tags.value = true
        sidebar.onClickedTags(new MouseEvent('click'), ['TagB'], CheckState.checked)
        sidebar.onClickedRepTypes(new MouseEvent('click'), ['Mi'], CheckState.checked)
        sidebar.keywords.value = '散歩'
        sidebar.clear_condition()
        const searches = searches_of(emitted)
        expect(searches[searches.length - 1].args[0]).toEqual(sidebar_condition())
        expect(selected_items(sidebar.cloned_application_config.value.tag_struct)).toEqual(['TagA'])
    })

    test('ワードの節の「クリア」はワードだけを空にし、見出しを外す', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.use_tags.value = true
        sidebar.onClickedTags(new MouseEvent('click'), ['TagB'], CheckState.checked)
        sidebar.use_keywords.value = true
        sidebar.keywords.value = '散歩'
        sidebar.onClearKeywords()
        const searches = searches_of(emitted)
        expect(searches[searches.length - 1].args[0]).toEqual(sidebar_condition({ tags: ['TagB'], use_tags: true }))
    })
})
