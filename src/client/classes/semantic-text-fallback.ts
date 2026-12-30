'use strict'

import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { normalize_result_options } from '@/classes/api/find_query/kyou-sort-type'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'

/**
 * 「意味」の条件をそのまま使ってよいか。モデルが入っていない環境では使えない。
 *
 * HTML 出力は例外で、いつも使ってよい。埋め込んだ条件と1つでも違うと、埋め込んだ記録を条件で絞り直して
 * 一覧が欠ける（exported-kyou-payload.ts の narrow_column_kyous）。出力ではキーワード欄そのものを隠している。
 */
export function is_semantic_text_usable(application_config: ApplicationConfig): boolean {
    return application_config.is_semantic_search_available || application_config.for_export_kyou
}

/** 「似た記録」を探せるか。HTML 出力はサーバへ聞けないので探せない */
export function is_similar_search_usable(application_config: ApplicationConfig): boolean {
    return application_config.is_similar_search_available && !application_config.for_export_kyou
}

/**
 * 使えない環境で、意味検索の条件を使える形に読み替える（query を直接書き換える）。
 * モデルを外した後も、列や保存した検索条件には意味検索の条件が残る。画面は使えない条件を出さないので、
 * そのまま送ると、外しようのない0件の列になる。
 *
 * - 「意味」: 同じ文のワード検索（And / Or）にする
 * - 「類似」: 読み替えない。ID はワード検索にできず、外すと絞り込みなしの全件になる。
 *   キーワード欄は、使えない環境でも選んであれば「類似」を出すので、そこで外せる
 */
export function replace_unusable_semantic_text(query: FindKyouQuery, application_config: ApplicationConfig): void {
    if (is_semantic_text_usable(application_config)) {
        return
    }
    // 並び順は組み合わせた条件も見て決めるので、中の条件を先に読み替える
    query.and?.forEach(condition => replace_unusable_semantic_text(condition, application_config))
    query.or?.forEach(condition => replace_unusable_semantic_text(condition, application_config))
    if (query.semantic_text !== null) {
        query.semantic_text = null
        // 「ワードを使う」のフラグ。語へ分けるのは送る直前（parse_words_and_not_words）で、元は keywords
        query.words = []
        query.not_words = []
    }
    normalize_result_options(query)
}
