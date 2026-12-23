'use strict'

import type { GkillError } from "@/classes/api/gkill-error"
import type { GkillMessage } from "@/classes/api/gkill-message"

export default interface LoginViewEmits {
    (e: 'received_messages', message: Array<GkillMessage>): void
    (e: 'received_errors', errors: Array<GkillError>): void
    (e: 'successed_login', session_id: string): void
    // ログイン済みではない（または起動時の画面へ移れなかった）ので、隠していたログイン画面を出してほしい
    (e: 'requested_show_login_view'): void
}
