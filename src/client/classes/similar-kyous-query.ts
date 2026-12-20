'use strict'

import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { normalize_result_options } from '@/classes/api/find_query/kyou-sort-type'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'

/**
 * 記録を1つ選んで「類似検索」をするときの検索条件。期間や種類では絞らず、近い順に並べる。
 * 件数では絞らない（どこまで近いものを出すかは、サーバの近さの下限だけで決まる）。
 * 今見ている列の条件は使わない。ただし、非表示に設定したタグの記録は、ここでも出さない。
 */
export function build_similar_kyous_query(kyou_id: string, application_config: ApplicationConfig): FindKyouQuery {
    return to_similar_kyous_query(new FindKyouQuery(), kyou_id, application_config)
}

/**
 * 類似検索の結果をライフログビューの列で開くときの条件。default_query は、サイドバーのデフォルトの条件。
 *
 * サイドバーは、渡した条件を各欄に読み込んでから条件を作り直す。作り直したものと1つでも違うと、
 * 触っていないのに検索し直すので、欄に無い項目（サイドバーの表示用の項目など）はデフォルトの条件のまま使う。
 */
export function build_similar_kyous_column_query(kyou_id: string, default_query: FindKyouQuery, application_config: ApplicationConfig): FindKyouQuery {
    const query = default_query.clone()
    query.keywords = ''
    query.words = null
    query.not_words = null
    query.semantic_text = null
    query.timeis_words = null
    query.timeis_not_words = null
    query.timeis_tags = null
    query.calendar_start_time = null
    query.calendar_end_time = null
    query.map_latitude = null
    query.map_longitude = null
    query.map_radius = null
    query.period_of_time_start_time_second = null
    query.period_of_time_end_time_second = null
    query.period_of_time_week_of_days = null
    query.is_image_only = false
    query.mi_board_name = null
    query.semantic_min_score = null
    query.semantic_top_k = null
    query.semantic_max_per_text = null
    query.semantic_image_min_score = null
    return to_similar_kyous_query(query, kyou_id, application_config)
}

function to_similar_kyous_query(query: FindKyouQuery, kyou_id: string, application_config: ApplicationConfig): FindKyouQuery {
    query.similar_kyou_id = kyou_id
    // 初期値の [] は「1つも選んでいない」で0件になる。null が「絞らない」
    query.tags = null
    query.apply_hide_tags(application_config)
    query.reps = null
    // 打刻の開始と終了は同じ記録なので、類似検索では1件になる。終了も集めると、全部の期間では1秒ほど遅くなる
    query.include_end_timeis = false
    // 近い順になる
    query.is_sort_type_selected = false
    normalize_result_options(query)
    return query
}
