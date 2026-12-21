import type { FindKyouQuery } from "@/classes/api/find_query/find-kyou-query";
import type { Kyou } from "@/classes/datas/kyou";
import type DnoteAggregateTarget from "../dnote-aggregate-target";
import format_aggregated_number from "./format-aggregated-number";

export default class AggregateMaxKCNumValue implements DnoteAggregateTarget {
    static from_json(_json: Record<string, unknown>): DnoteAggregateTarget {
        return new AggregateMaxKCNumValue()
    }
    async append_aggregate_element_value(aggregated_value_kc_num_value: unknown, kyou: Kyou, _find_kyou_query: FindKyouQuery): Promise<unknown> {
        // null は「まだ数値記録が1件も無い」。0 とみなすと、0 が最大値として残ってしまう
        const current = aggregated_value_kc_num_value as number | null
        if (!kyou.typed_kc) {
            return current
        }
        const num_value = kyou.typed_kc.num_value.valueOf()
        return current === null || num_value > current ? num_value : current
    }
    async result_to_string(kc_num_value: unknown): Promise<string> {
        return format_aggregated_number((kc_num_value === null ? 0 : kc_num_value) as number)
    }
    to_json(): Record<string, unknown> {
        return {
            type: "AggregateMaxKCNumValue",
        }
    }
}