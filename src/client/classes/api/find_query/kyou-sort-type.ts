'use strict'

import type { FindKyouQuery } from './find-kyou-query'

/**
 * 検索結果の並び順（FindKyouQuery.sort_type）。Mi 画面の並び（MiSortType）とは別物。
 *
 * サーバ（src/server/gkill/api/find/kyou_sort_type.go）と MCP には古い順もあるが、画面で選べるのはこの4つだけ。
 * 決め方と却下案: documents/adr/0121-kyou-sort-type-in-find-query.md
 */
export enum KyouSortType {
    related_time_desc = "related_time_desc",
    create_time_desc = "create_time_desc",
    update_time_desc = "update_time_desc",
    /** 検索文に近い順。意味検索をしていなければ関連日時順になる */
    semantic_score = "semantic_score",
}

/** アイコンを押すたびに切り替わる順番。近さは意味検索の列だけ */
const kyou_sort_type_cycle: ReadonlyArray<KyouSortType> = [
    KyouSortType.related_time_desc,
    KyouSortType.create_time_desc,
    KyouSortType.update_time_desc,
    KyouSortType.semantic_score,
]

export function parse_kyou_sort_type(value: unknown): KyouSortType {
    return kyou_sort_type_cycle.find(sort_type => sort_type === value) ?? KyouSortType.related_time_desc
}

/** 意味検索をしている条件か。空白だけの検索文は「まだ何も書いていない」で、使っていないのと同じ（Go の HasSemanticFilter と同じ） */
function has_semantic_filter(query: FindKyouQuery): boolean {
    return query.semantic_text !== null && query.semantic_text.trim() !== ''
}

/** 実際に使う並び順（Go の EffectiveSortType と同じ） */
export function effective_kyou_sort_type(query: FindKyouQuery): KyouSortType {
    if (query.sort_type === KyouSortType.semantic_score && !has_semantic_filter(query)) {
        return KyouSortType.related_time_desc
    }
    return query.sort_type
}

/** アイコンを押したときの、次の並び順 */
export function next_kyou_sort_type(query: FindKyouQuery): KyouSortType {
    const current_index = kyou_sort_type_cycle.indexOf(effective_kyou_sort_type(query))
    const next = kyou_sort_type_cycle[(current_index + 1) % kyou_sort_type_cycle.length]
    if (next === KyouSortType.semantic_score && !has_semantic_filter(query)) {
        return KyouSortType.related_time_desc
    }
    return next
}

/**
 * 並び順と意味検索の絞り方を source から引き継ぐ。どちらもサイドバーに欄が無いので、条件を組み立て直すたびに
 * 引き継がないと、別の欄を変えただけで並び順が戻る。target の semantic_text を決めた後に呼ぶこと。
 */
export function inherit_result_options(target: FindKyouQuery, source: FindKyouQuery): void {
    target.sort_type = source.sort_type
    target.semantic_min_score = source.semantic_min_score
    target.semantic_top_k = source.semantic_top_k
    target.semantic_max_per_text = source.semantic_max_per_text
    clear_result_options_without_semantic_text(target)
}

/** 意味検索をやめた条件から、意味検索でしか使えない指定を外す（近さ順は関連日時順に戻す） */
export function clear_result_options_without_semantic_text(query: FindKyouQuery): void {
    if (query.semantic_text !== null) {
        return
    }
    query.semantic_min_score = null
    query.semantic_top_k = null
    query.semantic_max_per_text = null
    query.sort_type = effective_kyou_sort_type(query)
}
