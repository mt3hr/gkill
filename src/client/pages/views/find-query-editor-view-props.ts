'use strict'

import type { FindKyouQuery } from "@/classes/api/find_query/find-kyou-query"
import type { GkillAPI } from "@/classes/api/gkill-api"
import type { ApplicationConfig } from "@/classes/datas/config/application-config"

export interface FindQueryEditorViewProps {
    application_config: ApplicationConfig
    gkill_api: GkillAPI
    inited: boolean
    find_kyou_query: FindKyouQuery
    // キーワード欄で「意味」と「類似」を選べるか（keyword-query-props.ts）
    is_semantic_selectable?: boolean
    // 条件を組み合わせられるか。組み合わせた条件を使える所（ライフログビューの保存した検索条件）だけで true にする
    is_combination_available?: boolean
}
