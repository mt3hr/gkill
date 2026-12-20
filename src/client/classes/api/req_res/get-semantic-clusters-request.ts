'use strict'

import { FindKyouQuery } from '../find_query/find-kyou-query'
import { GkillAPIRequest } from '../gkill-api-request'

/**
 * 意味の近い記録のまとまり（概念）の木を頼む。画面で使うものだけを持つ
 * （特徴語・期間・例などは、MCP から同じ API で取れる）。
 */
export class GetSemanticClustersRequest extends GkillAPIRequest {

    /** 対象の記録の検索条件。件数と名前は、これに合う記録だけから作られる。1件も合わない概念は返らない */
    query: FindKyouQuery

    /** size は概念そのものの大きい順。検索条件を変えても並びが変わらない */
    sort: 'size'

    /** 中の概念を何階層まで返すか */
    depth: number

    limit: number

    constructor() {
        super()
        this.query = new FindKyouQuery()
        this.sort = 'size'
        this.depth = 5
        this.limit = 500
    }

}
