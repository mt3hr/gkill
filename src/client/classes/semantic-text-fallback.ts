'use strict'

import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { clear_result_options_without_semantic_text } from '@/classes/api/find_query/kyou-sort-type'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'

/**
 * 「意味」の条件をそのまま使ってよいか。モデルが入っていない環境では使えない。
 *
 * HTML 出力は例外で、いつも使ってよい。焼いた条件と1つでも違うと、焼いた記録を条件で絞り直して
 * 一覧が欠ける（exported-kyou-payload.ts の narrow_column_kyous）。出力ではキーワード欄そのものを隠している。
 */
export function is_semantic_text_usable(application_config: ApplicationConfig): boolean {
    return application_config.is_semantic_search_available || application_config.for_export_kyou
}

/**
 * 「意味」が使えない環境では、「意味」の条件を同じ文のワード検索（And / Or）に読み替える（query を直接書き換える）。
 *
 * モデルを外した後も、列や保存した検索条件には「意味」が残る。画面は使えない「意味」を出さないので、
 * そのまま送ると、外しようのない0件の列になる。
 */
export function replace_unusable_semantic_text(query: FindKyouQuery, application_config: ApplicationConfig): void {
    if (query.semantic_text === null || is_semantic_text_usable(application_config)) {
        return
    }
    query.semantic_text = null
    clear_result_options_without_semantic_text(query)
    // 「ワードを使う」の印。語へ分けるのは送る直前（parse_words_and_not_words）で、元は keywords
    query.words = []
    query.not_words = []
}
