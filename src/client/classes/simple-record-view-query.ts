'use strict'

import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'

/**
 * 記録ビュー（simple_record_view）のサイドバーで選べる条件。タグとワードの2つだけ。
 *
 * タグは「選んだタグのどれかが付いた記録」（OR だけ。利用者の判断で AND は付けない）。
 * ワードは空白区切りで「全部を含む」。先頭に `-` を付けた語は除外する（rykv と同じ書き方）。
 */
export interface SimpleRecordViewCondition {
    tags: Array<string>
    keywords: string
}

export function new_simple_record_view_condition(): SimpleRecordViewCondition {
    return { tags: [], keywords: '' }
}

/**
 * 記録ビューの検索条件を、サイドバーの条件から毎回組み立てる（保存しない）。
 *
 * 土台は rykv の既定の条件（保管場所の選び方と、強制的に隠すタグを設定から読むため）。そこから:
 * - **期間は外す（全期間）。** 紹介した相手や新しい利用者は記録が少なく、サンプルは過去の記録なので、
 *   期間で切ると最初の画面が空になる
 * - **タグは、何も選んでいなければ絞らない（`null`）。** rykv の既定は「初期チェックのタグ」を列挙して
 *   条件に凍らせるので、その後に作ったタグだけが付いた記録が黙って一覧から消える（ADR-0404）。
 *   強制的に隠すタグ（`hide_tags`）は土台が適用済みなので、そのまま効く
 * - **ワードが空なら絞らない（`null`）。** 空配列 `[]` でも「語の条件なし」だが、null のほうが意味が明確
 *
 * `query_id` は記録ビューの1列の同一性。呼び出し側が誕生時に1回だけ採番したものを渡し、ここでは作らない。
 * TypeScript 側で `undefined` を入れない（gkill-find-query スキル）。
 */
export function build_simple_record_view_query(
    application_config: ApplicationConfig,
    condition: SimpleRecordViewCondition,
    query_id: string,
): FindKyouQuery {
    const query = FindKyouQuery.generate_default_query_for_rykv(application_config)
    query.query_id = query_id

    query.calendar_start_time = null
    query.calendar_end_time = null

    query.tags = condition.tags.length !== 0 ? condition.tags.concat() : null
    query.tags_and = false

    const keywords = condition.keywords.trim()
    query.keywords = keywords
    query.words_and = true
    if (keywords === '') {
        query.words = null
        query.not_words = null
    } else {
        // parse_words_and_not_words は words / not_words のどちらかが非 null のときだけ動く
        query.words = []
        query.not_words = []
        query.parse_words_and_not_words()
    }
    return query
}
