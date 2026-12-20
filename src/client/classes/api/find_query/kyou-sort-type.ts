'use strict'

import type { FindKyouQuery } from './find-kyou-query'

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
    /** 検索文に近い順。意味検索をしていなければ関連日時順になる */
    semantic_score = "semantic_score",
    /** 選んだ概念の中心に近い順（その概念らしい順）と、遠い順。概念で絞っていなければ関連日時順になる */
    cluster_center_near = "cluster_center_near",
    cluster_center_far = "cluster_center_far",
}

/** アイコンを押すたびに切り替わる順番。近さは意味検索の列だけ、中心からの遠さは概念で絞った列だけ */
const kyou_sort_type_cycle: ReadonlyArray<KyouSortType> = [
    KyouSortType.related_time_desc,
    KyouSortType.create_time_desc,
    KyouSortType.update_time_desc,
    KyouSortType.semantic_score,
    KyouSortType.cluster_center_near,
    KyouSortType.cluster_center_far,
]

export function parse_kyou_sort_type(value: unknown): KyouSortType {
    return kyou_sort_type_cycle.find(sort_type => sort_type === value) ?? KyouSortType.related_time_desc
}

/** 検索文で探している条件か。空白だけの検索文は「まだ何も書いていない」で、使っていないのと同じ（Go の HasSemanticText と同じ） */
function has_semantic_text(query: FindKyouQuery): boolean {
    return query.semantic_text !== null && query.semantic_text.trim() !== ''
}

/** その条件で sort_type の順に並べられるか */
function is_sortable_by(query: FindKyouQuery, sort_type: KyouSortType): boolean {
    switch (sort_type) {
        case KyouSortType.semantic_score:
            return has_semantic_text(query)
        case KyouSortType.cluster_center_near:
        case KyouSortType.cluster_center_far:
            return query.semantic_cluster_ids !== null
        default:
            return true
    }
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
 * 並び順と意味検索の絞り方を source から引き継ぐ。どちらもサイドバーに欄が無いので、条件を組み立て直すたびに
 * 引き継がないと、別の欄を変えただけで並び順が戻る。target の semantic_text と semantic_cluster_ids を決めた後に呼ぶこと。
 */
export function inherit_result_options(target: FindKyouQuery, source: FindKyouQuery): void {
    target.sort_type = source.sort_type
    target.semantic_min_score = source.semantic_min_score
    target.semantic_top_k = source.semantic_top_k
    target.semantic_max_per_text = source.semantic_max_per_text
    target.semantic_image_min_score = source.semantic_image_min_score
    clear_result_options_without_semantic_text(target)
}

/** 検索文で探すのをやめた条件から、検索文が無いと使えない指定を外す（使えない並び順は関連日時順に戻す） */
export function clear_result_options_without_semantic_text(query: FindKyouQuery): void {
    if (query.semantic_text === null) {
        query.semantic_min_score = null
        query.semantic_top_k = null
        query.semantic_max_per_text = null
        query.semantic_image_min_score = null
    }
    const is_unusable_sort_type = query.sort_type === KyouSortType.semantic_score
        ? query.semantic_text === null
        : !is_sortable_by(query, query.sort_type)
    if (is_unusable_sort_type) {
        query.sort_type = KyouSortType.related_time_desc
    }
}
