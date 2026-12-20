'use strict'

import { toRaw } from 'vue'
import type { Kyou } from '@/classes/datas/kyou'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'

/** 検索で決まる値。/api/get_kyous の応答から作る（to_sort_values） */
export interface KyouSortValues {
    /** 記録の ID → 検索文との近さ */
    semantic_scores?: Record<string, number>
    /** 記録の ID → 選んだ概念の中心からの遠さ */
    semantic_center_distances?: Record<string, number>
}

/** 応答から、検索で決まる値だけを取り出す（使わない検索では null が返る） */
export function to_sort_values(response: { semantic_scores?: Record<string, number> | null, semantic_center_distances?: Record<string, number> | null }): KyouSortValues {
    return {
        semantic_scores: response.semantic_scores ?? undefined,
        semantic_center_distances: response.semantic_center_distances ?? undefined,
    }
}

type SortKey = { kyou: Kyou, primary: number, related_time: number }

function sort_key_of(kyou: Kyou, sort_type: KyouSortType, values: KyouSortValues): SortKey {
    const related_time = kyou.related_time.getTime()
    switch (sort_type) {
        case KyouSortType.create_time_desc:
            return { kyou, primary: kyou.create_time.getTime(), related_time }
        case KyouSortType.update_time_desc:
            return { kyou, primary: kyou.update_time.getTime(), related_time }
        case KyouSortType.semantic_score:
            return { kyou, primary: values.semantic_scores?.[kyou.id] ?? 0, related_time }
        case KyouSortType.cluster_center_near:
            return { kyou, primary: -(values.semantic_center_distances?.[kyou.id] ?? 0), related_time }
        case KyouSortType.cluster_center_far:
            return { kyou, primary: values.semantic_center_distances?.[kyou.id] ?? 0, related_time }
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
export function compare_kyous(a: Kyou, b: Kyou, sort_type: KyouSortType, values: KyouSortValues = {}): number {
    return compare_sort_keys(sort_key_of(a, sort_type, values), sort_key_of(b, sort_type, values))
}

/** 並べ替えた新しい配列を返す。渡した配列は変えない */
export function to_sorted_kyous(kyous: ReadonlyArray<Kyou>, sort_type: KyouSortType, values: KyouSortValues = {}): Array<Kyou> {
    // 比べるたびに日時を読み直さないよう、値を先に取り出しておく（数十万件で効く）。
    // toRaw は、リアクティブ Proxy 越しに読んで1件ごとに Proxy を作らないため
    return toRaw(kyous)
        .map(kyou => sort_key_of(kyou, sort_type, values))
        .sort(compare_sort_keys)
        .map(key => key.kyou)
}

/**
 * list をその場で並べ替える。
 *
 * **配列ごと差し替えないこと。** 列の配列は focused_kyous_list から参照されていて、記録の引き直し
 * （refresh_kyou_in_list）も飛行中に同じ配列を持っている。差し替えると、戻ってきた新しい内容が古い配列に入って消える。
 */
export function sort_kyous_in_place(list: Array<Kyou>, sort_type: KyouSortType, values: KyouSortValues = {}): void {
    const sorted = to_sorted_kyous(list, sort_type, values)
    list.length = 0
    // push(...数十万件) は引数が多すぎて例外になるので、分けて入れる
    const chunk_size = 10000
    for (let i = 0; i < sorted.length; i += chunk_size) {
        list.push(...sorted.slice(i, i + chunk_size))
    }
}
