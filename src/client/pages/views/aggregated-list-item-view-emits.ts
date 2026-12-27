import type AggregatedItem from "../../classes/dnote/aggregate-grouping-list-result-record";

export default interface AggregatedListItemViewEmits {
    (e: 'requested_open_kyou_list', aggregated_item: AggregatedItem): void
}