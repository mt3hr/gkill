'use strict'

export class Account {

    user_id: string

    is_admin: boolean

    is_enable: boolean

    password_reset_token: string | null

    // password_reset_token_expiration はリセットトークンの有効期限。
    // get_server_configs のレスポンスはただの JSON をそのままキャストしているので
    // Date ではなくサーバが返すRFC3339文字列のまま入る
    password_reset_token_expiration: string | null

    // allow_passwordless_local_login は「同じ PC からならパスワードなしでログインできる」設定。
    // 付け外しは管理者だけ（update_account_passwordless_local_login。ADR-0715）
    allow_passwordless_local_login: boolean

    constructor() {
        this.user_id = ""
        this.is_admin = false
        this.is_enable = false
        this.password_reset_token = null
        this.password_reset_token_expiration = null
        this.allow_passwordless_local_login = false
    }

}


