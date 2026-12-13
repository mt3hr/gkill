import { i18n } from "@/i18n";

// 集計リストの並び順（dnote-list-sort.ts の DnoteListSortOrder）
export default [
    { label: i18n.global.t("DNOTE_LIST_SORT_ORDER_DESC"), value: "desc" },
    { label: i18n.global.t("DNOTE_LIST_SORT_ORDER_ASC"), value: "asc" },
]
