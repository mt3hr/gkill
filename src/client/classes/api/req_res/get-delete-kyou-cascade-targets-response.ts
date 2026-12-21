'use strict'

import { GkillAPIResponse } from '../gkill-api-response'

// いっしょに消えるものの1件。data_type はエンティティ名（tag / text / notification / rekyou / mirekyou）
export interface DeleteTargetRecord {
    id: string
    data_type: string
    // 利用者に見せる中身（タグ名・テキストの本文・通知の本文・リポストタスクのボード名）。リポストでは空
    label: string
}

export class GetDeleteKyouCascadeTargetsResponse extends GkillAPIResponse {

    // 削除しようとしている記録以外で、いっしょに消えるもの
    targets: Array<DeleteTargetRecord> = []

    constructor() {
        super()
    }

}
