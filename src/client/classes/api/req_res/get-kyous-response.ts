'use strict'

import { Kyou } from '@/classes/datas/kyou'
import { GkillAPIResponse } from '../gkill-api-response'

export class GetKyousResponse extends GkillAPIResponse {

    kyous: Array<Kyou>

    // 意味検索用のデータが未作成で、探す対象に入らなかった記録の数。意味検索でなければ 0。
    // 応答は JSON をそのまま使うので、この欄を返さない古いサーバでは undefined になる（読む側で ?? 0）
    semantic_pending_count: number

    constructor() {
        super()
        this.kyous = new Array<Kyou>()
        this.semantic_pending_count = 0
    }

}


