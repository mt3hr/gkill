import { computed, type ComputedRef } from "vue";
import { i18n } from "@/i18n";
import type DnoteSelectItem from "@/classes/dnote/dnote-select-item";

// 言語の切り替えに合わせて変わるよう computed（gkill-page-list.ts と同じ形）。読み込んだ時点で訳した配列にすると、
// アプリは日本語で起動してから利用者の言語へ切り替えるので、どの言語でも選択肢が日本語のまま出る
const rep_type_menu_items: ComputedRef<Array<DnoteSelectItem>> = computed(() => [
    { label: i18n.global.t("REP_TYPE_KMEMO"), value: "kmemo" },
    { label: i18n.global.t("REP_TYPE_URLOG"), value: "urlog" },
    { label: i18n.global.t("REP_TYPE_NLOG"), value: "nlog" },
    { label: i18n.global.t("REP_TYPE_KC"), value: "kc" },
    { label: i18n.global.t("REP_TYPE_TIMEIS"), value: "timeis" },
    { label: i18n.global.t("REP_TYPE_MI"), value: "mi" },
    { label: i18n.global.t("REP_TYPE_LANTANA"), value: "lantana" },
    { label: i18n.global.t("REP_TYPE_REKYOU"), value: "rekyou" },
    { label: i18n.global.t("REP_TYPE_MIREKYOU"), value: "mirekyou" },
])
export default rep_type_menu_items
