'use strict'

import type { FindKyouQuery } from './find-kyou-query'
import { default_mi_sort_type } from './mi-sort-type'

/**
 * 検索結果の並び順（FindKyouQuery.sort_type）。Mi 画面の並び（MiSortType）とは別物。
 *
 * サーバ（src/server/gkill/api/find/kyou_sort_type.go）と MCP には古い順もあるが、画面で選べるのはここにあるものだけ。
 * 決め方と却下案: documents/adr/0121-kyou-sort-type-in-find-query.md
 */
export enum KyouSortType {
    related_time_desc = "related_time_desc",
    create_time_desc = "create_time_desc",
    update_time_desc = "update_time_desc",
    /** 検索文か、元になる記録に近い順。どちらでも探していなければ関連日時順になる */
    semantic_score = "semantic_score",
}

/** アイコンを押すたびに切り替わる順番。近さは「意味」と「類似」の列だけ */
const kyou_sort_type_cycle: ReadonlyArray<KyouSortType> = [
    KyouSortType.related_time_desc,
    KyouSortType.create_time_desc,
    KyouSortType.update_time_desc,
    KyouSortType.semantic_score,
]

export function parse_kyou_sort_type(value: unknown): KyouSortType {
    return kyou_sort_type_cycle.find(sort_type => sort_type === value) ?? KyouSortType.related_time_desc
}

/** 自分か、組み合わせた条件のどれかが match に当てはまるか。Not の条件は、残る記録に近さが無いので見ない */
function any_condition(query: FindKyouQuery, match: (condition: FindKyouQuery) => boolean): boolean {
    return match(query)
        || (query.and ?? []).concat(query.or ?? []).some(condition => !condition.not && any_condition(condition, match))
}

/**
 * 近さで選ぶ条件か（組み合わせた条件も見る）。空白だけの検索文は「まだ何も書いていない」で、使っていないのと同じ
 * （Go の HasSemanticFilterInAny は Not の条件も数えるが、近さのある記録が無いので並びは同じになる）
 */
function has_semantic_filter(query: FindKyouQuery): boolean {
    return any_condition(query, condition => condition.similar_kyou_id !== null
        || (condition.semantic_text !== null && condition.semantic_text.trim() !== ''))
}

/** 「意味」か「類似」を選んでいるか（検索文がまだ空でもよい） */
function is_semantic_selected(query: FindKyouQuery): boolean {
    return query.semantic_text !== null || query.similar_kyou_id !== null
}

/** その条件で sort_type の順に並べられるか */
function is_sortable_by(query: FindKyouQuery, sort_type: KyouSortType): boolean {
    return sort_type !== KyouSortType.semantic_score || has_semantic_filter(query)
}

/** 実際に使う並び順（Go の EffectiveSortType と同じ） */
export function effective_kyou_sort_type(query: FindKyouQuery): KyouSortType {
    return is_sortable_by(query, query.sort_type) ? query.sort_type : KyouSortType.related_time_desc
}

/** アイコンを押したときの、次の並び順 */
export function next_kyou_sort_type(query: FindKyouQuery): KyouSortType {
    const usable = kyou_sort_type_cycle.filter(sort_type => is_sortable_by(query, sort_type))
    return usable[(usable.indexOf(effective_kyou_sort_type(query)) + 1) % usable.length]
}

/**
 * 利用者が並び順を選んでいないときの並び順。「意味」「類似」なら近い順、ほかは関連日時の新しい順。
 * タスクの画面では、並び順の欄を標準から変えていれば、近さより欄の順を優先する（関連日時順は、欄の順に読み替えられる）。
 */
function automatic_kyou_sort_type(query: FindKyouQuery): KyouSortType {
    const is_mi_sort_type_selected = query.for_mi && query.mi_sort_type !== default_mi_sort_type
    return has_semantic_filter(query) && !is_mi_sort_type_selected ? KyouSortType.semantic_score : KyouSortType.related_time_desc
}

/**
 * 並び順と意味検索の絞り方を source から引き継ぐ。どちらもサイドバーに欄が無いので、条件を組み立て直すたびに
 * 引き継がないと、別の欄を変えただけで、選んだ並び順が戻る。
 * target の semantic_text・similar_kyou_id・for_mi・mi_sort_type を決めた後に呼ぶこと。
 */
export function inherit_result_options(target: FindKyouQuery, source: FindKyouQuery): void {
    target.sort_type = source.sort_type
    target.is_sort_type_selected = source.is_sort_type_selected
    target.semantic_min_score = source.semantic_min_score
    target.semantic_top_k = source.semantic_top_k
    target.semantic_max_per_text = source.semantic_max_per_text
    target.semantic_image_min_score = source.semantic_image_min_score
    normalize_result_options(target)
}

/**
 * 並び順と意味検索の絞り方を、今の条件に合う値にそろえる。
 * 「意味」や「類似」で探していなければ、近さが無いと使えない指定を外す。並び順は、利用者が選んでいなければ自動で決める。
 */
export function normalize_result_options(query: FindKyouQuery): void {
    if (!is_semantic_selected(query)) {
        query.semantic_min_score = null
        query.semantic_top_k = null
        query.semantic_max_per_text = null
        query.semantic_image_min_score = null
    }
    if (query.sort_type === KyouSortType.semantic_score && !any_condition(query, is_semantic_selected)) {
        query.is_sort_type_selected = false
    }
    if (!query.is_sort_type_selected) {
        query.sort_type = automatic_kyou_sort_type(query)
    }
}
