import { computed, type ComputedRef } from "vue";
import { i18n } from "@/i18n";
import type DnoteSelectItem from "@/classes/dnote/dnote-select-item";

// 言語の切り替えに合わせて変わるよう computed（gkill-page-list.ts と同じ形）。読み込んだ時点で訳した配列にすると、
// アプリは日本語で起動してから利用者の言語へ切り替えるので、どの言語でも選択肢が日本語のまま出る
const trend_granularity_menu_items: ComputedRef<Array<DnoteSelectItem>> = computed(() => [
    { label: i18n.global.t("DNOTE_TREND_GRANULARITY_DAY"), value: "day" },
    { label: i18n.global.t("DNOTE_TREND_GRANULARITY_WEEK"), value: "week" },
    { label: i18n.global.t("DNOTE_TREND_GRANULARITY_MONTH"), value: "month" },
])
export default trend_granularity_menu_items
