/**
 * 設定画面の「適用を押すまで確定しない」という条件の検証。
 *
 * 子ダイアログの適用ハンドラは clone にだけ書く。props.application_config を
 * 直接書き換えると、設定画面でキャンセルしても子ダイアログでの編集が残ってしまう
 * （Dnote / Ryuu / Dashboard / PlayingTimeIs の4つだけが props にも書いていた）。
 * ロケールとダークテーマは選ばせるために即時プレビューしているので、
 * 閉じるときに開いた時点の状態へ戻す必要がある。
 */
import { describe, expect, test, vi, beforeEach } from 'vitest'

// req_res は GkillAPIRequest を継承する。GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の
// 循環importがあるため、本番同様に gkill-api を先に評価させないと class extends が undefined になる
import '@/classes/api/gkill-api'

const theme_stub = { global: { name: { value: 'gkill_theme' } } }
const set_locale_mock = vi.fn()

vi.mock('vuetify', () => ({
    useTheme: () => theme_stub,
}))

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
    set_locale: (...args: Array<unknown>) => set_locale_mock(...args),
}))

// router は全ページを引き込むので、ログアウトで使う replace と、表示の切り替えで移る先を作る resolve だけ差し替える
vi.mock('@/router', () => ({
    default: { replace: vi.fn(), resolve: vi.fn((path: string) => ({ href: path })) },
}))

vi.mock('@/classes/delete-gkill-cache', () => ({
    default: vi.fn().mockResolvedValue(undefined),
    delete_gkill_config_cache: vi.fn().mockResolvedValue(undefined),
}))

import { mount } from '@vue/test-utils'
import { defineComponent, nextTick, reactive } from 'vue'
import router from '@/router'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { useApplicationConfigView } from '@/classes/use-application-config-view'
import type { ApplicationConfigViewProps } from '@/pages/views/application-config-view-props'
import type { ApplicationConfigViewEmits } from '@/pages/views/application-config-view-emits'

const noop_emits = (() => { }) as unknown as ApplicationConfigViewEmits

function createProps(customize?: (config: ApplicationConfig) => void) {
    const application_config = new ApplicationConfig()
    customize?.(application_config)
    const gkill_api = {
        get_mi_board_list: vi.fn().mockResolvedValue({ boards: [], messages: [], errors: [] }),
        set_locale_name_to_cookie: vi.fn(),
        set_default_page_to_cookie: vi.fn(),
        update_application_config: vi.fn().mockResolvedValue({ messages: [], errors: [] }),
    }
    // props.application_config の差し替えを watch に検知させるため reactive にする
    return reactive({
        application_config: application_config,
        gkill_api: gkill_api,
        app_content_height: 800,
        app_content_width: 1200,
    }) as unknown as ApplicationConfigViewProps & {
        application_config: ApplicationConfig,
        gkill_api: {
            set_locale_name_to_cookie: ReturnType<typeof vi.fn>,
            update_application_config: ReturnType<typeof vi.fn>,
        },
    }
}

beforeEach(() => {
    theme_stub.global.name.value = 'gkill_theme'
    set_locale_mock.mockClear()
})

describe('意味検索で表示する近さの下限', () => {
    test.each([
        { label: '空欄は「標準の値を使う」', input: '', saved: null },
        { label: '0 も値として保存する', input: '0', saved: 0 },
        { label: '範囲の端', input: '-1', saved: -1 },
        { label: '小数', input: '0.85', saved: 0.85 },
    ])('$label', async ({ input, saved }) => {
        const props = createProps(config => { config.semantic_min_score = 0.7 })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        expect(view.semantic_min_score_text.value).toBe(0.7)
        view.semantic_min_score_text.value = input
        void view.update_application_config()
        await vi.waitFor(() => expect(props.gkill_api.update_application_config).toHaveBeenCalled())
        expect(props.gkill_api.update_application_config.mock.calls[0][0].application_config.semantic_min_score).toBe(saved)
    })

    test.each(['1.01', '-2', 'abc'])('範囲外や数でない値（%s）は保存せずにエラーを出す', async (input) => {
        const props = createProps()
        const emits = vi.fn()
        const view = useApplicationConfigView({ props, emits: emits as unknown as ApplicationConfigViewEmits })
        view.semantic_min_score_text.value = input
        await view.update_application_config()
        expect(props.gkill_api.update_application_config).not.toHaveBeenCalled()
        expect(emits).toHaveBeenCalledWith('received_errors', [expect.objectContaining({ error_code: GkillErrorCodes.semantic_min_score_is_invalid })])
    })
})

describe('子ダイアログの適用ハンドラ', () => {
    test.each([
        {
            name: 'Dnote',
            apply: 'onRequestedApplyDnote',
            field: 'dnote_json_data',
        },
        {
            name: 'Ryuu',
            apply: 'onRequestedApplyRyuuStruct',
            field: 'ryuu_json_data',
        },
        {
            name: 'Dashboard',
            apply: 'onRequestedApplyDashboardStruct',
            field: 'dashboard_json_data',
        },
        {
            name: 'PlayingTimeIs',
            apply: 'onRequestedApplyPlayingTimeIs',
            field: 'playing_timeis_json_data',
        },
        {
            name: 'SavedFindQuery',
            apply: 'onRequestedApplySavedFindQueryStruct',
            field: 'saved_find_query_json_data',
        },
    ])('$name の適用は clone にだけ書き、props を書き換えない', ({ apply, field }) => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits }) as unknown as
            Record<string, (data: Record<string, unknown>) => void> & {
                cloned_application_config: { value: Record<string, unknown> },
            }

        const props_fields = props.application_config as unknown as Record<string, unknown>
        const before = props_fields[field]

        const applied = { edited: true }
        view[apply](applied)

        // ref 越しなので同一性ではなく内容で見る
        expect(view.cloned_application_config.value[field], 'cloneに反映されていない').toStrictEqual(applied)
        expect(
            props_fields[field],
            'props を直接書き換えている（設定画面でキャンセルしても元に戻らなくなる）',
        ).toBe(before)
    })

    test('子ダイアログの適用ではサーバへ送らない', () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })

        view.onRequestedApplyTagStruct({ edited: true } as never)
        view.onRequestedApplyDnote({ edited: true })
        view.onRequestedApplyRyuuStruct({ edited: true })
        view.onRequestedApplyDashboardStruct({ edited: true })
        view.onRequestedApplyPlayingTimeIs({ edited: true })
        view.onRequestedApplySavedFindQueryStruct({ edited: true })

        expect(
            props.gkill_api.update_application_config,
            '子ダイアログの適用でサーバへ送っている（この画面の「適用」までは組み立てだけ）',
        ).not.toHaveBeenCalled()
    })

    test('この画面の適用で、子ダイアログの組み立て結果をまとめて送る', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })

        const dnote = { dnote: true }
        const dashboard = { dashboard: true }
        view.onRequestedApplyDnote(dnote)
        view.onRequestedApplyDashboardStruct(dashboard)

        // 送信後に sleep(1500) → location.reload() が走るので、タイマーを進めずに送信だけ見る
        vi.useFakeTimers()
        void view.update_application_config()
        await vi.advanceTimersByTimeAsync(0)
        vi.useRealTimers()

        expect(props.gkill_api.update_application_config).toHaveBeenCalledTimes(1)
        const sent = props.gkill_api.update_application_config.mock.calls[0][0]
        expect(sent.application_config.dnote_json_data).toStrictEqual(dnote)
        expect(sent.application_config.dashboard_json_data).toStrictEqual(dashboard)
    })
})

describe('編集が消える操作を止める', () => {
    function create_view() {
        const props = createProps()
        const gkill_api = props.gkill_api as unknown as Record<string, ReturnType<typeof vi.fn>>
        gkill_api.logout = vi.fn()
        gkill_api.reload_repositories = vi.fn()
        const emits = vi.fn()
        const view = useApplicationConfigView({ props, emits: emits as unknown as ApplicationConfigViewEmits })
        const error_codes = () => emits.mock.calls.filter(call => call[0] === 'received_errors').map(call => call[1][0].error_code)
        return { view, gkill_api, error_codes }
    }

    // 中で開く画面を足したときに見張りへ入れ忘れると、その画面の編集だけ警告なしに消える
    const child_dialog_names = Object.keys(create_view().view).filter(name => name.endsWith('_dialog') && !name.startsWith('show_'))

    test.each(child_dialog_names)('%s を開いたままでは、適用・表示の切り替え・再読込・ログアウトのどれも進まない', async (name) => {
        const { view, gkill_api, error_codes } = create_view()
        const dialog = (view as unknown as Record<string, { value: unknown }>)[name]
        dialog.value = { is_show_dialog: true }

        await view.update_application_config()
        await view.switch_display_mode_and_apply('simple')
        await view.reload_repositories(false)
        await view.logout(false)

        expect(gkill_api.update_application_config).not.toHaveBeenCalled()
        expect(gkill_api.reload_repositories).not.toHaveBeenCalled()
        expect(gkill_api.logout).not.toHaveBeenCalled()
        expect(error_codes()).toEqual(Array(4).fill(GkillErrorCodes.application_config_child_dialog_is_open))
    })

    test('設定画面に溜めた変更が残っているときは、再読込とログアウトを止める（適用はできる）', async () => {
        const { view, gkill_api, error_codes } = create_view()
        view.onRequestedApplyDnote([])

        await view.reload_repositories(false)
        await view.logout(false)
        expect(gkill_api.reload_repositories).not.toHaveBeenCalled()
        expect(gkill_api.logout).not.toHaveBeenCalled()
        expect(error_codes()).toEqual(Array(2).fill(GkillErrorCodes.application_config_is_unsaved))

        void view.update_application_config()
        await vi.waitFor(() => expect(gkill_api.update_application_config).toHaveBeenCalledTimes(1))
    })
})

describe('未適用の編集の保持', () => {
    // 子の「適用」で保存し終えたと思われないように、画面はこのフラグを見て「まだ保存されていません」を出す
    test('子ダイアログで適用したら未保存のフラグが立ち、設定を読み直したら false に戻る', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })
        expect(view.has_pending_child_edits.value).toBe(false)

        view.onRequestedApplyDnote([])
        expect(view.has_pending_child_edits.value, '未保存の案内が出ない').toBe(true)

        await view.reload_cloned_application_config()
        expect(view.has_pending_child_edits.value).toBe(false)
    })

    test('props が差し替わっても、子ダイアログで適用した内容は消えない', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })

        const applied = { edited: true }
        view.onRequestedApplyDnote(applied)

        // ボードツリー/タグツリーの追随などで props の identity が変わる
        props.application_config = new ApplicationConfig()
        await nextTick()

        expect(
            view.cloned_application_config.value.dnote_json_data,
            'props の差し替えで未適用の編集が消えている',
        ).toStrictEqual(applied)
    })

    test('未適用の編集が無ければ props の差し替えに追随する', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })

        const loaded = new ApplicationConfig()
        loaded.google_map_api_key = 'loaded-later'
        props.application_config = loaded
        await nextTick()

        expect(view.google_map_api_key.value, '後から届いた設定に追随していない').toBe('loaded-later')
    })
})

describe('cancel_pending_changes', () => {
    test('ダークテーマを開いた時点へ戻す', async () => {
        const props = createProps()
        const { use_dark_theme, cancel_pending_changes } = useApplicationConfigView({ props, emits: noop_emits })

        use_dark_theme.value = true
        await nextTick()
        expect(theme_stub.global.name.value).toBe('gkill_dark_theme')

        cancel_pending_changes()
        await nextTick()
        expect(theme_stub.global.name.value, 'キャンセルでテーマが戻らない').toBe('gkill_theme')
    })

    test('バージョンを押すと、選んでいる言語の紹介サイトを開く', () => {
        const { locale_name, gkill_site_url } = useApplicationConfigView({ props: createProps(), emits: noop_emits })

        expect(gkill_site_url.value).toBe('https://mt3hr.github.io/gkill/')
        locale_name.value = 'en'
        expect(gkill_site_url.value).toBe('https://mt3hr.github.io/gkill/en/')
    })

    test('ロケールを開いた時点へ戻す', async () => {
        const props = createProps()
        const { locale_name, cancel_pending_changes } = useApplicationConfigView({ props, emits: noop_emits })

        locale_name.value = 'en'
        await nextTick()
        expect(set_locale_mock).toHaveBeenLastCalledWith('en')

        cancel_pending_changes()
        await nextTick()
        expect(set_locale_mock, 'キャンセルでロケールが戻らない').toHaveBeenLastCalledWith('ja')
    })

    test('変えていなければ何もしない', async () => {
        const props = createProps()
        const { cancel_pending_changes } = useApplicationConfigView({ props, emits: noop_emits })

        cancel_pending_changes()
        await nextTick()
        expect(set_locale_mock).not.toHaveBeenCalled()
        expect(theme_stub.global.name.value).toBe('gkill_theme')
    })
})

describe('閉じて画面が外れたとき', () => {
    // 設定ダイアログは閉じると設定画面を外す。「戻る」では値を戻す処理と同じ瞬間に外れるので、
    // あとから動く watcher に戻すのを任せると、テーマも言語も選んだまま残る
    function mount_view(props: ReturnType<typeof createProps>) {
        let view: ReturnType<typeof useApplicationConfigView> | null = null
        const wrapper = mount(defineComponent({
            setup() {
                view = useApplicationConfigView({ props, emits: noop_emits })
                return () => null
            },
        }))
        return { view: view!, wrapper }
    }

    test('「適用」していないテーマと言語を、開いた時点へ戻す', async () => {
        const { view, wrapper } = mount_view(createProps())
        view.use_dark_theme.value = true
        view.locale_name.value = 'en'
        await nextTick()
        expect(theme_stub.global.name.value).toBe('gkill_dark_theme')
        expect(set_locale_mock).toHaveBeenLastCalledWith('en')

        wrapper.unmount()
        expect(theme_stub.global.name.value, '閉じてもテーマが戻らない').toBe('gkill_theme')
        expect(set_locale_mock, '閉じても言語が戻らない').toHaveBeenLastCalledWith('ja')
    })

    test('「適用」が成功したあとは、読み直す前に閉じても、適用した内容のまま', async () => {
        const props = createProps()
        const { view, wrapper } = mount_view(props)
        view.use_dark_theme.value = true
        view.locale_name.value = 'en'
        vi.useFakeTimers()
        void view.update_application_config()
        await vi.advanceTimersByTimeAsync(0)
        vi.useRealTimers()

        wrapper.unmount()
        expect(theme_stub.global.name.value).toBe('gkill_dark_theme')
        expect(set_locale_mock).toHaveBeenLastCalledWith('en')
        expect(props.gkill_api.set_locale_name_to_cookie).toHaveBeenCalledWith('en')
    })
})

describe('選んだ言語を覚える時点', () => {
    async function apply(view: ReturnType<typeof useApplicationConfigView>): Promise<void> {
        vi.useFakeTimers()
        void view.update_application_config()
        await vi.advanceTimersByTimeAsync(0)
        vi.useRealTimers()
    }

    test('選んだだけでは覚えず、「適用」が成功したときに覚える', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })
        view.locale_name.value = 'en'
        await nextTick()
        expect(props.gkill_api.set_locale_name_to_cookie, '「適用」の前に覚えると、ページを読み直したときに残る').not.toHaveBeenCalled()

        await apply(view)
        expect(props.gkill_api.set_locale_name_to_cookie.mock.calls).toEqual([['en']])
    })

    test('「適用」が失敗したら覚えない', async () => {
        const props = createProps()
        props.gkill_api.update_application_config.mockResolvedValue({ messages: [], errors: [{ error_code: 'ERR' }] })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        view.locale_name.value = 'en'
        await apply(view)
        expect(props.gkill_api.set_locale_name_to_cookie).not.toHaveBeenCalled()
    })

    // 選んでいない人は、ブラウザの言語に合わせて開く（choose_ui_locale）。覚えると合わせなくなる
    test('言語を変えずに「適用」したときは覚えない', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })
        view.use_dark_theme.value = true
        await apply(view)
        expect(props.gkill_api.update_application_config).toHaveBeenCalledTimes(1)
        expect(props.gkill_api.set_locale_name_to_cookie).not.toHaveBeenCalled()
    })
})

describe('reload_cloned_application_config', () => {
    test('保存済みの日数をデフォルト値で上書きしない', async () => {
        // 期間を使う設定で保存されている状態
        const props = createProps((config) => {
            config.rykv_default_period = 60
            config.mi_default_period = 90
        })
        const view = useApplicationConfigView({ props, emits: noop_emits })

        await view.reload_cloned_application_config()

        expect(view.is_checked_use_rykv_period.value, 'チェックが復元されていない').toBe(true)
        expect(view.rykv_default_period.value, 'チェックのwatcherが保存済みの日数を31で上書きしている').toBe(60)
        expect(view.is_checked_use_mi_period.value).toBe(true)
        expect(view.mi_default_period.value).toBe(90)
    })

    test('期間を使わない設定では -1 のまま', async () => {
        const props = createProps((config) => {
            config.rykv_default_period = -1
            config.mi_default_period = -1
        })
        const view = useApplicationConfigView({ props, emits: noop_emits })

        await view.reload_cloned_application_config()

        expect(view.is_checked_use_rykv_period.value).toBe(false)
        expect(view.rykv_default_period.value).toBe(-1)
    })

    test('開いた後に届いた設定でテーマが変わったら、キャンセルではそのテーマへ戻す', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })

        // 画面が、届いた設定のテーマにしてから props を差し替える
        theme_stub.global.name.value = 'gkill_dark_theme'
        await view.reload_cloned_application_config()
        expect(view.use_dark_theme.value).toBe(true)

        view.use_dark_theme.value = false
        view.cancel_pending_changes()
        expect(theme_stub.global.name.value).toBe('gkill_dark_theme')
    })

    // 選んだ値を「開いた時点」として覚え直すと、キャンセルしても戻らず、「適用」しても変えていない扱いになる
    test('テーマと言語を選んでいる途中で設定が届き直しても、開いた時点の値を覚えている', async () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })
        view.use_dark_theme.value = true
        view.locale_name.value = 'en'
        await view.reload_cloned_application_config()
        expect([view.use_dark_theme.value, view.locale_name.value], '選んだ値が消えた').toEqual([true, 'en'])

        view.cancel_pending_changes()
        expect(theme_stub.global.name.value).toBe('gkill_theme')
        expect(set_locale_mock).toHaveBeenLastCalledWith('ja')
    })
})

// 検索ショートカット・実行中・ダッシュボードの3つは「検索条件」ダイアログ1つにまとめた。
// 開くときは3つの設定を clone から解いて渡す（未設定は null のまま。空の条件を作らない）
describe('「検索条件」ダイアログを開く', () => {
    test('clone の3つの設定を解いて渡す', () => {
        const props = createProps((config) => {
            config.saved_find_query_json_data = { saved_rykv_find_kyou_querys: [], saved_mi_find_kyou_querys: [] }
            config.playing_timeis_json_data = { playing_timeis_find_kyou_query: { query_id: 'playing', keywords: '作業' } }
            config.dashboard_json_data = { dashboard_dnote_find_kyou_query: { query_id: 'dnote', keywords: '集計' }, dashboard_mi_find_kyou_query: null }
        })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        const show = vi.fn()
        view.edit_saved_find_query_dialog.value = { show }

        view.show_edit_saved_find_query_dialog()

        expect(show).toHaveBeenCalledTimes(1)
        const initial = show.mock.calls[0][0]
        expect(initial.saved_find_query_config.saved_rykv_find_kyou_querys).toEqual([])
        expect(initial.playing_timeis_find_kyou_query.keywords).toBe('作業')
        expect(initial.dashboard_dnote_find_kyou_query.keywords).toBe('集計')
        expect(initial.dashboard_mi_find_kyou_query, '未設定を空の条件にしてはいけない').toBeNull()
    })

    test('どれも未設定なら null で開く', () => {
        const props = createProps()
        const view = useApplicationConfigView({ props, emits: noop_emits })
        const show = vi.fn()
        view.edit_saved_find_query_dialog.value = { show }

        view.show_edit_saved_find_query_dialog()

        const initial = show.mock.calls[0][0]
        expect(initial.playing_timeis_find_kyou_query).toBeNull()
        expect(initial.dashboard_dnote_find_kyou_query).toBeNull()
        expect(initial.dashboard_mi_find_kyou_query).toBeNull()
    })
})

describe('表示（シンプル / 詳細）の切り替え', () => {
    // 保存後の sleep(1500) のあとに移る先（router.resolve）を見る。jsdom は画面遷移を実装していないので、
    // location.assign / reload は何もしない（呼ばれたかは移る先を作ったかどうかで見る）
    async function apply_and_wait(apply: () => Promise<void>): Promise<void> {
        vi.useFakeTimers()
        const done = apply()
        await vi.advanceTimersByTimeAsync(1600)
        await done
        vi.useRealTimers()
    }

    beforeEach(() => {
        vi.mocked(router.resolve).mockClear()
    })

    test('デフォルトの画面が記録ビューならシンプル表示。「デフォルトの画面」プルダウンには rykv を出しておく', () => {
        const props = createProps(config => { config.default_page = 'simple_record_view' })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        expect(view.display_mode.value).toBe('simple')
        expect(view.default_page.value).toBe('rykv')
        expect(view.pages.value.map(page => page.page_name), '記録ビューは「デフォルトの画面」に載せない').not.toContain('simple_record_view')
    })

    test('シンプル表示にして適用すると、デフォルトの画面を記録ビューにして保存し、そこへ移る', async () => {
        const props = createProps(config => { config.default_page = 'mi' })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        expect(view.display_mode.value).toBe('detail')

        view.display_mode.value = 'simple'
        await apply_and_wait(() => view.update_application_config())

        const sent = props.gkill_api.update_application_config.mock.calls[0][0]
        expect(sent.application_config.default_page).toBe('simple_record_view')
        expect(router.resolve).toHaveBeenCalledWith('/simple_record_view')
    })

    test('表示を変えずに適用したら、デフォルトの画面はプルダウンの値のままで、移らずに読み直す', async () => {
        const props = createProps(config => { config.default_page = 'mi' })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        view.default_page.value = 'kftl'
        await apply_and_wait(() => view.update_application_config())

        const sent = props.gkill_api.update_application_config.mock.calls[0][0]
        expect(sent.application_config.default_page).toBe('kftl')
        expect(router.resolve).not.toHaveBeenCalled()
    })

    test('シンプルの設定画面の「詳細表示に切り替える」は rykv を保存してそこへ移る', async () => {
        const props = createProps(config => { config.default_page = 'simple_record_view' })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        await apply_and_wait(() => view.switch_display_mode_and_apply('detail'))

        const sent = props.gkill_api.update_application_config.mock.calls[0][0]
        expect(sent.application_config.default_page).toBe('rykv')
        expect(router.resolve).toHaveBeenCalledWith('/rykv')
    })

    test('すでに詳細表示でも「詳細表示に切り替える」はデフォルトの画面へ移る（記録ビューを直接開いていたとき）', async () => {
        const props = createProps(config => { config.default_page = 'mi' })
        const view = useApplicationConfigView({ props, emits: noop_emits })
        await apply_and_wait(() => view.switch_display_mode_and_apply('detail'))

        expect(router.resolve).toHaveBeenCalledWith('/mi')
    })
})
