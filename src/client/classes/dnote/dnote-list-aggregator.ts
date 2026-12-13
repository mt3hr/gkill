import type { FindKyouQuery } from "../api/find_query/find-kyou-query";
import type { Kyou } from "../datas/kyou";
import type AggregatedItem from "./aggregate-grouping-list-result-record";
import type DnoteAggregateTarget from "./dnote-aggregate-target";
import type DnoteKeyGetter from "./dnote-key-getter";
import type DnotePredicate from "./dnote-predicate";
import { DEFAULT_DNOTE_LIST_SORT_ORDER, DEFAULT_DNOTE_LIST_SORT_TARGET, sort_aggregated_items, type DnoteListSortOrder, type DnoteListSortTarget } from "./dnote-list-sort";
import load_kyous from "./kyou-loader";

export class DnoteListAggregator {
    private dnote_key_getter: DnoteKeyGetter
    private dnote_predicate: DnotePredicate
    private dnote_aggregate_target: DnoteAggregateTarget
    private sort_target: DnoteListSortTarget
    private sort_order: DnoteListSortOrder

    constructor(
        dnote_predicate: DnotePredicate,
        dnote_key_getter: DnoteKeyGetter,
        dnote_aggregate_target: DnoteAggregateTarget,
        sort_target: DnoteListSortTarget = DEFAULT_DNOTE_LIST_SORT_TARGET,
        sort_order: DnoteListSortOrder = DEFAULT_DNOTE_LIST_SORT_ORDER,
    ) {
        this.dnote_predicate = dnote_predicate
        this.dnote_key_getter = dnote_key_getter
        this.dnote_aggregate_target = dnote_aggregate_target
        this.sort_target = sort_target
        this.sort_order = sort_order
    }

    public async aggregate_grouping_list(abort_controller: AbortController, kyous: Array<Kyou>, find_kyou_query: FindKyouQuery, kyou_is_loaded: boolean): Promise<Array<AggregatedItem>> {
        // 渡されたデータの全項目を取得
        const get_latest_data = false
        const cloned_kyous = await load_kyous(abort_controller, kyous, get_latest_data, !kyou_is_loaded)

        // predicateにマッチしたKyouを抽出
        const match_kyous = new Array<Kyou>()
        for (let i = 0; i < cloned_kyous.length; i++) {
            if (await this.dnote_predicate.is_match(cloned_kyous[i], null)) {
                match_kyous.push(cloned_kyous[i])
            }
        }

        // 出力は「キーの初出順に並べたあとソートし直す」ので配列のまま持つが、
        // 既出キーの引き当ては Map で行う。以前は Kyou × キーごとに
        // aggregated_result_list.find() を回していて O(件数 × キー数 × 既出キー数) だった
        // (フォーカス列が数万件になるDnoteでは、ここだけで数十秒になる)。
        const aggregated_result_list = new Array<AggregatedItem>()
        const aggregated_result_by_title = new Map<string, AggregatedItem>()
        for (let i = 0; i < match_kyous.length; i++) {
            const kyou = match_kyous[i]
            const keys = this.dnote_key_getter.get_keys(kyou)
            for (let j = 0; j < keys.length; j++) {
                const key = keys[j]
                // すでに同じキーの集計結果がある場合は、値を追加する
                const existing_result = aggregated_result_by_title.get(key)
                if (existing_result) {
                    existing_result.value = await this.dnote_aggregate_target.append_aggregate_element_value(existing_result.value, kyou, find_kyou_query)
                    existing_result.match_kyous.push(kyou.clone())
                } else {
                    // 新しいキーの場合は、新しい集計結果を作成する
                    const aggregated_value = await this.dnote_aggregate_target.append_aggregate_element_value(null, kyou, find_kyou_query)
                    const aggregated_result: AggregatedItem = { title: key, value: aggregated_value, match_kyous: [kyou.clone()] }
                    aggregated_result_list.push(aggregated_result)
                    aggregated_result_by_title.set(key, aggregated_result)
                }
            }
        }
        // 並べ替えは集計値を文字列にする前に行う（文字列にした後では平均も時間も比べられない）
        sort_aggregated_items(aggregated_result_list, this.dnote_key_getter, this.sort_target, this.sort_order)
        for (let i = 0; i < aggregated_result_list.length; i++) {
            aggregated_result_list[i].value = await this.dnote_aggregate_target.result_to_string(aggregated_result_list[i].value)
        }
        return aggregated_result_list
    }
}