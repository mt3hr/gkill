import { gkill_page_list } from '@/classes/gkill-page-list'
import router from '@/router'
import { GkillAPI } from '@/classes/api/gkill-api'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { GetApplicationConfigRequest } from '@/classes/api/req_res/get-application-config-request'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { type Ref, ref, computed, watch, nextTick, onMounted, onUnmounted } from 'vue'
import { InfoIdentifier } from '@/classes/datas/info-identifier'
import { Kyou } from '@/classes/datas/kyou'
import { GetGkillNotificationPublicKeyRequest } from '@/classes/api/req_res/get-gkill-notification-public-key-request'
import { RegisterGkillNotificationRequest } from '@/classes/api/req_res/register-gkill-notification-request'
import { GetKyouRequest } from '@/classes/api/req_res/get-kyou-request'
import { useTheme } from 'vuetify'
import { useRoute } from 'vue-router'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import { useConfigStructSync } from '@/classes/use-config-struct-sync'
import type { Tag } from '@/classes/datas/tag'
import type { ComponentRef } from '@/classes/component-ref'
import { url_base64_to_uint8_array } from '@/classes/web-push-key'
import { useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import { build_kyou_dialog_host_handlers } from '@/classes/kyou-view-relay'
import type { OpenedRykvDialog, RykvDialogKind } from '@/pages/views/rykv-dialog-kind'

export function useKyouPage() {
    const theme = useTheme()

    // ── Template refs ──
    const application_config_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    const enable_context_menu = ref(true)
    const enable_dialog = ref(true)

    const actual_height: Ref<number> = ref(0)
    const element_height: Ref<number> = ref(0)
    const browser_url_bar_height: Ref<number> = ref(0)
    const app_title_bar_height: Ref<number> = ref(50)
    const gkill_api = computed(() => GkillAPI.get_instance())
    const application_config: Ref<ApplicationConfig> = ref(new ApplicationConfig())
    const app_content_height: Ref<number> = ref(0)
    const app_content_width: Ref<number> = ref(0)

    const is_show_application_config_dialog: Ref<boolean> = ref(false)
    const hightlight_targets: Ref<Array<InfoIdentifier>> = ref(new Array<InfoIdentifier>())
    const is_image_view: Ref<boolean> = ref(false)
    const kyou: Ref<Kyou> = ref(new Kyou())

    const is_loading = ref(true)
    const opened_dialogs: Ref<Array<OpenedRykvDialog>> = ref([])

    // ── ボードツリー/タグツリーの更新 ──
    const { check_tag_update, check_mi_board_update } = useConfigStructSync({
        application_config,
        gkill_api: () => gkill_api.value,
        write_errors: (errors) => write_errors(errors),
    })

    function onRegisteredKyou(registered_kyou: Kyou): void {
        check_mi_board_update(registered_kyou)
    }

    function onUpdatedKyou(updated_kyou: Kyou): void {
        check_mi_board_update(updated_kyou)
    }

    function onRegisteredTag(registered_tag: Tag): void {
        check_tag_update(registered_tag)
    }

    function onUpdatedTag(updated_tag: Tag): void {
        check_tag_update(updated_tag)
    }

    // ── Computed ──
    // 画面切替メニューの一覧は classes/gkill-page-list.ts に1つだけ置いてある
    const page_list = gkill_page_list

    // ── Messages ──
    const { push_errors, push_messages } = useGkillMessageFeed()

    function write_errors(errors_: Array<GkillError>): void {
        push_errors(errors_)
    }

    function write_messages(messages_: Array<GkillMessage>): void {
        push_messages(messages_)
    }

    // ── Watchers ──
    watch(() => application_config.value, () => {
        is_loading.value = false
    })

    // ── beforeunload guard ──
    function handle_before_unload(e: BeforeUnloadEvent) {
        if (is_loading.value) {
            e.preventDefault()
        }
    }

    // ── Lifecycle ──
    onMounted(async () => {
        await reset_dialog_history()
    })

    const onResize = () => {
        resize_content()
    }
    window.addEventListener('resize', onResize)
    window.addEventListener('beforeunload', handle_before_unload)
    onUnmounted(() => {
        window.removeEventListener('resize', onResize)
        window.removeEventListener('beforeunload', handle_before_unload)
    })

    // ── Internal helpers ──

    async function load_kyou(): Promise<void> {
        const kyou_id = new URL(location.href).searchParams.get('kyou_id')
        if (!kyou_id || kyou_id === "") {
            return
        }
        const req = new GetKyouRequest()
        req.id = kyou_id
        const res = await gkill_api.value.get_kyou(req)
        if (res.errors && res.errors.length !== 0) {
            write_errors(res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            write_messages(res.messages)
        }
        if (!res.kyou_histories || res.kyou_histories.length === 0) {
            return
        }
        kyou.value = res.kyou_histories[0]
        await kyou.value.load_all()
    }

    async function load_application_config(): Promise<void> {
        const req = new GetApplicationConfigRequest()
        const loaded_raw_value = useRoute().query.loaded
        const loaded = loaded_raw_value && (loaded_raw_value == 'true')
        req.force_reget = !loaded // メニューから遷移したときにはApplicationConfig再取得はしない（キャッシュから取得する）
        return gkill_api.value.get_application_config(req)
            .then(res => {
                if (res.errors && res.errors.length != 0) {
                    write_errors(res.errors)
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
    }

    async function resize_content(): Promise<void> {
        const inner_element = document.querySelector('#control-height')
        actual_height.value = window.innerHeight
        element_height.value = inner_element ? inner_element.clientHeight : actual_height.value
        browser_url_bar_height.value = Number(element_height.value) - Number(actual_height.value)
        app_content_height.value = Number(element_height.value) - (Number(browser_url_bar_height.value) + Number(app_title_bar_height.value))
        app_content_width.value = window.innerWidth
    }

    // プッシュ通知登録用
    async function subscribe(vapid_public_key: string) {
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

    function show_application_config_dialog(): void {
        application_config_dialog.value?.show()
    }

    // ── Template event handlers ──
    async function navigate_to_page(page_name: string): Promise<void> {
        await reset_dialog_history()
        router.replace('/' + page_name + '?loaded=true')
    }

    // この画面から開くのは「類似検索」だけ。中の一覧から開くダイアログは、一覧が自分で持つ
    function open_rykv_dialog(kind: RykvDialogKind, target_kyou: Kyou): void {
        if (kind !== 'similar_kyous') {
            return
        }
        opened_dialogs.value.push({
            id: gkill_api.value.generate_uuid(),
            kind: kind,
            kyou: target_kyou.clone(),
            payload: null,
            opened_at: Date.now(),
        })
    }

    function reload_kyou(changed_kyou: Kyou): void {
        if (changed_kyou.id === kyou.value.id) {
            void load_kyou()
        }
    }

    // ── Event relay objects ──
    const dialogHostHandlers = build_kyou_dialog_host_handlers({
        'closed': (dialog_id: string) => {
            opened_dialogs.value = opened_dialogs.value.filter(dialog => dialog.id !== dialog_id)
        },
        'deleted_kyou': (deleted_kyou: Kyou) => reload_kyou(deleted_kyou),
        'requested_reload_kyou': (changed_kyou: Kyou) => reload_kyou(changed_kyou),
        'requested_open_rykv_dialog': open_rykv_dialog,
        'updated_kyou': (updated_kyou: Kyou) => {
            onUpdatedKyou(updated_kyou)
            reload_kyou(updated_kyou)
        },
    }, {
        'received_errors': (errors: Array<GkillError>) => write_errors(errors),
        'received_messages': (messages: Array<GkillMessage>) => write_messages(messages),
        'registered_kyou': onRegisteredKyou,
        'registered_tag': onRegisteredTag,
        'updated_tag': onUpdatedTag,
    })

    // ── Initialization ──
    resize_content()
    load_application_config().then(() => {
        load_kyou()
    })

    nextTick(() => register_gkill_task_notification())

    // ── Return ──
    return {
        // Template refs
        application_config_dialog,

        // State
        enable_context_menu,
        enable_dialog,
        actual_height,
        app_title_bar_height,
        gkill_api,
        application_config,
        app_content_height,
        app_content_width,
        is_show_application_config_dialog,
        hightlight_targets,
        is_image_view,
        kyou,
        is_loading,
        opened_dialogs,

        // Computed
        page_list,

        // Template event handlers
        navigate_to_page,
        write_errors,
        write_messages,
        onRegisteredKyou,
        onUpdatedKyou,
        onRegisteredTag,
        onUpdatedTag,
        load_application_config,
        show_application_config_dialog,
        open_rykv_dialog,

        // Event relay objects
        dialogHostHandlers,
    }
}
