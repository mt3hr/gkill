'use strict'

import { GkillAPIRequest } from '../gkill-api-request'

// メモ帳（KFTL）のテキストを解析だけする要求（Go 側 req_res.ParseKFTLTextRequest）。何も書かない。
// キー入力のたびに送って「誤りのある行」に色を付け、保存の直前にも送って未知タグ・未知ボード名の確認に使う（ADR-0507）。
export class ParseKFTLTextRequest extends GkillAPIRequest {

    kftl_text: string = ""

    constructor() {
        super()
    }

}
