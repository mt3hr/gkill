'use strict'

import { GkillAPIRequest } from '../gkill-api-request'

// 記録を削除するといっしょに消えるものを調べる要求（/api/get_delete_kyou_cascade_targets。ADR-0721）。何も消さない。
export class GetDeleteKyouCascadeTargetsRequest extends GkillAPIRequest {

    // 削除しようとしている記録の ID
    target_id: string = ""

    // その記録の種別。行の種類の名前（mi_create / mirekyou_create …）のままでよい
    data_type: string = ""

    constructor() {
        super()
    }

}
