'use strict'

import { GkillAPIRequest } from '../gkill-api-request'

/**
 * /api/get_kyous_mcp に渡す検索条件。
 *
 * FindKyouQuery（列の検索条件）は使わない。TS 側の FindKyouQuery には `ids` が無く、
 * コンストラクタデフォルト（tags / reps の `[]` = 0件指定など）をサーバへ送ると、意図しない絞り込みがエラーも出ずにかかる。
 * ここは「ID を渡して型付きデータを取得する」だけなので、送るのは ID と行の種類の選び方だけにし、
 * ほかの欄は送らない（Go 側で null = 未使用になる。gkill-find-query スキル）
 */
export interface GetKyousMCPQuery {
    ids: Array<string>
    include_create_mi: boolean
    include_end_timeis: boolean
}

export class GetKyousMCPRequest extends GkillAPIRequest {

    query: GetKyousMCPQuery

    /** 1..1000 にサーバがクランプする */
    limit: number

    /** 続きの頁を取るときだけ前の応答の next_cursor を入れる */
    cursor: string

    /** 応答の大きさの厳密な上限（MB）。超えた分は has_more で続きになる */
    max_size_mb: number

    /** 付随の実行中 TimeIs を載せるか。カレンダーは使わないので false にする */
    is_include_timeis: boolean

    constructor() {
        super()
        this.query = { ids: [], include_create_mi: true, include_end_timeis: false }
        this.limit = 1000
        this.cursor = ''
        this.max_size_mb = 16
        this.is_include_timeis = false
    }
}
