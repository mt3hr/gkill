import { computed, onMounted, onUnmounted, ref, type Ref } from 'vue'
import { build_now_preparing_messages, enter_after_login } from '@/classes/enter-after-login'
import { GkillAPI } from '@/classes/api/gkill-api'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
// デフォルトインポートにするとpackage.json全体(依存一覧とoverrides込み)が
// バンドルに載ってしまうので、versionだけを名前付きで取る
import { version as package_version } from '../../../package.json'
import { delete_gkill_config_cache } from '@/classes/delete-gkill-cache'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import { useGkillMessageFeed } from '@/classes/use-gkill-message-feed'

export function useLoginPage() {
    // ── State refs ──
    const actual_height: Ref<number> = ref(0)
    const element_height: Ref<number> = ref(0)
    const browser_url_bar_height: Ref<number> = ref(0)
    const app_title_bar_height: Ref<number> = ref(50)
    const app_title_bar_height_px = computed(() => app_title_bar_height.value.toString().concat("px"))
    const gkill_api = computed(() => GkillAPI.get_instance())
    const app_content_height: Ref<number> = ref(0)
    const app_content_width: Ref<number> = ref(0)
    const gkill_version: Ref<string> = ref(package_version)
    // Cookie を見てログイン済みかどうかを確かめるまで、ログイン画面を隠してプログレスを出す。
    // ログイン済みなら起動時の画面へ移るまで true のまま（false にすると、開くたびにログイン画面が一瞬見える）
    const is_loading: Ref<boolean> = ref(true)
    // 変えると LoginView を作り直す
    const login_view_key: Ref<number> = ref(0)

    const { push_errors, push_messages } = useGkillMessageFeed()

    function write_errors(errors_: Array<GkillError>): void {
        push_errors(errors_)
    }

    function write_messages(messages_: Array<GkillMessage>): void {
        push_messages(messages_)
    }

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

    async function handle_success_login(session_id: string): Promise<void> {
        // 先に保存しておく（待っている間に再読込しても、ログインしたままになる）
        GkillAPI.get_instance().set_session_id(session_id)
        is_loading.value = true
        write_messages(build_now_preparing_messages())
        await sleep(1500)
        try {
            await enter_after_login(session_id)
        } catch (e: unknown) {
            console.warn('[login] failed to leave the login page:', e)
            // LoginView は成功したあと問い合わせ中のままなので、作り直して押せる状態に戻す。
            // 作り直した LoginView はもう一度だけ移ろうとし、それもだめならログイン画面とエラーを出す（check_logined）
            login_view_key.value++
        }
    }

    // ── Event handlers ──
    function onReceivedErrors(errors: Array<GkillError>): void {
        write_errors(errors)
    }

    function onReceivedMessages(messages: Array<GkillMessage>): void {
        write_messages(messages)
    }

    function onSuccessedLogin(session_id: string): void {
        handle_success_login(session_id)
    }

    function onRequestedShowLoginView(): void {
        is_loading.value = false
    }

    // ── Lifecycle ──
    const onResize = () => {
        resize_content()
    }
    window.addEventListener('resize', onResize)

    onMounted(async () => {
        await reset_dialog_history()
    })

    onMounted(async () => {
        await delete_gkill_config_cache()
    })

    onUnmounted(() => {
        window.removeEventListener('resize', onResize)
    })

    // ── Init ──
    resize_content()

    return {
        // State
        actual_height,
        app_title_bar_height,
        app_title_bar_height_px,
        gkill_api,
        app_content_height,
        app_content_width,
        gkill_version,
        is_loading,
        login_view_key,

        // Event handlers
        onReceivedErrors,
        onReceivedMessages,
        onSuccessedLogin,
        onRequestedShowLoginView,
    }
}
