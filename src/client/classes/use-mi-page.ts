import { computed, nextTick, onMounted, onUnmounted, ref, type Ref } from 'vue'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { GkillAPI } from '@/classes/api/gkill-api'
import { GetApplicationConfigRequest } from '@/classes/api/req_res/get-application-config-request'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { GetGkillNotificationPublicKeyRequest } from '@/classes/api/req_res/get-gkill-notification-public-key-request'
import { RegisterGkillNotificationRequest } from '@/classes/api/req_res/register-gkill-notification-request'
import { useTheme } from 'vuetify'
import { useRoute } from 'vue-router'
import { Tag } from '@/classes/datas/tag'
import type { Kyou } from '@/classes/datas/kyou'
import { useConfigStructSync } from '@/classes/use-config-struct-sync'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import type { ComponentRef } from '@/classes/component-ref'
import { url_base64_to_uint8_array } from '@/classes/web-push-key'
import { useGkillMessageFeed } from '@/classes/use-gkill-message-feed'

export function useMiPage() {
    const theme = useTheme()

    // ── Template refs ──
    const application_config_dialog = ref<ComponentRef | null>(null)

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
    const is_show_application_config_dialog: Ref<boolean> = ref(false)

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
        const loaded_raw_value = useRoute().query.loaded
        const loaded = loaded_raw_value && (loaded_raw_value == 'true')
        req.force_reget = !loaded // メニューから遷移したときにはApplicationConfig再取得はしない（キャッシュから取得する）
        application_config_load_failed.value = false
        return gkill_api.value.get_application_config(req)
            .then(async res => {
                if (res.errors && res.errors.length !== 0) {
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

                if (res.messages && res.messages.length !== 0) {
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

    // プッシュ通知登録用

    // プッシュ通知登録用
    async function subscribe(vapid_public_key: string): Promise<void> {
        if (!vapid_public_key || vapid_public_key === "") {
            return
        }
        await navigator.serviceWorker.ready
            .then(function (registration) {
                return registration.pushManager.subscribe({
                    userVisibleOnly: true,
                    applicationServerKey: url_base64_to_uint8_array(vapid_public_key),
                });
            })
            .then(async function (subscription) {
                const req = new RegisterGkillNotificationRequest()

                req.subscription = subscription
                req.public_key = vapid_public_key
                const res = await GkillAPI.get_gkill_api().register_gkill_notification(req)
                if (res.errors && res.errors.length !== 0) {
                    write_errors(res.errors)
                    return
                }
                if (res.messages && res.messages.length !== 0) {
                    write_messages(res.messages)
                }
            })
            .catch(err => console.error(err));
    }

    // プッシュ通知登録用
    async function register_gkill_task_notification(): Promise<void> {
        if ('serviceWorker' in navigator) {
            await navigator.serviceWorker.ready
                .then(function (registration) {
                    return registration.pushManager.getSubscription();
                })
                .then(async function (subscription) {
                    if (!subscription) {
                        const req = new GetGkillNotificationPublicKeyRequest()

                        const res = await GkillAPI.get_gkill_api().get_gkill_notification_public_key(req)
                        if (res.errors && res.errors.length !== 0) {
                            write_errors(res.errors)
                            return
                        }
                        if (res.messages && res.messages.length !== 0) {
                            write_messages(res.messages)
                        }
                        // サーバ設定で通知サービスがオフのとき、公開鍵は空で返る。届かない通知の許可を求めない
                        if (!res.gkill_notification_public_key) {
                            return
                        }
                        subscribe(res.gkill_notification_public_key)
                    }
                })
        }
    }

    // ── MiView event handlers ──
    function onDeletedKyou(): void {
        // no-op in page
    }

    function onDeletedTag(): void {
        // no-op in page
    }

    function onDeletedText(): void {
        // no-op in page
    }

    function onDeletedNotification(): void {
        // no-op in page
    }

    function onRegisteredKyou(kyou: Kyou): void {
        check_mi_board_update(kyou)
    }

    function onRegisteredTag(tag: Tag): void {
        check_tag_update(tag)
    }

    function onRegisteredText(): void {
        // no-op in page
    }

    function onRegisteredNotification(): void {
        // no-op in page
    }

    function onUpdatedKyou(kyou: Kyou): void {
        check_mi_board_update(kyou)
    }

    function onUpdatedTag(tag: Tag): void {
        check_tag_update(tag)
    }

    function onUpdatedText(): void {
        // no-op in page
    }

    function onUpdatedNotification(): void {
        // no-op in page
    }

    function onRequestedShowApplicationConfigDialog(): void {
        show_application_config_dialog()
    }

    function onReceivedErrors(errors: Array<GkillError>): void {
        write_errors(errors)
    }

    function onReceivedMessages(messages: Array<GkillMessage>): void {
        write_messages(messages)
    }

    function onRequestedReloadApplicationConfig(): void {
        load_application_config()
    }

    // ── CRUD relay for MiView ──
    const miViewHandlers = {
        'deleted_kyou': () => onDeletedKyou(),
        'deleted_tag': () => onDeletedTag(),
        'deleted_text': () => onDeletedText(),
        'deleted_notification': () => onDeletedNotification(),
        'registered_kyou': (kyou: Kyou) => onRegisteredKyou(kyou),
        'registered_tag': (tag: Tag) => onRegisteredTag(tag),
        'registered_text': () => onRegisteredText(),
        'registered_notification': () => onRegisteredNotification(),
        'updated_kyou': (kyou: Kyou) => onUpdatedKyou(kyou),
        'updated_tag': (tag: Tag) => onUpdatedTag(tag),
        'updated_text': () => onUpdatedText(),
        'updated_notification': () => onUpdatedNotification(),
        'requested_show_application_config_dialog': () => onRequestedShowApplicationConfigDialog(),
        'received_errors': (errors: Array<GkillError>) => onReceivedErrors(errors),
        'received_messages': (messages: Array<GkillMessage>) => onReceivedMessages(messages),
        'requested_reload_application_config': () => onRequestedReloadApplicationConfig(),
        // KFTL/MKFL はタグを registered_tag で emit しないので、保存完了で両方取り直す
        'saved_kyou_by_kftl': () => resync_structs(),
    }

    // ── beforeunload guard ──
    function handle_before_unload(e: BeforeUnloadEvent) {
        if (is_show_application_config_dialog.value) {
            e.preventDefault()
        }
    }

    // ── Lifecycle ──
    const onResize = () => {
        resize_content()
    }
    window.addEventListener('resize', onResize)
    window.addEventListener('beforeunload', handle_before_unload)
    onMounted(async () => {
        await reset_dialog_history()
    })
    onUnmounted(() => {
        window.removeEventListener('resize', onResize)
        window.removeEventListener('beforeunload', handle_before_unload)
    })

    // ── Init ──
    resize_content()
    load_application_config()
    nextTick(() => register_gkill_task_notification())

    return {
        // Template refs
        application_config_dialog,

        // State
        actual_height,
        app_title_bar_height,
        gkill_api,
        application_config,
        application_config_load_failed,
        app_content_height,
        app_content_width,
        is_show_application_config_dialog,

        // Event handlers
        onReceivedErrors,
        onReceivedMessages,
        onRequestedReloadApplicationConfig,

        // CRUD relay
        miViewHandlers,
    }
}
