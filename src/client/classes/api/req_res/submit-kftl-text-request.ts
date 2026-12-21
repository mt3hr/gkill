'use strict'

import { GkillAPIRequest } from '../gkill-api-request'
import { browser_time_zone } from '../../browser-time-zone'

// メモ帳（KFTL）のテキストをサーバに解釈・記録させる要求（Go 側 req_res.SubmitKFTLTextRequest）。
// 解釈と書き込みはサーバの1実装だけで行う（ADR-0507）。Wear OS / MCP と同じ入口。
export class SubmitKFTLTextRequest extends GkillAPIRequest {

    kftl_text: string = ""

    // 書いた日時（「18:00」など）を読む時間帯。サーバと端末の時間帯が違っても、端末の時刻として読ませる
    time_zone: string = browser_time_zone()

    // 同じ送信の再配送を1回の登録にまとめるためのキー。送信のたびに新しい UUID を発行する
    // （内容ハッシュにしない ―― 意図した同一内容の再送まで1つにまとめられて記録できなくなる）
    idempotency_key: string = ""

    constructor() {
        super()
    }

}
