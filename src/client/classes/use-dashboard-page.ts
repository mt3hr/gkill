
// 初期取得の完了を待たずに可視化する理由と却下案:
// documents/adr/0406-visualize-before-initial-search.md
import router from '@/router'
import { computed, onMounted, onUnmounted, ref, type Ref } from 'vue'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { GkillAPI } from '@/classes/api/gkill-api'
import { GetApplicationConfigRequest } from '@/classes/api/req_res/get-application-config-request'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { useTheme } from 'vuetify'
import { useRoute } from 'vue-router'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import { LogoutRequest } from '@/classes/api/req_res/logout-request'
import type { ComponentRef } from '@/classes/component-ref'
import type { Kyou } from '@/classes/datas/kyou'
import type { Tag } from '@/classes/datas/tag'
import { useConfigStructSync } from '@/classes/use-config-struct-sync'
import { useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import { mark_explicit_logout } from '@/classes/explicit-logout-mark'

/**
 * ダッシュボードのページ側。
 *
 * rykv / mi と同じく「ページは外側だけの薄い部品」。中身は use-dashboard-view.ts にある。
 * ここが持つのは ApplicationConfig の取得とテーマ、ウィンドウのリサイズの監視、
 * メッセージ表示、ボードツリー/タグツリーの更新、ログアウトだけ。
 */
export function useDashboardPage() {
    const theme = useTheme()
    // useRoute() は setup の中で1回だけ呼ぶ。
    // load_application_config の中で呼ぶと、再試行ボタンから呼ばれたときには
    // コンポーネントインスタンスが無く inject が undefined を返してエラーになる
    // （＝「読み込み中の表示を出し続けない」ための処理がそこで動かなくなる）
    const route = useRoute()

    // ── Template refs ──
    const application_config_dialog = ref<ComponentRef | null>(null)
    const confirm_logout_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    const actual_height: Ref<number> = ref(0)
    const element_height: Ref<number> = ref(0)
    const browser_url_bar_height: Ref<number> = ref(0)
    const app_title_bar_height: Ref<number> = ref(50)
    const gkill_api = computed(() => GkillAPI.get_instance())
    const application_config: Ref<ApplicationConfig> = ref(new ApplicationConfig())
    // 設定取得に失敗した。取得できないと is_loaded が立たず画面の初期化が走らないので、
    // オーバーレイをスピナーからエラー表示＋再試行へ差し替えるために使う
    const application_config_load_failed: Ref<boolean> = ref(false)
    const app_content_height: Ref<number> = ref(0)
    const app_content_width: Ref<number> = ref(0)

    const { push_errors, push_messages } = useGkillMessageFeed()

    function write_errors(errors_: Array<GkillError>): void {
        push_errors(errors_)
    }

    function write_messages(messages_: Array<GkillMessage>): void {
        push_messages(messages_)
    }

    // ── ボードツリー/タグツリーの更新 ──
    const { check_tag_update, check_mi_board_update, resync_structs } = useConfigStructSync({
        application_config,
        gkill_api: () => gkill_api.value,
        write_errors: (errors) => write_errors(errors),
    })

    // ── Helpers ──
    const sleep = (time: number) => new Promise<void>((r) => setTimeout(r, time))

    function resize_content(): void {
        const inner_element = document.querySelector('#control-height')
        actual_height.value = window.innerHeight
        element_height.value = inner_element ? inner_element.clientHeight : actual_height.value
        browser_url_bar_height.value = Number(element_height.value) - Number(actual_height.value)
        app_content_height.value = Number(element_height.value) - (Number(browser_url_bar_height.value) + Number(app_title_bar_height.value))
        app_content_width.value = window.innerWidth
    }

    async function load_application_config(): Promise<void> {
        const req = new GetApplicationConfigRequest()
        const loaded_raw_value = route.query.loaded
        const loaded = loaded_raw_value && (loaded_raw_value == 'true')
        req.force_reget = !loaded // メニューから遷移したときにはApplicationConfig再取得はしない（キャッシュから取得する）
        application_config_load_failed.value = false
        return gkill_api.value.get_application_config(req)
            .then(res => {
                if (res.errors && res.errors.length != 0) {
                    write_errors(res.errors)
                    // 設定が来ないと画面の初期化(is_loadedのwatch)が一度も走らない。
                    // 何も知らせずに戻ると読み込み中オーバーレイが消えないままになるので、
                    // 失敗を画面へ伝えて再試行できるようにする
                    application_config_load_failed.value = true
                    return
                }
                const use_dark_theme = res.application_config.use_dark_theme
                if (use_dark_theme) {
                    theme.global.name.value = 'gkill_dark_theme'
                } else {
                    theme.global.name.value = 'gkill_theme'
                }
                gkill_api.value.set_use_dark_theme(use_dark_theme)
                application_config.value = res.application_config
                GkillAPI.get_instance().set_saved_application_config(res.application_config)
                if (res.messages && res.messages.length != 0) {
                    write_messages(res.messages)
                    return
                }
            })
            .catch((err: unknown) => {
                // 通信例外もここで受ける。catchが無いと呼び出し元がawaitしていないぶん
                // unhandled rejectionになり、やはり画面が固まったままになる
                console.error(err)
                application_config_load_failed.value = true
            })
    }

    function show_application_config_dialog(): void {
        application_config_dialog.value?.show()
    }

    function show_confirm_logout_dialog(close_database: boolean): void {
        confirm_logout_dialog.value?.show(close_database)
    }

    // ── Logout ──
    async function logout(close_database: boolean): Promise<void> {
        const req = new LogoutRequest()
        req.close_database = close_database
        const res = await gkill_api.value.logout(req)
        if (res.errors && res.errors.length !== 0) {
            write_errors(res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            write_messages(res.messages)
        }
        await sleep(1500)
        await gkill_api.value.clear_browser_datas()
        // 自動ログインのせいでログアウトできなくならないよう、ログアウトしたことを示すフラグを書く（ADR-0715）
        mark_explicit_logout()
        await reset_dialog_history()
        router.replace("/")
    }

    // ── DashboardView event handlers ──
    // rykv / mi のページと同じく、ページ側の仕事はボードツリー/タグツリーの更新と
    // メッセージ表示と設定ダイアログだけ。一覧の更新はビューが自分で済ませている
    const dashboardViewHandlers = {
        'deleted_kyou': () => { /* no-op in page */ },
        'deleted_tag': () => { /* no-op in page */ },
        'deleted_text': () => { /* no-op in page */ },
        'deleted_notification': () => { /* no-op in page */ },
        'registered_kyou': (kyou: Kyou) => check_mi_board_update(kyou),
        'registered_tag': (tag: Tag) => check_tag_update(tag),
        'registered_text': () => { /* no-op in page */ },
        'registered_notification': () => { /* no-op in page */ },
        'updated_kyou': (kyou: Kyou) => check_mi_board_update(kyou),
        'updated_tag': (tag: Tag) => check_tag_update(tag),
        'updated_text': () => { /* no-op in page */ },
        'updated_notification': () => { /* no-op in page */ },
        'requested_show_application_config_dialog': () => show_application_config_dialog(),
        'received_errors': (errors: Array<GkillError>) => write_errors(errors),
        'received_messages': (received_messages: Array<GkillMessage>) => write_messages(received_messages),
        'requested_reload_application_config': () => load_application_config(),
        // KFTL/MKFL はタグを registered_tag で emit しないので、保存完了で両方取り直す
        'saved_kyou_by_kftl': () => resync_structs(),
        // 単独ページではビューが自分で router.replace するので、ここへは上がってこない
        'requested_navigate_page': () => { /* ポートでのみ使う */ },
    }

    // ── Lifecycle ──
    onMounted(async () => {
        await reset_dialog_history()
    })

    const onResize = () => {
        resize_content()
    }
    window.addEventListener('resize', onResize)
    onUnmounted(() => {
        window.removeEventListener('resize', onResize)
    })

    // ── Init ──
    resize_content()
    load_application_config()

    return {
        // Template refs
        application_config_dialog,
        confirm_logout_dialog,

        // State
        actual_height,
        app_title_bar_height,
        gkill_api,
        application_config,
        application_config_load_failed,
        app_content_height,
        app_content_width,

        // Methods
        write_errors,
        write_messages,
        load_application_config,
        show_application_config_dialog,
        show_confirm_logout_dialog,
        logout,

        // CRUD relay
        dashboardViewHandlers,
    }
}
