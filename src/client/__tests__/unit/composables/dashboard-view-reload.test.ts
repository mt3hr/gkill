/**
 * useDashboardView の再読込まわりの検証（画面全機能は狙わない）。
 *
 * 1. registered_kyou は取り直さない（ADR-0424）。Mi リストと Dnote の記録へその場で差し込み、
 *    Dnote は手元の記録で集計し直す。KFTLで複数行を一度に送ると registered_kyou が
 *    連続発火するので、集計し直しは 300ms まとめて1回にする。
 *    差し込めないとき（判定できない・取得し直せない）は取り直さず、再読込を促す通知を出す。
 * 2. アンマウント後にタイマーが残らないこと。残ると画面を離れたあとに集計が走る。
 * 3. reload_kyou は Mi リスト / チェック済み / Dnote の記録 / 開いているダイアログの4箇所を、
 *    同じ requested_at で取得し直す。同じ値を渡さないと別々に通信する。
 *    編集・削除でも、Dnote を手元の記録で集計し直す（追加のときだけだと、直した値が集計に出ない）。
 * 4. dashboardKyouHandlers の接続。以前は RykvDialogHost に closed と
 *    received_* しか接続しておらず、何を編集しても画面が更新されなかった。
 *
 * 5. 「検索条件」で保存した条件が、送る条件に全部入ること。コピー忘れと語の分け忘れは、
 *    エラーも出ずに「設定したのに反映されない」になる。
 *
 * ApplicationConfig の取得とメッセージ表示はページ側（dashboard-page-reload.test.ts）。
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
// 再取得の手順そのものは kyou-reload.test.ts が見る。ここでは呼ばれ方だけ見る
vi.mock('@/classes/kyou-reload', () => ({
    new_reload_batch: vi.fn(),
    refresh_kyou: vi.fn(),
    refresh_kyou_in_list: vi.fn(),
}))

import { createApp, defineComponent, h, reactive } from 'vue'
import { useDashboardView } from '@/classes/use-dashboard-view'
import { GkillAPI } from '@/classes/api/gkill-api'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { new_reload_batch, refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import type { Kyou } from '@/classes/datas/kyou'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { DashboardConfig } from '@/classes/datas/config/dashboard-config'
import type { OpenedRykvDialog } from '@/pages/views/rykv-dialog-kind'
import type { DashboardViewProps } from '@/pages/views/dashboard-view-props'
import type { DashboardViewEmits } from '@/pages/views/dashboard-view-emits'
import { reset_reload_needed_notice_for_test } from '@/classes/reload-needed-notice'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import type { GkillMessage } from '@/classes/api/gkill-message'

const new_reload_batch_mock = vi.mocked(new_reload_batch)
const refresh_kyou_mock = vi.mocked(refresh_kyou)
const refresh_kyou_in_list_mock = vi.mocked(refresh_kyou_in_list)

interface RefreshInListOptions {
    requested_at?: number
    column_query?: unknown
    replace?: (next_list: Array<Kyou>) => void
}

/** Kyou の実クラスは通信を伴うので、この画面が触るフィールドだけの構造フェイクを使う */
function make_kyou(id: string, data_type = 'kmemo'): Kyou {
    return {
        id: id,
        data_type: data_type,
        related_time: new Date('2026-03-15T09:00:00+09:00'),
        attached_tags: [],
    } as unknown as Kyou
}

/**
 * その場で差し込む対象になれるMi。ダッシュボードのMiリストは for_mi 検索なので、
 * mi_* の data_type と typed_mi が要る
 */
function make_insertable_kyou(id: string): Kyou {
    const now = new Date()
    const typed_mi = {
        board_name: 'board_a',
        is_checked: false,
        create_time: now,
        update_time: now,
        limit_time: null,
        estimate_start_time: null,
        estimate_end_time: null,
    }
    const kyou = {
        id: id,
        data_type: 'mi_create',
        rep_name: 'mi_rep',
        related_time: now,
        create_time: now,
        update_time: now,
        is_deleted: false,
        attached_tags: [],
        typed_mi: typed_mi,
        typed_mirekyou: null,
        clone: () => make_insertable_kyou(id),
    }
    return kyou as unknown as Kyou
}

/**
 * Dnote の記録へ差し込める記録（今日のメモ）。
 * Miリスト（for_mi）には原理的に入らないので、Miリストは「対象外」で済む
 */
function make_insertable_kmemo(id: string): Kyou {
    const now = new Date()
    const kyou = {
        id: id,
        data_type: 'kmemo',
        rep_name: 'kmemo_rep',
        related_time: now,
        create_time: now,
        update_time: now,
        is_deleted: false,
        attached_tags: [],
        typed_mi: null,
        typed_mirekyou: null,
        clone: () => make_insertable_kmemo(id),
    }
    return kyou as unknown as Kyou
}

/** ビューが出した received_messages のうち、再読込を促す通知の件数 */
function count_reload_needed(emitted: Array<{ event: string, args: Array<unknown> }>): number {
    return emitted
        .filter((entry) => entry.event === 'received_messages')
        .flatMap((entry) => entry.args[0] as Array<GkillMessage>)
        .filter((message) => message.message_code === GkillMessageCodes.reload_needed_for_added_kyou)
        .length
}

function make_fake_api() {
    return {
        get_session_id: vi.fn(() => 'test-session'),
        generate_uuid: vi.fn(() => 'generated-uuid'),
        set_use_dark_theme: vi.fn(),
        set_saved_application_config: vi.fn(),
        get_kyous: vi.fn().mockResolvedValue({ kyous: [], messages: null, errors: null }),
        get_kyou: vi.fn().mockResolvedValue({ kyou_histories: [], messages: null, errors: null }),
        get_all_tag_names: vi.fn().mockResolvedValue({ messages: null, errors: null }),
        get_mi_board_list: vi.fn().mockResolvedValue({ boards: [], messages: null, errors: null }),
    }
}

/**
 * 設定済みのダッシュボード相当。
 *
 * ビューは ApplicationConfig を **props で** 受け取る（自分では取りに行かない）。
 * 未設定だと mi_kyou_query.tags がコンストラクタのデフォルト値の [] (=有効かつ0件) のままになり、
 * Miリストは元から0件 ―― 「その場で差し込めたときは全体検索をしない」がフォールバック側を
 * 通ってしまい、成功したまま何も検証しなくなる
 */
function make_view_application_config(): ApplicationConfig {
    const application_config = new ApplicationConfig()
    application_config.is_loaded = true
    application_config.dashboard_json_data = {
        dashboard_mi_find_kyou_query: {
            tags: null,
            mi_check_state: 'all',
            mi_sort_type: 'create_time',
            include_create_mi: true,
        },
    }
    return application_config
}

let mounted_apps = new Array<ReturnType<typeof createApp>>()

function mount_view(options?: { reload_all?: () => Promise<void>, reaggregate_dnote?: () => Promise<void>, application_config?: ApplicationConfig }) {
    let view: ReturnType<typeof useDashboardView> | null = null
    const emitted = new Array<{ event: string, args: Array<unknown> }>()
    const api = make_fake_api()
    const props = reactive({
        gkill_api: api as unknown as GkillAPI,
        application_config: options?.application_config ?? make_view_application_config(),
        app_title_bar_height: 50,
        app_content_height: 900,
        app_content_width: 1200,
        application_config_load_failed: false,
        is_hosted_in_dialog: false,
    }) as unknown as DashboardViewProps
    const emits = ((event: string, ...args: Array<unknown>) => {
        emitted.push({ event: event, args: args })
    }) as unknown as DashboardViewEmits
    const Host = defineComponent({
        setup() {
            view = useDashboardView({ props, emits, ...options })
            return () => h('div')
        },
    })
    const app = createApp(Host)
    app.mount(document.createElement('div'))
    mounted_apps.push(app)
    return { app: app, view: view!, emitted: emitted, api: api }
}

beforeEach(() => {
    vi.useFakeTimers()
    vi.spyOn(GkillAPI, 'get_instance').mockReturnValue(make_fake_api() as unknown as GkillAPI)
    // 再取得のバッチ時刻は連番にして、3箇所へ同じ値が渡っていることを見分けられるようにする
    let batch_counter = 0
    new_reload_batch_mock.mockReset()
    new_reload_batch_mock.mockImplementation(() => ++batch_counter)
    refresh_kyou_mock.mockReset()
    refresh_kyou_mock.mockResolvedValue(null)
    refresh_kyou_in_list_mock.mockReset()
    refresh_kyou_in_list_mock.mockResolvedValue(undefined)
    reset_reload_needed_notice_for_test()
})

afterEach(() => {
    for (const app of mounted_apps) {
        app.unmount()
    }
    mounted_apps = []
    vi.useRealTimers()
    vi.restoreAllMocks()
})

describe('保存した検索条件', () => {
    /** 設定画面が保存する形（語は keywords にだけ入り、words は仮の []）で、選べる欄を全部変えた条件 */
    function make_saved_query(): FindKyouQuery {
        const query = new FindKyouQuery()
        query.query_id = 'saved-query'
        query.keywords = '散歩 -雨'
        query.words = []
        query.not_words = []
        query.words_and = true
        query.timeis_keywords = '作業　-休憩'
        query.timeis_words = []
        query.timeis_not_words = []
        query.timeis_words_and = true
        query.timeis_tags = ['TagB']
        query.timeis_tags_and = true
        query.tags = ['TagA']
        query.tags_and = true
        query.reps = ['repo-alpha']
        query.map_latitude = 35
        query.map_longitude = 135
        query.map_radius = 100
        query.period_of_time_start_time_second = 3600
        query.period_of_time_end_time_second = 7200
        query.period_of_time_week_of_days = [1, 2]
        query.is_image_only = true
        return query
    }

    function make_config(saved: { mi?: FindKyouQuery, dnote?: FindKyouQuery }): ApplicationConfig {
        const dashboard_config = new DashboardConfig()
        dashboard_config.dashboard_mi_find_kyou_query = saved.mi ?? null
        dashboard_config.dashboard_dnote_find_kyou_query = saved.dnote ?? null
        const application_config = new ApplicationConfig()
        application_config.is_loaded = true
        application_config.dashboard_json_data = dashboard_config.to_json()
        return application_config
    }

    test('集計: 設定した条件が全部、送る条件に入る', async () => {
        const { view, api } = mount_view({ application_config: make_config({ dnote: make_saved_query() }) })
        await view.fetch_dnote_kyous()
        const sent = api.get_kyous.mock.calls[0][0].query as FindKyouQuery

        expect(sent.words, 'ワードを語に分けずに送っている（サーバは条件なしとして扱う）').toEqual(['散歩'])
        expect(sent.not_words).toEqual(['雨'])
        expect(sent.timeis_words, '状況のワードを語に分けずに送っている').toEqual(['作業'])
        expect(sent.timeis_not_words).toEqual(['休憩'])

        // 残りは欄の名前を並べずに見る。検索条件の欄を足してコピー忘れたら、ここで失敗する
        const decided_by_dashboard = new Set([
            'query_id', 'words', 'not_words', 'timeis_words', 'timeis_not_words',
            'calendar_start_time', 'calendar_end_time', 'hide_tags',
        ])
        const expected = make_saved_query()
        for (const key of Object.keys(expected) as Array<keyof FindKyouQuery>) {
            if (!decided_by_dashboard.has(key)) {
                expect(sent[key], `${key} が送る条件に入っていない`).toEqual(expected[key])
            }
        }
        expect(sent.calendar_start_time, '表示中の日付で絞っていない').not.toBeNull()
        expect(sent.calendar_end_time).not.toBeNull()
    })

    test('集計: この画面で選べない条件は、保存に残っていても使わない', async () => {
        const saved = make_saved_query()
        saved.semantic_text = '旅行の計画'
        saved.similar_kyou_id = 'kyou-a'
        saved.for_mi = true
        saved.mi_board_name = 'board_a'
        saved.rep_types = ['mi']
        saved.playing_time = new Date('2026-03-15T09:00:00+09:00')
        saved.update_cache = true
        const { view } = mount_view({ application_config: make_config({ dnote: saved }) })
        const query = view.dnote_query.value
        expect(query.semantic_text).toBeNull()
        expect(query.similar_kyou_id).toBeNull()
        expect(query.for_mi).toBe(false)
        expect(query.mi_board_name).toBeNull()
        expect(query.rep_types).toBeNull()
        expect(query.playing_time).toBeNull()
        expect(query.update_cache).toBe(false)
    })

    test('集計: 条件を保存していなければ、記録先もタグも絞らない', () => {
        const { view } = mount_view({ application_config: make_config({}) })
        const query = view.dnote_query.value
        expect(query.reps).toBeNull()
        expect(query.tags).toBeNull()
        expect(query.words).toBeNull()
        expect(query.timeis_words).toBeNull()
    })

    test('タスク: ワードを語に分け、And も送る', async () => {
        const { view, api } = mount_view({ application_config: make_config({ mi: make_saved_query() }) })
        await view.fetch_mi_kyous()
        const sent = api.get_kyous.mock.calls[0][0].query as FindKyouQuery
        expect(sent.words).toEqual(['散歩'])
        expect(sent.not_words).toEqual(['雨'])
        expect(sent.words_and, 'And を選んでも Or のまま').toBe(true)
        expect(sent.tags).toEqual(['TagA'])
        expect(sent.reps, 'タスクは記録先で絞らない').toBeNull()
        expect(sent.for_mi).toBe(true)
        expect(sent.include_limit_mi, '期限のあるタスクが抜けている').toBe(true)
    })
})

describe('registered_kyou は取り直さない', () => {
    // Miリストと Dnote の記録へその場で差し込む。Dnote は手元の記録で集計し直すだけで、
    // サーバへは取りに行かない。差し込めないときは取り直さず再読込を促す（ADR-0424）
    test('連続して登録されても Dnote の集計し直しは1回にまとまり、取りには行かない', async () => {
        const reaggregate_dnote = vi.fn().mockResolvedValue(undefined)
        refresh_kyou_mock.mockImplementation(async (kyou: Kyou) => make_insertable_kmemo(kyou.id))
        const { view, api, emitted } = mount_view({ reaggregate_dnote: reaggregate_dnote })

        view.dashboardKyouHandlers.registered_kyou(make_insertable_kmemo('kyou-1'))
        view.dashboardKyouHandlers.registered_kyou(make_insertable_kmemo('kyou-2'))

        await vi.advanceTimersByTimeAsync(299)
        expect(reaggregate_dnote, '300ms 経つ前に集計し直している').not.toHaveBeenCalled()

        await vi.advanceTimersByTimeAsync(1)
        expect(reaggregate_dnote, '登録のたびにDnoteの再集計が走っている（まとめられていない）').toHaveBeenCalledTimes(1)
        expect(view.dnote_kyous.value.map(kyou => kyou.id).sort()).toEqual(['kyou-1', 'kyou-2'])
        expect(api.get_kyous, '記録を足しただけで検索をしている').not.toHaveBeenCalled()
        expect(count_reload_needed(emitted)).toBe(0)
    })

    test('間隔を空けた登録はそれぞれ集計し直す', async () => {
        const reaggregate_dnote = vi.fn().mockResolvedValue(undefined)
        refresh_kyou_mock.mockImplementation(async (kyou: Kyou) => make_insertable_kmemo(kyou.id))
        const { view } = mount_view({ reaggregate_dnote: reaggregate_dnote })

        view.dashboardKyouHandlers.registered_kyou(make_insertable_kmemo('kyou-1'))
        await vi.advanceTimersByTimeAsync(300)
        view.dashboardKyouHandlers.registered_kyou(make_insertable_kmemo('kyou-2'))
        await vi.advanceTimersByTimeAsync(300)

        expect(reaggregate_dnote).toHaveBeenCalledTimes(2)
    })

    // Dnote の記録（非 Mi の列と同じ）では、Mi はサーバと同じく代表の1行で並ぶ（ADR-0424 の 2026-12-14 追記）。
    // 型付きデータが読めていればその1行を差し込み、再読込は促さない
    test('Miリストへ差し込めたら全体を取り直さない。Dnote へは Mi を代表の1行で差し込む', async () => {
        const reload_all = vi.fn().mockResolvedValue(undefined)
        const reaggregate_dnote = vi.fn().mockResolvedValue(undefined)
        refresh_kyou_mock.mockResolvedValue(make_insertable_kyou('kyou-1'))
        const { view, api, emitted } = mount_view({ reload_all: reload_all, reaggregate_dnote: reaggregate_dnote })

        view.dashboardKyouHandlers.registered_kyou(make_insertable_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(1000)

        expect(view.mi_kyous.value.map(kyou => kyou.id)).toEqual(['kyou-1'])
        expect(view.dnote_kyous.value.map(kyou => kyou.data_type), 'Dnote へ Mi の代表の行が入っていない')
            .toEqual(['mi_check'])
        expect(reaggregate_dnote, '差し込んだのに Dnote を集計し直していない').toHaveBeenCalledTimes(1)
        expect(reload_all, '差し込めたのに全体検索までしている').not.toHaveBeenCalled()
        expect(api.get_kyous).not.toHaveBeenCalled()
        expect(count_reload_needed(emitted), '両方へ差し込めたのに再読込を促している').toBe(0)
    })

    test('取得し直せなかったときは取り直さず、再読込を促す', async () => {
        const reload_all = vi.fn().mockResolvedValue(undefined)
        refresh_kyou_mock.mockResolvedValue(null)
        const { view, api, emitted } = mount_view({ reload_all: reload_all })

        view.dashboardKyouHandlers.registered_kyou(make_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(300)

        expect(reload_all, '再読込を促すはずが全体を取り直している').not.toHaveBeenCalled()
        expect(api.get_kyous).not.toHaveBeenCalled()
        expect(count_reload_needed(emitted), 'Miリストと Dnote の両方で差し込めなくても通知は1件').toBe(1)
    })

    test('アンマウント後はタイマーが残らない', async () => {
        const reload_all = vi.fn().mockResolvedValue(undefined)
        const reaggregate_dnote = vi.fn().mockResolvedValue(undefined)
        refresh_kyou_mock.mockImplementation(async (kyou: Kyou) => make_insertable_kmemo(kyou.id))
        const { app, view } = mount_view({ reload_all: reload_all, reaggregate_dnote: reaggregate_dnote })

        view.dashboardKyouHandlers.registered_kyou(make_insertable_kmemo('kyou-1'))
        await vi.advanceTimersByTimeAsync(0)
        app.unmount()

        await vi.advanceTimersByTimeAsync(1000)
        expect(reload_all, '画面を離れたあとに検索が飛んでいる').not.toHaveBeenCalled()
        expect(reaggregate_dnote, '画面を離れたあとにDnoteの再集計が飛んでいる').not.toHaveBeenCalled()
    })
})

describe('reload_kyou', () => {
    test('Mi リスト / チェック済み / 開いているダイアログを同じ requested_at で取得し直す', async () => {
        const { view } = mount_view()
        const kyou = make_kyou('kyou-1', 'mi_create')
        view.mi_kyous.value = [make_kyou('kyou-1', 'mi_create')]
        view.checked_kyous.value = [make_kyou('kyou-1', 'mi_create')]
        view.opened_dialogs.value = [{
            id: 'dialog-1',
            kind: 'kyou',
            kyou: make_kyou('kyou-1', 'mi_create'),
            payload: null,
            opened_at: 0,
        } as OpenedRykvDialog]
        const refreshed = make_kyou('kyou-1', 'mi_create')
        refresh_kyou_mock.mockResolvedValue(refreshed)

        await view.reload_kyou(kyou)

        expect(new_reload_batch_mock, '1回の更新でバッチ時刻を取り直している').toHaveBeenCalledTimes(1)
        const batch = new_reload_batch_mock.mock.results[0].value as number

        expect(refresh_kyou_in_list_mock, 'Mi リストとチェック済みの2箇所を取得し直していない').toHaveBeenCalledTimes(2)
        for (let i = 0; i < 2; i++) {
            const options = refresh_kyou_in_list_mock.mock.calls[i][2] as RefreshInListOptions
            expect(options.requested_at, 'リストの再取得が別バッチになっている（1回にまとまらず通信が増える）').toBe(batch)
        }

        expect(refresh_kyou_mock, '開いているダイアログを取得し直していない').toHaveBeenCalledTimes(1)
        expect(
            refresh_kyou_mock.mock.calls[0][2],
            'ダイアログの再取得が別バッチになっている',
        ).toBe(batch)
    })

    /** 打刻の行。サーバは必ず開始の行で返す */
    function make_timeis_row(data_type: string, related_time: Date): Kyou {
        const typed_timeis = {
            start_time: new Date(2024, 0, 1, 9, 0, 0),
            end_time: new Date(2024, 0, 1, 10, 0, 0),
        }
        return {
            id: 'timeis-1',
            data_type: data_type,
            related_time: related_time,
            attached_tags: [],
            typed_timeis: typed_timeis,
            clone: () => make_timeis_row(data_type, related_time),
        } as unknown as Kyou
    }

    test('集計に使っている記録を編集したら、差し替えて集計し直す', async () => {
        const reload_all = vi.fn().mockResolvedValue(undefined)
        const reaggregate_dnote = vi.fn().mockResolvedValue(undefined)
        const { view, api } = mount_view({ reload_all: reload_all, reaggregate_dnote: reaggregate_dnote })
        view.dnote_kyous.value = [make_insertable_kmemo('kyou-1'), make_insertable_kmemo('kyou-2')]
        const refreshed = make_insertable_kmemo('kyou-1')
        refreshed.clone = () => Object.assign(make_insertable_kmemo('kyou-1'), { rep_name: 'updated_rep' })
        refresh_kyou_mock.mockResolvedValue(refreshed)

        view.dashboardKyouHandlers.updated_kyou(make_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(1000)

        expect(view.dnote_kyous.value.map(kyou => kyou.rep_name)).toEqual(['updated_rep', 'kmemo_rep'])
        expect(reaggregate_dnote, '編集しても集計が変わらない').toHaveBeenCalledTimes(1)
        expect(reload_all, '集計のために全体を取り直している').not.toHaveBeenCalled()
        expect(api.get_kyous).not.toHaveBeenCalled()
    })

    test('集計に使っていない記録を編集しても、集計し直さない', async () => {
        const reaggregate_dnote = vi.fn().mockResolvedValue(undefined)
        const { view } = mount_view({ reaggregate_dnote: reaggregate_dnote })
        view.dnote_kyous.value = [make_insertable_kmemo('kyou-2')]

        view.dashboardKyouHandlers.updated_kyou(make_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(1000)

        expect(refresh_kyou_mock).not.toHaveBeenCalled()
        expect(reaggregate_dnote).not.toHaveBeenCalled()
    })

    test('ダイアログに出している打刻の「終了」を「開始」に変えず、Mi の条件も渡さない', async () => {
        const { view } = mount_view()
        const end_time = new Date(2024, 0, 1, 10, 0, 0)
        view.opened_dialogs.value = [{
            id: 'dialog-1',
            kind: 'kyou',
            kyou: make_timeis_row('timeis_end', end_time),
            payload: null,
            opened_at: 0,
        } as OpenedRykvDialog]
        refresh_kyou_mock.mockResolvedValue(make_timeis_row('timeis_start', new Date(2024, 0, 1, 9, 0, 0)))

        await view.reload_kyou(make_kyou('timeis-1', 'timeis_start'))

        expect(view.opened_dialogs.value[0].kyou.data_type).toBe('timeis_end')
        expect(view.opened_dialogs.value[0].kyou.related_time).toEqual(end_time)
        expect(refresh_kyou_mock.mock.calls[0][1], '打刻の取得し直しに Mi の条件を渡している').toBeUndefined()
    })

    test('Mi リストの再取得には Mi 用の検索条件を渡す（並び順が変わらないように）', async () => {
        const { view } = mount_view()
        view.mi_kyous.value = [make_kyou('kyou-1', 'mi_create')]

        await view.reload_kyou(make_kyou('kyou-1', 'mi_create'))

        const options = refresh_kyou_in_list_mock.mock.calls[0][2] as RefreshInListOptions
        const query = options.column_query as FindKyouQuery
        expect(query, 'Mi リストの再取得に検索条件を渡していない').toBeTruthy()
        expect(query.for_mi).toBe(true)
    })

    test('Mi リストは replace で copy-on-write する', async () => {
        const { view } = mount_view()
        view.mi_kyous.value = [make_kyou('kyou-1', 'mi_create')]
        const next_list = [make_kyou('kyou-1', 'mi_create')]
        refresh_kyou_in_list_mock.mockImplementation(async (_list, _kyou, options) => {
            const replace = (options as RefreshInListOptions | undefined)?.replace
            if (replace) {
                replace(next_list)
            }
        })

        await view.reload_kyou(make_kyou('kyou-1', 'mi_create'))

        expect(view.mi_kyous.value, 'replace が渡されていない（列が再描画されない）').toHaveLength(1)
    })

    test('開いているダイアログの Kyou を取得し直した結果で差し替える', async () => {
        const { view } = mount_view()
        view.opened_dialogs.value = [{
            id: 'dialog-1',
            kind: 'kyou',
            kyou: make_kyou('kyou-1'),
            payload: null,
            opened_at: 0,
        } as OpenedRykvDialog]
        const refreshed = make_kyou('kyou-1')
        refresh_kyou_mock.mockResolvedValue(refreshed)

        await view.reload_kyou(make_kyou('kyou-1'))

        expect(view.opened_dialogs.value[0].kyou.id).toBe('kyou-1')
        expect(view.opened_dialogs.value[0].id, 'ダイアログ自体を作り直してはいけない').toBe('dialog-1')
    })

    test('id が違うダイアログは取得し直さない', async () => {
        const { view } = mount_view()
        view.opened_dialogs.value = [{
            id: 'dialog-1',
            kind: 'kyou',
            kyou: make_kyou('kyou-other'),
            payload: null,
            opened_at: 0,
        } as OpenedRykvDialog]

        await view.reload_kyou(make_kyou('kyou-1'))

        expect(refresh_kyou_mock, '無関係なダイアログまで取得し直している').not.toHaveBeenCalled()
    })
})

describe('dashboardKyouHandlers の結線', () => {
    test('updated_kyou で該当 Kyou を取得し直す', async () => {
        const { view } = mount_view()
        view.mi_kyous.value = [make_kyou('kyou-1')]

        view.dashboardKyouHandlers.updated_kyou(make_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(0)

        expect(refresh_kyou_in_list_mock, '編集しても画面が更新されない').toHaveBeenCalled()
        expect((refresh_kyou_in_list_mock.mock.calls[0][1] as Kyou).id).toBe('kyou-1')
    })

    // タグ/テキスト/通知の変更は updated_kyou を出さない。唯一の信号がこれ
    test('requested_reload_kyou でも取得し直す', async () => {
        const { view } = mount_view()
        view.mi_kyous.value = [make_kyou('kyou-1')]

        view.dashboardKyouHandlers.requested_reload_kyou(make_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(0)

        expect(refresh_kyou_in_list_mock, 'タグを足しても表示が変わらない').toHaveBeenCalled()
    })

    test('deleted_kyou で3つのリストから消える', async () => {
        const { view } = mount_view()
        view.mi_kyous.value = [make_kyou('kyou-1'), make_kyou('kyou-2')]
        view.checked_kyous.value = [make_kyou('kyou-1')]
        view.dnote_kyous.value = [make_kyou('kyou-1')]

        view.dashboardKyouHandlers.deleted_kyou(make_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(0)

        expect(view.mi_kyous.value.map((kyou) => kyou.id)).toEqual(['kyou-2'])
        expect(view.checked_kyous.value).toHaveLength(0)
        expect(view.dnote_kyous.value).toHaveLength(0)
    })

    test('集計に使っている記録を消したら集計し直す（使っていなければし直さない）', async () => {
        const reaggregate_dnote = vi.fn().mockResolvedValue(undefined)
        const { view } = mount_view({ reaggregate_dnote: reaggregate_dnote })
        view.dnote_kyous.value = [make_kyou('kyou-1')]

        view.dashboardKyouHandlers.deleted_kyou(make_kyou('kyou-other'))
        await vi.advanceTimersByTimeAsync(1000)
        expect(reaggregate_dnote).not.toHaveBeenCalled()

        view.dashboardKyouHandlers.deleted_kyou(make_kyou('kyou-1'))
        await vi.advanceTimersByTimeAsync(1000)
        expect(reaggregate_dnote, '消した記録が集計に残る').toHaveBeenCalledTimes(1)
    })

    // 追加した記録を取得できなかったときの処理。取り直さず再読込を促す（ADR-0424）
    test('requested_reload_list は取り直さず、再読込を促す', async () => {
        const reload_all = vi.fn().mockResolvedValue(undefined)
        const { view, api, emitted } = mount_view({ reload_all: reload_all })

        view.dashboardKyouHandlers.requested_reload_list()
        await vi.advanceTimersByTimeAsync(0)

        expect(reload_all).not.toHaveBeenCalled()
        expect(api.get_kyous).not.toHaveBeenCalled()
        expect(count_reload_needed(emitted)).toBe(1)
    })

    // 通知が促す操作。Miリストのフッタの再読込ボタンが呼ぶ（dashboard-view.vue の @requested_search）
    test('reload_all は .vue から渡された全体の取り直しを呼ぶ', async () => {
        const reload_all = vi.fn().mockResolvedValue(undefined)
        const { view } = mount_view({ reload_all: reload_all })

        await view.reload_all()

        expect(reload_all).toHaveBeenCalledTimes(1)
    })

    test('closed で開いているダイアログを閉じる', async () => {
        const { view } = mount_view()
        view.opened_dialogs.value = [{
            id: 'dialog-1',
            kind: 'kyou',
            kyou: make_kyou('kyou-1'),
            payload: null,
            opened_at: 0,
        } as OpenedRykvDialog]

        view.dashboardKyouHandlers.closed('dialog-1')

        expect(view.opened_dialogs.value).toHaveLength(0)
    })

    test('requested_update_check_kyous でチェック済みが増減する', async () => {
        const { view } = mount_view()
        const kyou = make_kyou('kyou-1')

        view.dashboardKyouHandlers.requested_update_check_kyous([kyou], true)
        expect(view.checked_kyous.value.map((checked) => checked.id)).toEqual(['kyou-1'])

        view.dashboardKyouHandlers.requested_update_check_kyous([kyou], false)
        expect(view.checked_kyous.value).toHaveLength(0)
    })

    // メッセージの表示はページが持っている。ビューは上げるだけ
    test('received_errors はページへ上げる', async () => {
        const { view, emitted } = mount_view()

        view.dashboardKyouHandlers.received_errors([
            { error_code: 'ERR000001', error_message: 'テストエラー', show_keep: true },
        ] as unknown as Parameters<typeof view.dashboardKyouHandlers.received_errors>[0])
        await vi.advanceTimersByTimeAsync(0)

        expect(emitted.filter((entry) => entry.event === 'received_errors')).toHaveLength(1)
    })

    // ボードツリー/タグツリーの追随はページの useConfigStructSync が持っている。
    // ローカルの反映だけで済ませて上げ忘れると、新しいボードやタグがツリーに出てこない
    test('registered_kyou / updated_kyou はローカル反映に加えてページへも上げる', async () => {
        const { view, emitted } = mount_view()

        view.dashboardKyouHandlers.registered_kyou(make_kyou('kyou-1'))
        view.dashboardKyouHandlers.updated_kyou(make_kyou('kyou-2'))
        await vi.advanceTimersByTimeAsync(0)

        expect(emitted.filter((entry) => entry.event === 'registered_kyou')).toHaveLength(1)
        expect(emitted.filter((entry) => entry.event === 'updated_kyou')).toHaveLength(1)
    })
})

describe('ポートに載せたとき', () => {
    // ツールバーの画面切替メニューはページ遷移せず親へ委ねる。
    // ここで router.replace すると reset_dialog_history() が走り、
    // ポートで開いている他のウィンドウまで一斉に閉じる
    test('画面切替は requested_navigate_page を上げるだけ', async () => {
        let view: ReturnType<typeof useDashboardView> | null = null
        const emitted = new Array<{ event: string, args: Array<unknown> }>()
        const props = reactive({
            gkill_api: make_fake_api() as unknown as GkillAPI,
            application_config: make_view_application_config(),
            app_title_bar_height: 50,
            app_content_height: 900,
            app_content_width: 1200,
            application_config_load_failed: false,
            is_hosted_in_dialog: true,
        }) as unknown as DashboardViewProps
        const emits = ((event: string, ...args: Array<unknown>) => {
            emitted.push({ event: event, args: args })
        }) as unknown as DashboardViewEmits
        const Host = defineComponent({
            setup() {
                view = useDashboardView({ props, emits })
                return () => h('div')
            },
        })
        const app = createApp(Host)
        app.mount(document.createElement('div'))
        mounted_apps.push(app)

        await view!.navigate_to_page('rykv')

        expect(emitted.filter((entry) => entry.event === 'requested_navigate_page')).toEqual([
            { event: 'requested_navigate_page', args: ['rykv'] },
        ])
    })
})

// 再取得は id キーの「再取得中」表示を、同じ Kyou を出している一覧の行にも出すので、
// ダイアログを開くたびに取得していたころは Mi リストが読み込み中に見えていた（2026-09-14 修正）
describe('ダイアログを開いた直後', () => {
    test('取得し直さず、開いた時点の Kyou をそのまま出す', async () => {
        const { view } = mount_view()
        const kyou = { ...make_kyou('kyou-1'), clone: () => make_kyou('kyou-1') } as unknown as Kyou

        view.open_rykv_dialog('kyou', kyou)
        await Promise.resolve()
        await Promise.resolve()

        expect(refresh_kyou_mock).not.toHaveBeenCalled()
        expect(refresh_kyou_in_list_mock).not.toHaveBeenCalled()
        expect(view.opened_dialogs.value).toHaveLength(1)
        expect(view.opened_dialogs.value[0].kyou.id).toBe('kyou-1')
    })
})
