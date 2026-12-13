import { i18n } from "@/i18n";

// 集計リストの並べ替えの基準（dnote-list-sort.ts の DnoteListSortTarget）
export default [
    { label: i18n.global.t("DNOTE_LIST_SORT_TARGET_VALUE"), value: "value" },
    { label: i18n.global.t("DNOTE_LIST_KEY"), value: "key" },
]
