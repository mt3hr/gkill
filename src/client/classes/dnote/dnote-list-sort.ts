import type AggregatedItem from "./aggregate-grouping-list-result-record"
import type DnoteKeyGetter from "./dnote-key-getter"
import aggregated_value_to_number from "./dnote-trend/aggregated-value-to-number"

// 集計リストの並べ替え。何で並べるか（集計値 / 集計キー）と、どちら向きか（降順 / 昇順）。
// 保存済みの DNOTE_JSON_DATA に欄が無い・未定義の値のときはデフォルト（集計値の降順 = 以前からの並び）を使う。
// 未定義の値で例外を投げると、Dnote 全体が描けなくなる（trend の granularity と同じ考え方）。
export type DnoteListSortTarget = "value" | "key"
export type DnoteListSortOrder = "desc" | "asc"

export const DEFAULT_DNOTE_LIST_SORT_TARGET: DnoteListSortTarget = "value"
export const DEFAULT_DNOTE_LIST_SORT_ORDER: DnoteListSortOrder = "desc"

export function parse_dnote_list_sort_target(value: unknown): DnoteListSortTarget {
    return value === "key" ? "key" : DEFAULT_DNOTE_LIST_SORT_TARGET
}

export function parse_dnote_list_sort_order(value: unknown): DnoteListSortOrder {
    return value === "asc" ? "asc" : DEFAULT_DNOTE_LIST_SORT_ORDER
}

// 集計値の比較。値の型（件数・合計の number / 平均の AverageInfo / 時刻の平均）を数値にそろえ、絶対値で比べる。
// 絶対値なのは、支出（負の金額）の大きい順が「金額の大きい順」になるように（以前からの並び）。
// 以前は number 以外（平均）を引き算して NaN になり、並びが不定だった。
function compare_values(a: AggregatedItem, b: AggregatedItem): number {
    return Math.abs(aggregated_value_to_number(a.value)) - Math.abs(aggregated_value_to_number(b.value))
}

const key_collator = new Intl.Collator(undefined, { numeric: true })

// 集計キーの比較。キーの並べ方を知っている KeyGetter（曜日）はそれに従い、ほかは文字列を数字の大小込みで比べる
// （気分の "10" と "9"、日付の "YYYY/MM/DD"、週の "YYYY/MM/DD〜MM/DD" がそのまま時系列になる）。
function compare_keys(key_getter: DnoteKeyGetter, a: AggregatedItem, b: AggregatedItem): number {
    if (key_getter.key_sort_value && a.match_kyous.length !== 0 && b.match_kyous.length !== 0) {
        const diff = key_getter.key_sort_value(a.title, a.match_kyous[0]) - key_getter.key_sort_value(b.title, b.match_kyous[0])
        if (diff !== 0) {
            return diff
        }
    }
    return key_collator.compare(a.title, b.title)
}

// sort_aggregated_items は集計値を文字列にする前（result_to_string の前）の一覧をその場で並べ替える。
// 同じ集計値どうしはキーの昇順で並べ、読み込みのたびに順番が揺れないようにする。
export function sort_aggregated_items(
    items: Array<AggregatedItem>,
    key_getter: DnoteKeyGetter,
    sort_target: DnoteListSortTarget,
    sort_order: DnoteListSortOrder,
): void {
    const sign = sort_order === "asc" ? 1 : -1
    items.sort((a, b) => {
        const primary = sort_target === "key" ? compare_keys(key_getter, a, b) : compare_values(a, b)
        if (primary !== 0) {
            return sign * primary
        }
        return compare_keys(key_getter, a, b)
    })
}
