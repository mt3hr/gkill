import { computed, type ComputedRef } from "vue";
import { i18n } from "@/i18n";
import type DnoteSelectItem from "@/classes/dnote/dnote-select-item";

// 言語の切り替えに合わせて変わるよう computed（gkill-page-list.ts と同じ形）。読み込んだ時点で訳した配列にすると、
// アプリは日本語で起動してから利用者の言語へ切り替えるので、どの言語でも選択肢が日本語のまま出る
const kyou_getter_menu_items: ComputedRef<Array<DnoteSelectItem>> = computed(() => [
    { label: i18n.global.t("DNOTE_TITLE_GETTER"), value: "TitleGetter" },
    { label: i18n.global.t("DNOTE_TAG_GETTER"), value: "TagGetter" },
    { label: i18n.global.t("DNOTE_LANTANA_MOOD_GETTER"), value: "LantanaMoodGetter" },
    { label: i18n.global.t("DNOTE_NLOG_SHOP_NAME_GETTER"), value: "NlogShopNameGetter" },
    { label: i18n.global.t("DNOTE_DATA_TYPE_GETTER"), value: "DataTypeGetter" },
    { label: i18n.global.t("DNOTE_RELATED_MONTH_GETTER"), value: "RelatedMonthGetter" },
    { label: i18n.global.t("DNOTE_RELATED_WEEK_DAY_GETTER"), value: "RelatedWeekDayGetter" },
    { label: i18n.global.t("DNOTE_RELATED_WEEK_GETTER"), value: "RelatedWeekGetter" },
    { label: i18n.global.t("DNOTE_RELATED_DATE_GETTER"), value: "RelatedDateGetter" },
])
export default kyou_getter_menu_items