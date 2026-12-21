'use strict'

import { GkillAPIRequest } from '../gkill-api-request'
import { browser_time_zone } from '../../browser-time-zone'

// メモ帳（KFTL）のテキストを解析だけする要求（Go 側 req_res.ParseKFTLTextRequest）。何も書かない。
// キー入力のたびに送って「誤りのある行」に色を付け、保存の直前にも送って未知タグ・未知ボード名の確認に使う（ADR-0507）。
export class ParseKFTLTextRequest extends GkillAPIRequest {

    kftl_text: string = ""

    // 書いた日時（「18:00」など）を読む時間帯。サーバと端末の時間帯が違っても、端末の時刻として読ませる
    time_zone: string = browser_time_zone()

    constructor() {
        super()
    }

}
