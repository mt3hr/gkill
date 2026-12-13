import type DnoteAggregateTarget from "../../classes/dnote/dnote-aggregate-target"
import AggregateCountKyou from "../../classes/dnote/dnote-aggregate-target/aggregate-count-kyou"
import type DnoteKeyGetter from "../../classes/dnote/dnote-key-getter"
import TitleGetter from "../../classes/dnote/dnote-key-getter/title-getter"
import type DnotePredicate from "../../classes/dnote/dnote-predicate"
import AndPredicate from "../../classes/dnote/dnote-predicate/and-predicate"
import { DEFAULT_DNOTE_LIST_SORT_ORDER, DEFAULT_DNOTE_LIST_SORT_TARGET, type DnoteListSortOrder, type DnoteListSortTarget } from "../../classes/dnote/dnote-list-sort"

export default class DnoteListQuery {
    id: string = ""
    title: string = ""
    prefix: string = ""
    suffix: string = ""
    predicate: DnotePredicate = new AndPredicate([])
    key_getter: DnoteKeyGetter = new TitleGetter()
    aggregate_target: DnoteAggregateTarget = new AggregateCountKyou()
    sort_target: DnoteListSortTarget = DEFAULT_DNOTE_LIST_SORT_TARGET
    sort_order: DnoteListSortOrder = DEFAULT_DNOTE_LIST_SORT_ORDER
}