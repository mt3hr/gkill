'use strict'

import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { GkillAPI } from '@/classes/api/gkill-api'

export interface QueryCombinationProps {
    gkill_api: GkillAPI
    /** 組み合わせた条件の全体 */
    find_kyou_query: FindKyouQuery
    /** 中身を下の各節に出している条件の ID */
    selected_condition_id: string
    /** デフォルトの条件。要約で、選んだものだけを書くために使う */
    default_query: FindKyouQuery
    /** 一覧を見せるだけにする（HTML 出力） */
    is_readonly?: boolean
}
