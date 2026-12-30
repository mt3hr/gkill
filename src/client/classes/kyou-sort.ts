'use strict'

import { toRaw } from 'vue'
import type { Kyou } from '@/classes/datas/kyou'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'

/** 記録の ID → 近さ。/api/get_kyous の応答の semantic_scores */
export type SemanticScores = Record<string, number>

/**
 * 近さの無い記録の、近い順での値。近さは -1〜1 なので、必ず後ろになる。
 * 条件を組み合わせると、近さではない条件だけに合った記録が混ざる（Go の noSemanticScore と同じ値）
 */
const NO_SEMANTIC_SCORE = -2

type SortKey = { kyou: Kyou, primary: number, related_time: number }

function sort_key_of(kyou: Kyou, sort_type: KyouSortType, scores: SemanticScores): SortKey {
    const related_time = kyou.related_time.getTime()
    switch (sort_type) {
        case KyouSortType.create_time_desc:
            return { kyou, primary: kyou.create_time.getTime(), related_time }
        case KyouSortType.update_time_desc:
            return { kyou, primary: kyou.update_time.getTime(), related_time }
        case KyouSortType.semantic_score:
            return { kyou, primary: scores[kyou.id] ?? NO_SEMANTIC_SCORE, related_time }
        default: {
            // 関連日時順だけは、サーバが秒で比べる（find_filter.go の sortResultKyous）。
            // ミリ秒のまま比べると、同じ秒の記録の並びが検索し直したときと変わる
            const related_time_second = Math.floor(related_time / 1000)
            return { kyou, primary: related_time_second, related_time: related_time_second }
        }
    }
}

function compare_text(a: string, b: string): number {
    // Go の strings.Compare と同じ、コード単位の比較（localeCompare は使わない）
    return a === b ? 0 : (a < b ? -1 : 1)
}

function compare_sort_keys(a: SortKey, b: SortKey): number {
    return b.primary - a.primary
        || b.related_time - a.related_time
        || compare_text(a.kyou.id, b.kyou.id)
        || compare_text(a.kyou.data_type, b.kyou.data_type)
}

/**
 * sort_type の順に比べる。負なら a が先。同じ値どうしは、関連日時の新しい順 → ID → 種類。
 *
 * Mirrors: CompareKyouSortKeys（src/server/gkill/api/kyou_sort.go）。両方が api/testdata/kyou_sort.json の同じ表で検査される。
 */
export function compare_kyous(a: Kyou, b: Kyou, sort_type: KyouSortType, scores: SemanticScores = {}): number {
    return compare_sort_keys(sort_key_of(a, sort_type, scores), sort_key_of(b, sort_type, scores))
}

/** 並べ替えた新しい配列を返す。渡した配列は変えない */
export function to_sorted_kyous(kyous: ReadonlyArray<Kyou>, sort_type: KyouSortType, scores: SemanticScores = {}): Array<Kyou> {
    // 比べるたびに日時を読み直さないよう、値を先に取り出しておく（数十万件になると差が出る）。
    // toRaw は、リアクティブ Proxy 越しに読んで1件ごとに Proxy を作らないため
    return toRaw(kyous)
        .map(kyou => sort_key_of(kyou, sort_type, scores))
        .sort(compare_sort_keys)
        .map(key => key.kyou)
}

/**
 * list をその場で並べ替える。
 *
 * **配列ごと差し替えないこと。** 列の配列は focused_kyous_list から参照されていて、記録の引き直し
 * （refresh_kyou_in_list）も通信中に同じ配列を持っている。差し替えると、戻ってきた新しい内容が古い配列に入って消える。
 */
export function sort_kyous_in_place(list: Array<Kyou>, sort_type: KyouSortType, scores: SemanticScores = {}): void {
    const sorted = to_sorted_kyous(list, sort_type, scores)
    list.length = 0
    // push(...数十万件) は引数が多すぎて例外になるので、分けて入れる
    const chunk_size = 10000
    for (let i = 0; i < sorted.length; i += chunk_size) {
        list.push(...sorted.slice(i, i + chunk_size))
    }
}
