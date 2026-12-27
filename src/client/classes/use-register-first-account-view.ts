import { i18n } from '@/i18n'
import { computed, ref, type Ref } from 'vue'
import router from '@/router'
import { useRoute } from 'vue-router'
import { SetNewPasswordRequest } from '@/classes/api/req_res/set-new-password-request'
import { AddAccountRequest } from '@/classes/api/req_res/add-account-request'
import { Account } from '@/classes/datas/config/account'
import { LogoutRequest } from '@/classes/api/req_res/logout-request'
import { LoginRequest } from '@/classes/api/req_res/login-request'
import { GetServerConfigsRequest } from '@/classes/api/req_res/get-server-configs-request'
import { GkillMessage } from '@/classes/api/gkill-message'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { useTheme } from 'vuetify'
import { clear_explicit_logout_mark } from '@/classes/explicit-logout-mark'
import { enter_after_login } from '@/classes/enter-after-login'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import { UpdateAccountPasswordlessLocalLoginRequest } from '@/classes/api/req_res/update-account-passwordless-local-login-request'
import { MIN_PASSWORD_LENGTH, check_register_password, generate_discarded_password, is_loopback_hostname, is_password_too_short, sha256_hex } from '@/classes/register-first-account-password'
import type { RegisterFirstAccountViewProps } from '@/pages/views/register-first-account-view-props'
import type { RegisterFirstAccountViewEmits } from '@/pages/views/register-first-account-view-emits'

enum RegisterStatus {
    none = 0,
    reseted_admin_password = 1,
    added_account = 2,
    reseted_account_password = 3,
    done = 4,
}

export function useRegisterFirstAccountView(options: {
    props: RegisterFirstAccountViewProps,
    emits: RegisterFirstAccountViewEmits,
}) {
    const { props, emits } = options

    const theme = useTheme()

    // ── State refs ──
    const welcome_emoji = computed(() => theme.current.value.dark ? "⭐️" : "❄️")
    const admin_account_password_reset_token: Ref<string> = ref(useRoute().query.reset_token ? useRoute().query.reset_token!.toString() : "")
    const user_id: Ref<string> = ref(useRoute().query.user_id ? useRoute().query.user_id!.toString() : "")
    const password: Ref<string> = ref("")
    const password_retype: Ref<string> = ref("")
    const admin_password: Ref<string> = ref("")
    const admin_password_retype: Ref<string> = ref("")
    const register_state = ref(RegisterStatus.none)
    const is_submiting = ref(false)
    // 欄の下に出すエラー。空なら出さない
    const field_errors = ref({ user_id: "", password: "", password_retype: "", admin_password: "", admin_password_retype: "" })

    // 「同じPCならパスワード不要」のチェック（ADR-0715）。この設定は同じ PC のブラウザからしか使えないので、
    // 別の端末から開いたときは欄を出さない。デフォルトはチェックなし（パスワードを入れて登録する人の動作を変えない）
    const can_allow_passwordless_local_login = is_loopback_hostname(window.location.hostname)
    const allow_passwordless_local_login: Ref<boolean> = ref(false)

    // 空欄で進めたときに設定して捨てるパスワード。登録は途中のステップから再開することがあるので、
    // 一度作ったら同じものを使い続ける（管理者のパスワードは後のステップのログインにも使う）
    let discarded_password = ""
    let discarded_admin_password = ""

    // 登録の途中で作った管理者のセッション。登録が終わったら全部破棄する
    const admin_session_ids = new Array<string>()

    // ── Computed ──
    const app_content_height_px = computed(() => props.app_content_height + 'px')
    const app_content_width_px = computed(() => props.app_content_width + 'px')

    // ── Business logic ──
    function is_passwordless(): boolean {
        return can_allow_passwordless_local_login && allow_passwordless_local_login.value
    }

    // 実際に設定するパスワードのハッシュ。空欄で進めたなら乱数のパスワードを使う
    async function password_sha256(): Promise<string> {
        if (password.value === "" && is_passwordless()) {
            if (discarded_password === "") {
                discarded_password = generate_discarded_password()
            }
            return sha256_hex(discarded_password)
        }
        return sha256_hex(password.value)
    }

    async function admin_password_sha256(): Promise<string> {
        if (admin_password.value === "" && is_passwordless()) {
            if (discarded_admin_password === "") {
                discarded_admin_password = generate_discarded_password()
            }
            return sha256_hex(discarded_admin_password)
        }
        return sha256_hex(admin_password.value)
    }

    // パスワード欄の組を検査し、だめなら欄の下に出す文を返す
    // 短すぎることは、再入力欄がまだ空でも食い違っていても出す（再入力を直してから初めて分かると、打ち直しが2回になる）
    function check_password_pair(input: string, retype: string): { password: string, retype: string } {
        const too_short = is_password_too_short(input) ? i18n.global.t("PASSWORD_TOO_SHORT_MESSAGE", { min: MIN_PASSWORD_LENGTH }) : ""
        const check = check_register_password(input, retype, is_passwordless())
        if (check === 'blank') {
            const request_input = i18n.global.t("REQUEST_INPUT_PASSWORD_MESSAGE")
            return { password: input === "" ? request_input : too_short, retype: retype === "" ? request_input : "" }
        }
        if (check === 'mismatch') {
            return { password: too_short, retype: i18n.global.t("INVALID_RETYPED_PASSWORD_MESSAGE") }
        }
        if (check === 'too_short') {
            return { password: too_short, retype: "" }
        }
        return { password: "", retype: "" }
    }

    // どの欄を直せばよいか分かるように、エラーはその欄の下に出す。押すたびに作り直すので、直した欄からは消える
    function update_field_errors(): boolean {
        const account = check_password_pair(password.value, password_retype.value)
        const admin = check_password_pair(admin_password.value, admin_password_retype.value)
        field_errors.value = {
            user_id: user_id.value === "" ? i18n.global.t("REQUEST_INPUT_USER_ID_MESSAGE") : "",
            password: account.password,
            password_retype: account.retype,
            admin_password: admin.password,
            admin_password_retype: admin.retype,
        }
        return Object.values(field_errors.value).every(field_error => field_error === "")
    }

    // 登録した利用者でログインする。登録そのものは終わっているので、失敗してもエラーにせず、ログイン画面から入ってもらう
    async function login_registered_account(): Promise<string> {
        try {
            const req = new LoginRequest()
            req.user_id = user_id.value
            req.password_sha256 = await password_sha256()
            const res = await props.gkill_api.login(req)
            if (res.errors && res.errors.length !== 0) {
                console.warn('[register] login after registration was refused:', res.errors)
                return ""
            }
            return res.session_id
        } catch (e: unknown) {
            console.warn('[register] login after registration failed:', e)
            return ""
        }
    }

    // 管理者のセッションを残すと、登録しただけの人の端末に管理者の権限が残る。
    // 登録そのものは終わっているので、破棄に失敗しても登録は成功のまま進める
    async function discard_admin_sessions(): Promise<void> {
        for (const session_id of admin_session_ids.splice(0)) {
            const req = new LogoutRequest()
            req.session_id = session_id
            try {
                const res = await props.gkill_api.logout(req)
                if (res.errors && res.errors.length !== 0) {
                    emits('received_errors', res.errors)
                }
            } catch (e: unknown) {
                console.error('failed to discard admin session', e)
            }
        }
    }

    async function try_register_account(): Promise<boolean> {
        is_submiting.value = true
        if (!update_field_errors()) {
            is_submiting.value = false
            return false
        }

        // 1.Adminのパスワードリセットトークンを受け取る（クエリパラメータ）
        // 2.Adminのパスワードリセットを実施する
        // 3.Adminのログインセッションを取得する（Adminのパスワード情報は画面が持ってる）
        // 4.アカウント追加を行う
        // 5.アカウントのパスワードリセットトークンを取得する（管理者権限使用）
        // 6.アカウントのパスワードをリセットする
        // 7.Adminのログインセッションを破棄する
        // 8.登録完了メッセージを出し、登録した利用者でログインして最初の画面へ移る
        switch (register_state.value) {
            case RegisterStatus.none: {
                // 1.Adminのパスワードリセットトークンを受け取る（クエリパラメータ）
                // 2.Adminのパスワードリセットを実施する
                const set_new_password_admin_req = new SetNewPasswordRequest()
                set_new_password_admin_req.user_id = "admin"
                set_new_password_admin_req.reset_token = admin_account_password_reset_token.value
                set_new_password_admin_req.new_password_sha256 = await admin_password_sha256()

                const set_new_password_admin_res = await props.gkill_api.set_new_password(set_new_password_admin_req)
                if (set_new_password_admin_res.errors && set_new_password_admin_res.errors.length !== 0) {
                    emits('received_errors', set_new_password_admin_res.errors)
                    is_submiting.value = false
                    return false
                }
                register_state.value = RegisterStatus.reseted_admin_password
            }
             
            case RegisterStatus.reseted_admin_password: {
                // 3.Adminのログインセッションを取得する（Adminのパスワード情報は画面が持ってる）
                // 4.アカウント追加を行う
                const login_admin_account_req = new LoginRequest()
                login_admin_account_req.user_id = "admin"
                login_admin_account_req.password_sha256 = await admin_password_sha256()

                const login_admin_account_res = await props.gkill_api.login(login_admin_account_req)
                if (login_admin_account_res.errors && login_admin_account_res.errors.length !== 0) {
                    emits('received_errors', login_admin_account_res.errors)
                    is_submiting.value = false
                    return false
                }

                admin_session_ids.push(login_admin_account_res.session_id)

                const add_account_req = new AddAccountRequest()
                add_account_req.session_id = login_admin_account_res.session_id
                add_account_req.do_initialize = true
                add_account_req.account_info = new Account()
                add_account_req.account_info.is_admin = false
                add_account_req.account_info.is_enable = true
                add_account_req.account_info.user_id = user_id.value

                const add_account_res = await props.gkill_api.add_account(add_account_req)
                if (add_account_res.errors && add_account_res.errors.length !== 0) {
                    emits('received_errors', add_account_res.errors)
                    is_submiting.value = false
                    return false
                }
                register_state.value = RegisterStatus.added_account
            }
             
            case RegisterStatus.added_account: {
                // 5.アカウントのパスワードリセットトークンを取得する（管理者権限使用）
                // 6.アカウントのパスワードをリセットする
                const login_admin_account_req = new LoginRequest()
                login_admin_account_req.user_id = "admin"
                login_admin_account_req.password_sha256 = await admin_password_sha256()

                const login_admin_account_res = await props.gkill_api.login(login_admin_account_req)
                if (login_admin_account_res.errors && login_admin_account_res.errors.length !== 0) {
                    emits('received_errors', login_admin_account_res.errors)
                    is_submiting.value = false
                    return false
                }

                admin_session_ids.push(login_admin_account_res.session_id)

                const get_server_configs_req = new GetServerConfigsRequest()
                get_server_configs_req.session_id = login_admin_account_res.session_id

                const get_server_configs_res = await props.gkill_api.get_server_configs(get_server_configs_req)
                if (get_server_configs_res.errors && get_server_configs_res.errors.length !== 0) {
                    emits('received_errors', get_server_configs_res.errors)
                    is_submiting.value = false
                    return false
                }

                const server_config = get_server_configs_res.server_configs.find((server_config) => server_config.enable_this_device)
                const account = server_config?.accounts.find((account) => account.user_id === user_id.value)

                // 「同じPCならパスワード不要」の設定を保存する。パスワードの設定（リセットトークンを使い切る）より前に置く。
                // 後に置くと、設定の保存に失敗してこのステップからやり直したとき、使い切ったトークンでパスワードの設定が失敗する。
                // 設定は保存し直しても結果が同じなので、前に置けばやり直しても困らない
                if (is_passwordless()) {
                    const passwordless_req = new UpdateAccountPasswordlessLocalLoginRequest()
                    passwordless_req.session_id = login_admin_account_res.session_id
                    passwordless_req.target_user_id = user_id.value
                    passwordless_req.allow = true
                    const passwordless_res = await props.gkill_api.update_account_passwordless_local_login(passwordless_req)
                    if (passwordless_res.errors && passwordless_res.errors.length !== 0) {
                        emits('received_errors', passwordless_res.errors)
                        is_submiting.value = false
                        return false
                    }
                }

                const set_new_password_req = new SetNewPasswordRequest()
                set_new_password_req.user_id = user_id.value
                set_new_password_req.reset_token = account?.password_reset_token ?? ""
                set_new_password_req.new_password_sha256 = await password_sha256()

                const set_new_password_res = await props.gkill_api.set_new_password(set_new_password_req)
                if (set_new_password_res.errors && set_new_password_res.errors.length !== 0) {
                    emits('received_errors', set_new_password_res.errors)
                    is_submiting.value = false
                    return false
                }
                register_state.value = RegisterStatus.reseted_account_password
            }
             
            case RegisterStatus.reseted_account_password: {
                // 7.Adminのログインセッションを破棄する
                await discard_admin_sessions()

                // 8.登録完了メッセージを出し、登録した利用者でログインして最初の画面へ移る
                const message = new GkillMessage()
                message.message = i18n.global.t("REGISTERED_ACCOUNT_MESSAGE")
                message.message_code = GkillMessageCodes.added_account
                emits('received_messages', [message])
                register_state.value = RegisterStatus.done
            }
             
            default: {
                // ログイン画面と同じく、前の利用者のデータがこのブラウザに残っていれば消してから入る。
                // 管理者のセッションの破棄はここより前に済んでいる
                // 画面が移るまで待たせるので「準備中」を出す（出さないと、登録が終わったのに画面が変わらないように見える）
                emits('updated_is_preparing', true)
                try {
                    await props.gkill_api.clear_browser_datas()
                    const session_id = await login_registered_account()
                    if (session_id !== "") {
                        clear_explicit_logout_mark()
                        await enter_after_login(session_id)
                        return true
                    }
                    await reset_dialog_history()
                    // ログイン画面は見た目がこの画面とほぼ同じなので、ユーザIDを入れた状態で開く
                    // (空のまま開くと「登録画面に残った」と見分けにくい)
                    await router.replace({ path: "/", query: { user_id: user_id.value } })
                    return true
                } catch (e: unknown) {
                    // 移れなかった。画面へ戻して、もう一度押せるようにする（登録は済んでいるので、次は移るところからやり直す）
                    emits('updated_is_preparing', false)
                    is_submiting.value = false
                    throw e
                }
            }
        }
    }

    // ── Return ──
    return {
        // State
        welcome_emoji,
        user_id,
        password,
        password_retype,
        admin_password,
        admin_password_retype,
        register_state,
        is_submiting,
        field_errors,
        can_allow_passwordless_local_login,
        allow_passwordless_local_login,

        // Computed
        app_content_height_px,
        app_content_width_px,

        // Constants
        RegisterStatus,

        // Business logic
        try_register_account,
    }
}
