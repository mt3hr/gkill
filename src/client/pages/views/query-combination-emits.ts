'use strict'

import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { TreeEdit } from '@/classes/api/find_query/find-query-tree'

/** 今の条件の全体と選んでいる条件の ID を受け取り、作り変えた条件を返す。できなければ null */
export type EditTree = (query: FindKyouQuery, selected_id: string) => TreeEdit | null

export interface QueryCombinationEmits {
    (e: 'request_update_use_combination', use_combination: boolean): void
    (e: 'request_clear_combination'): void
    (e: 'requested_select_condition', id: string): void
    /** 各節に入力中の内容は受け取り側だけが知っているので、作り変えた結果ではなく、作り変え方を渡す */
    (e: 'requested_edit_tree', edit: EditTree): void
}
