'use strict'

import { GkillAPIRequest } from '../gkill-api-request'

// 「同じ PC ならパスワード不要」の印を付け外しする要求（管理者だけ。ADR-0715）。
// update_account_status に欄を足さず別にしてあるのは、あちらの enable を送り忘れると無効化されるため
export class UpdateAccountPasswordlessLocalLoginRequest extends GkillAPIRequest {

    target_user_id: string

    allow: boolean

    constructor() {
        super()
        this.target_user_id = ""
        this.allow = false
    }

}
