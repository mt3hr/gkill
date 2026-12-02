/**
 * 記録ビュー（simple_record_view。ADR-0423）の検証。
 *
 * 記録ビューは rykv の列の機構を使わない別実装なので、列の機構が守っている約束のうち
 * 要るものを自前で守り直している。ここではその「守り直し」が効いていることを見る:
 *
 * 1. 検索条件の組み立て（`build_simple_record_view_query`）。タグを選んでいなければ絞らない（null）・
 *    期間は外す・強制的に隠すタグは効く・ワードは全部を含む
 * 2. ApplicationConfig を読み終えるまで検索しない
 * 3. 後から始めた検索の結果を、先に始めた検索の結果が上書きしない
 * 4. 追加した記録は差し込む。ワードで絞っているときは判定できないので引き直す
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
vi.mock('@/classes/use-scoped-enter-for-kftl', () => ({ useScopedEnterForKFTL: vi.fn() }))
vi.mock('@/classes/use-scoped-ctrl-v-for-clipboard', () => ({ useScopedCtrlVForClipboard: vi.fn() }))
// 引き直しの手順そのものは kyou-reload.test.ts が見る。ここでは呼ばれ方だけ見る
vi.mock('@/classes/kyou-reload', () => ({
    new_reload_batch: vi.fn(() => 1),
    refresh_kyou: vi.fn(),
    refresh_kyou_in_list: vi.fn(),
    build_mi_reload_query: vi.fn((query: unknown) => query),
}))

import { createApp, defineComponent, h, nextTick, reactive } from 'vue'
import router from '@/router'
import { useSimpleRecordView } from '@/classes/use-simple-record-view'
import { useSimpleRecordViewQuerySidebar } from '@/classes/use-simple-record-view-query-sidebar'
import { build_simple_record_view_query } from '@/classes/simple-record-view-query'
import { GkillAPI } from '@/classes/api/gkill-api'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'
import { refresh_kyou } from '@/classes/kyou-reload'
import { CheckState } from '@/pages/views/check-state'
import type { Kyou } from '@/classes/datas/kyou'
import type { FoldableStructModel } from '@/pages/views/foldable-struct-model'
import type { SimpleRecordViewProps } from '@/pages/views/simple-record-view-props'
import type { SimpleRecordViewEmits } from '@/pages/views/simple-record-view-emits'
import type { SimpleRecordViewQuerySidebarProps } from '@/pages/views/simple-record-view-query-sidebar-props'
import type { SimpleRecordViewQuerySidebarEmits } from '@/pages/views/simple-record-view-query-sidebar-emits'

const refresh_kyou_mock = vi.mocked(refresh_kyou)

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
    // 初期チェックのタグがあっても、記録ビューはそれで絞らない
    root.children = [tag_node('TagA', { check_when_inited: true }), tag_node('TagB'), tag_node('TagHidden', { is_force_hide: true })]
    application_config.tag_struct = root
    // 保管場所は rykv の既定と同じく設定のツリーから選ぶ（種類 × 端末）。ツリーが無いと reps が
    // コンストラクタ既定の []（=0件指定）のままになり、局所挿入の検査が「差し込まない」側を素通りする
    application_config.rep_type_struct = {
        key: '__root__', is_dir: true,
        children: [{ key: 'Kmemo', rep_type_name: 'Kmemo', check_when_inited: true, is_dir: false, children: null }],
    } as unknown as ApplicationConfig['rep_type_struct']
    application_config.device_struct = {
        key: '__root__', is_dir: true,
        children: [{ key: 'TestPC', device_name: 'TestPC', check_when_inited: true, is_dir: false, children: null }],
    } as unknown as ApplicationConfig['device_struct']
    application_config.rep_struct = {
        key: '__root__', is_dir: true,
        children: [{ key: TEST_REP_NAME, rep_name: TEST_REP_NAME, ignore_check_rep_rykv: false, is_checked: false, is_dir: false, children: null }],
    } as unknown as ApplicationConfig['rep_struct']
    return application_config
}

// テスト用の合成値（種類_端末_日付の形）
const TEST_REP_NAME = 'Kmemo_TestPC_20240101'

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
})

afterEach(() => {
    for (const app of mounted_apps) {
        app.unmount()
    }
    mounted_apps = []
    vi.restoreAllMocks()
})

describe('build_simple_record_view_query', () => {
    test('タグを選んでいなければ絞らない（null）。初期チェックのタグがあっても列挙しない', () => {
        const query = build_simple_record_view_query(make_application_config(), { tags: [], keywords: '' }, 'query-1')
        expect(query.tags).toBeNull()
        expect(query.query_id).toBe('query-1')
        // 保管場所は rykv の既定と同じく設定から選ぶ（隠した保管場所は記録ビューでも出さない）
        expect(query.reps).toEqual([TEST_REP_NAME])
    })

    test('選んだタグはどれかを含む（OR）で絞る', () => {
        const query = build_simple_record_view_query(make_application_config(), { tags: ['TagB'], keywords: '' }, 'query-1')
        expect(query.tags).toEqual(['TagB'])
        expect(query.tags_and).toBe(false)
    })

    test('既定の期間の設定があっても期間は外す（全期間）', () => {
        const query = build_simple_record_view_query(make_application_config({ rykv_default_period: 7 }), { tags: [], keywords: '' }, 'query-1')
        expect(query.calendar_start_time).toBeNull()
        expect(query.calendar_end_time).toBeNull()
    })

    test('強制的に隠すタグは効かせる', () => {
        const query = build_simple_record_view_query(make_application_config(), { tags: [], keywords: '' }, 'query-1')
        expect(query.hide_tags).toEqual(['TagHidden'])
    })

    test('ワードは空白区切りで全部を含む。- の語は除外する。空なら絞らない', () => {
        const query = build_simple_record_view_query(make_application_config(), { tags: [], keywords: ' 散歩　写真 -雨 ' }, 'query-1')
        expect(query.words).toEqual(['散歩', '写真'])
        expect(query.not_words).toEqual(['雨'])
        expect(query.words_and).toBe(true)

        const empty = build_simple_record_view_query(make_application_config(), { tags: [], keywords: '   ' }, 'query-1')
        expect(empty.words).toBeNull()
        expect(empty.not_words).toBeNull()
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

        view.onRequestedSearch({ tags: ['TagA'], keywords: '' })
        await flush()
        view.onRequestedSearch({ tags: ['TagB'], keywords: '' })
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
        view.onRequestedSearch({ tags: ['TagB'], keywords: 'abc' })
        await flush()
        expect(view.querys.value[0].query_id).toBe(query_id)
    })

    test('ワードで絞っているときに記録を足すと、判定できないので引き直す', async () => {
        const { view, api, emitted } = mount_view()
        await flush()
        view.onRequestedSearch({ tags: [], keywords: '散歩' })
        await flush()
        const calls_before = api.get_kyous.mock.calls.length

        view.simpleRecordViewHandlers.registered_kyou(make_kyou('added'))
        await flush()

        expect(api.get_kyous.mock.calls.length).toBe(calls_before + 1)
        // ページ側の板ツリー/タグツリーの追随のために上へも上げる
        expect(emitted.some(e => e.event === 'registered_kyou')).toBe(true)
    })

    test('絞っていないときに記録を足すと、再検索せずに一覧へ差し込む', async () => {
        const { view, api } = mount_view()
        await flush()
        const calls_before = api.get_kyous.mock.calls.length
        const added = make_kyou('added')
        refresh_kyou_mock.mockResolvedValue(added)

        view.simpleRecordViewHandlers.registered_kyou(added)
        await flush()

        expect(api.get_kyous.mock.calls.length).toBe(calls_before)
        expect(view.match_kyous_list.value[0].map(kyou => kyou.id)).toEqual(['added'])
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

    test('詳細表示は rykv を開くだけ（条件は引き継がない）', async () => {
        const { view } = mount_view()
        await flush()
        await view.open_detail_view()
        expect(router.replace).toHaveBeenCalledWith('/rykv?loaded=true')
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
        view.foldable_struct.value = {
            update_check: () => { },
            get_selected_items: () => selected_items(view.cloned_application_config.value.tag_struct),
        }
        return { sidebar: view, emitted: emitted }
    }

    test('設定の「初期チェック」があっても、タグは初期チェックしない', () => {
        const { sidebar } = mount_sidebar()
        expect(selected_items(sidebar.cloned_application_config.value.tag_struct)).toEqual([])
        expect(sidebar.current_condition()).toEqual({ tags: [], keywords: '' })
    })

    test('タグの名前を押すとそのタグだけを選び、条件として上げる', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.onClickedItems(new MouseEvent('click'), ['TagB'], CheckState.checked)
        const searches = emitted.filter(e => e.event === 'requested_search')
        expect(searches.length).toBe(1)
        expect(searches[0].args[0]).toEqual({ tags: ['TagB'], keywords: '' })
    })

    test('クリアでタグもワードも外し、絞らない条件を上げる', () => {
        const { sidebar, emitted } = mount_sidebar()
        sidebar.onClickedItems(new MouseEvent('click'), ['TagB'], CheckState.checked)
        sidebar.keywords.value = '散歩'
        sidebar.clear_condition()
        const searches = emitted.filter(e => e.event === 'requested_search')
        expect(searches[searches.length - 1].args[0]).toEqual({ tags: [], keywords: '' })
    })
})
