'use strict'

import { GkillAPIRequest } from '../gkill-api-request'

// 同じ PC の自動ログインの問い合わせ（ADR-0715）。資格情報は持たない
export class LocalAutoLoginRequest extends GkillAPIRequest {

    constructor() {
        super()
    }

}
