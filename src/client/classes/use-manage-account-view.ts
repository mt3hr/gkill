import { type Ref, ref, watch } from 'vue'
import type { ManageAccountViewProps } from '@/pages/views/manage-account-view-props'
import type { ManageAccountViewEmits } from '@/pages/views/manage-account-view-emits'
import type { Account } from '@/classes/datas/config/account'
import { UpdateAccountStatusRequest } from '@/classes/api/req_res/update-account-status-request'
import { UpdateAccountPasswordlessLocalLoginRequest } from '@/classes/api/req_res/update-account-passwordless-local-login-request'
import { GetServerConfigsRequest } from '@/classes/api/req_res/get-server-configs-request'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { ComponentRef } from '@/classes/component-ref'

export function useManageAccountView(options: {
    props: ManageAccountViewProps,
    emits: ManageAccountViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const allocate_rep_dialog = ref<ComponentRef | null>(null)
    const confirm_reset_password_dialog = ref<ComponentRef | null>(null)
    const create_account_dialog = ref<ComponentRef | null>(null)
    const manage_plugin_list_dialog = ref<ComponentRef | null>(null)
    const show_password_reset_link_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    const cloned_accounts: Ref<Array<Account>> = ref(props.server_configs[0].accounts)

    // ── Watchers ──
    watch(() => props.server_configs, () => {
        cloned_accounts.value = props.server_configs[0].accounts
    })

    // ── Business logic ──
    // is_own_account は「今この画面を見ているセッションのアカウント」かを返す。
    // 自分を無効化すると管理画面に入れなくなり、復帰手段がサーバと同じマシンでの
    // CLI操作だけになるので、有効・無効のチェックボックスを触らせない。
    // サーバ側 (handle_update_account_status.go) でも同じ条件で拒否している
    function is_own_account(account: Account): boolean {
        return account.user_id === props.application_config.user_id
    }

    function show_create_account_dialog(): void {
        create_account_dialog.value?.show()
    }

    async function update_is_enable_account(account: Account, is_enable: boolean): Promise<void> {
        const req = new UpdateAccountStatusRequest()
        req.enable = is_enable
        req.target_user_id = account.user_id
        const res = await props.gkill_api.update_account_status(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            emits('received_messages', res.messages)
        }

        emits('requested_reload_server_config')
    }

    // update_allow_passwordless_local_login は「同じ PC ならパスワード不要」の設定を切り替える（管理者だけ。ADR-0715）。
    // この設定が有効な一般の利用者がちょうど1人なら、同じ PC から開いただけでその人で入る（自動ログイン）
    async function update_allow_passwordless_local_login(account: Account, allow: boolean): Promise<void> {
        const req = new UpdateAccountPasswordlessLocalLoginRequest()
        req.allow = allow
        req.target_user_id = account.user_id
        const res = await props.gkill_api.update_account_passwordless_local_login(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        if (res.messages && res.messages.length !== 0) {
            emits('received_messages', res.messages)
        }

        emits('requested_reload_server_config')
    }

    function show_allocate_rep_dialog(account: Account): void {
        allocate_rep_dialog.value?.show(account)
    }

    // プラグインは利用者ごとに別々なので、どのアカウントのプラグインを見るかは行で決まる（ADR-0714）
    function show_manage_plugin_list_dialog(account: Account): void {
        manage_plugin_list_dialog.value?.show(account)
    }

    function show_confirm_reset_password_dialog(account: Account): void {
        confirm_reset_password_dialog.value?.show(account)
    }

    async function show_show_password_reset_link_dialog(account: Account): Promise<void> {
        const req = new GetServerConfigsRequest()
        const res = await props.gkill_api.get_server_configs(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        const accounts = res.server_configs.filter((server_config) => server_config.enable_this_device)[0].accounts
        for (let i = 0; i < accounts.length; i++) {
            if (account.user_id === accounts[i].user_id) {
                show_password_reset_link_dialog.value?.show(accounts[i])
            }
        }
    }

    // ── Event relay objects ──
    const allocateRepDialogHandlers = {
        'requested_reload_server_config': () => emits('requested_reload_server_config'),
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
    }

    const managePluginListDialogHandlers = {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
    }

    const confirmResetPasswordDialogHandlers = {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
        'requested_show_show_password_reset_dialog': (arg0: Account) => show_show_password_reset_link_dialog(arg0),
        'requested_reload_server_config': () => emits('requested_reload_server_config'),
    }

    const createAccountDialogHandlers = {
        'added_account': (arg0: Account) => show_show_password_reset_link_dialog(arg0),
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'requested_reload_server_config': () => emits('requested_reload_server_config'),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
    }

    const showPasswordResetLinkDialogHandlers = {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
        'requested_show_show_password_reset_dialog': (arg0: Account) => show_show_password_reset_link_dialog(arg0),
        'requested_reload_server_config': () => emits('requested_reload_server_config'),
    }

    // ── Return ──
    return {
        // Template refs
        allocate_rep_dialog,
        confirm_reset_password_dialog,
        create_account_dialog,
        manage_plugin_list_dialog,
        show_password_reset_link_dialog,

        // State
        cloned_accounts,

        // Business logic
        is_own_account,
        show_create_account_dialog,
        update_is_enable_account,
        update_allow_passwordless_local_login,
        show_allocate_rep_dialog,
        show_manage_plugin_list_dialog,
        show_confirm_reset_password_dialog,
        show_show_password_reset_link_dialog,

        // Event relay objects
        allocateRepDialogHandlers,
        managePluginListDialogHandlers,
        confirmResetPasswordDialogHandlers,
        createAccountDialogHandlers,
        showPasswordResetLinkDialogHandlers,
    }
}
