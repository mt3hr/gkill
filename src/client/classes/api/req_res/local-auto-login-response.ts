'use strict'

import { GkillAPIResponse } from '../gkill-api-response'

// 自動ログインの結果。対象がいなければ session_id と user_id は空で、errors も空（失敗ではない）
export class LocalAutoLoginResponse extends GkillAPIResponse {

    session_id: string

    user_id: string

    constructor() {
        super()
        this.session_id = ""
        this.user_id = ""
    }

}
