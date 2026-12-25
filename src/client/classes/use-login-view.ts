import { i18n } from '@/i18n'
import { computed, ref, type Ref } from 'vue'
import type { LoginViewProps } from '@/pages/views/login-view-props'
import type LoginViewEmits from '@/pages/views/login-view-emits'
import { LoginRequest } from '@/classes/api/req_res/login-request'
import router from '@/router'
import { GkillError } from '@/classes/api/gkill-error'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { useTheme } from 'vuetify'
import { enter_after_login } from '@/classes/enter-after-login'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import { LocalAutoLoginRequest } from '@/classes/api/req_res/local-auto-login-request'
import { clear_explicit_logout_mark, has_explicit_logout_mark } from '@/classes/explicit-logout-mark'

export function useLoginView(options: {
    props: LoginViewProps,
    emits: LoginViewEmits,
}) {
    const { props, emits } = options

    // ── Theme ──
    const theme = useTheme()

    // ── State refs ──
    const welcome_emoji = computed(() => theme.current.value.dark ? "⭐️" : "❄️")
    // 初回登録の直後は、登録したユーザIDを入れた状態で開く（use-register-first-account-view.ts）
    const user_id: Ref<string> = ref(read_user_id_from_query())
    const password: Ref<string> = ref("")
    // ログインの問い合わせ中（自動ログインを含む）。成功したら画面を移るまで立てたままにする（移る前に欄が使える状態へ戻ると、
    // 入ったのか入れなかったのかが分からない）。失敗したら false に戻して、手動で入れるようにする
    const is_logging_in: Ref<boolean> = ref(false)

    const app_content_height_px = computed(() => props.app_content_height + 'px')
    const app_content_width_px = computed(() => props.app_content_width + 'px')

    // ── Business logic ──
    function read_user_id_from_query(): string {
        const query_user_id = router.currentRoute.value.query.user_id
        return typeof query_user_id === "string" ? query_user_id : ""
    }

    async function compute_password_sha256(): Promise<string> {
        const encoder = new TextEncoder();
        const msg_uint8 = encoder.encode(password.value);
        const hash_buffer = await crypto.subtle.digest('SHA-256', msg_uint8);

        const hash_array = Array.from(new Uint8Array(hash_buffer));
        const hash_hex = hash_array
            .map((b) => b.toString(16).padStart(2, '0'))
            .join('');
        return hash_hex;
    }

    async function check_logined(): Promise<void> {
        const session_id = props.gkill_api.get_session_id()
        const default_page = props.gkill_api.get_default_page_from_cookie()
        if (session_id && session_id !== "" && default_page && default_page !== "") {
            // 移り終わるまでログイン画面は隠したまま（login-page.vue がプログレスを出している）
            try {
                // ログインの直後、設定を取得する前（「準備中」の間）にページが読み直されると、起動時の画面の Cookie が無い。
                // そのまま進むと、設定に関係なく rykv へ移ってしまうので、設定を取得してから移る
                if (!props.gkill_api.has_default_page_cookie()) {
                    await enter_after_login(session_id)
                    return
                }
                await reset_dialog_history()
                await router.replace("/" + default_page)
            } catch (e) {
                // 移れなかったときは隠したままにしない（プログレスだけの画面で止まる）。原因は画面右上のエラー表示に出す
                emits('requested_show_login_view')
                throw e
            }
            return
        }
        emits('requested_show_login_view')
        await try_local_auto_login()
    }

    // try_local_auto_login は、同じ PC から開いたログイン画面で自動ログインを問い合わせる（ADR-0715）。
    // サーバが「この設定が有効な一般の利用者がちょうど1人」と答えたときだけ入る。明示的にログアウトしたブラウザでは問い合わせない
    // （しないとログアウトした直後にまた入ってしまい、別の利用者へ切り替えられない）。失敗しても画面は出したままにする。
    async function try_local_auto_login(): Promise<void> {
        if (has_explicit_logout_mark()) {
            return
        }
        // 最初の await より前に立てる（setup の中で同期に立つので、問い合わせの間に入力欄が使える状態で出ることがない）
        is_logging_in.value = true
        try {
            const res = await props.gkill_api.local_auto_login(new LocalAutoLoginRequest())
            if (res.errors && res.errors.length !== 0) {
                console.warn('[login] local auto login was refused:', res.errors)
                is_logging_in.value = false
                return
            }
            if (res.session_id && res.session_id !== "") {
                emits('successed_login', res.session_id)
                return
            }
            is_logging_in.value = false
        } catch (e) {
            console.warn('[login] local auto login request failed:', e)
            is_logging_in.value = false
        }
    }

    async function try_login(user_id: string): Promise<boolean> {
        // 問い合わせ中（自動ログインを含む）は重ねて送らない
        if (is_logging_in.value) {
            return false
        }
        const succeeded = await request_login(user_id)
        // 成功したら画面を移るまで立てたままにする
        is_logging_in.value = succeeded
        return succeeded
    }

    async function request_login(user_id: string): Promise<boolean> {
        // 未入力チェック
        try {
            if (user_id === "") {
                const error = new GkillError()
                error.error_code = GkillErrorCodes.user_id_is_blank
                error.error_message = i18n.global.t("REQUEST_INPUT_USER_ID_MESSAGE")
                const errors = new Array<GkillError>()
                errors.push(error)
                emits('received_errors', errors)
                return false
            }
            // パスワード欄は空でも送る。「同じ PC ならパスワード不要」の設定が有効な利用者は、同じ PC からなら空で入れる（ADR-0715）。
            // 設定が無効・同じ PC でないときは、サーバが「ユーザIDかパスワードが違う」と答える

            is_logging_in.value = true

            // クッキーとかキャッシュの削除
            await props.gkill_api.clear_browser_datas()

            // request作成
            const req = new LoginRequest()
            req.user_id = user_id
            // 空欄は空文字のまま送る（SHA-256("") を送ると、サーバはパスワードなしの要求だと分からない）
            req.password_sha256 = password.value === "" ? "" : await compute_password_sha256()

            // ログインとエラーチェック
            const res = await props.gkill_api.login(req)
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return false
            }
            if (res.messages && res.messages.length !== 0) {
                emits('received_messages', res.messages)
            }

            // 手動でログインできたので「明示的にログアウトした」フラグを消す（次からまた自動ログインを試す）
            clear_explicit_logout_mark()
            emits('successed_login', res.session_id)
            return true
        } catch (e) {
            // TLSの場合、サーバ証明書が入っていないとログインできない。
            // 実際は設定の条件によるもので不具合ではないので warn。
            console.warn('[login] request failed (certificate may be missing):', e)
            const error = new GkillError()
            error.error_code = GkillErrorCodes.required_certificate
            error.error_message = i18n.global.t("REQUEST_CERTIFICATE_REQUIRED_MESSAGE")
            const errors = new Array<GkillError>()
            errors.push(error)
            emits('received_errors', errors)
            return false
        }
    }

    // ── Init calls ──
    check_logined()

    // ── Return ──
    return {
        // State
        welcome_emoji,
        user_id,
        password,
        is_logging_in,
        app_content_height_px,
        app_content_width_px,

        // Business logic
        try_login,
    }
}
