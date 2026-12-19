import { computed, type ComputedRef } from "vue";
import { i18n } from "@/i18n";
import type DnoteSelectItem from "@/classes/dnote/dnote-select-item";

// 言語の切り替えに合わせて変わるよう computed（gkill-page-list.ts と同じ形）。読み込んだ時点で訳した配列にすると、
// アプリは日本語で起動してから利用者の言語へ切り替えるので、どの言語でも選択肢が日本語のまま出る
const aggregate_target_menu_items: ComputedRef<Array<DnoteSelectItem>> = computed(() => [
    { label: i18n.global.t("DNOTE_COUNT_KYOU"), value: "AggregateCountKyou" },
    { label: i18n.global.t("DNOTE_SUM_TIMEIS_TIME"), value: "AggregateSumTimeIsTime" },
    { label: i18n.global.t("DNOTE_AVERAGE_TIMEIS_TIME"), value: "AggregateAverageTimeIsTime" },
    { label: i18n.global.t("DNOTE_AVERAGE_TIMEIS_START_TIME"), value: "AggregateAverageTimeIsStartTime" },
    { label: i18n.global.t("DNOTE_AVERAGE_TIMEIS_END_TIME"), value: "AggregateAverageTimeIsEndTime" },
    { label: i18n.global.t("DNOTE_SUM_NLOG_AMOUNT"), value: "AggregateSumNlogAmount" },
    { label: i18n.global.t("DNOTE_AVERAGE_NLOG_AMOUNT"), value: "AggregateAverageNlogAmount" },
    { label: i18n.global.t("DNOTE_SUM_LANTANA_MOOD"), value: "AggregateSumLantanaMood" },
    { label: i18n.global.t("DNOTE_AVERAGE_LANTANA_MOOD"), value: "AggregateAverageLantanaMood" },
    { label: i18n.global.t("DNOTE_AVERAGE_GIT_COMMIT_LOG_CODE_COUNT"), value: "AggregateAverageGitCommitLogCodeCount" },
    { label: i18n.global.t("DNOTE_AVERAGE_GIT_COMMIT_LOG_ADDITION_CODE_COUNT"), value: "AggregateAverageGitCommitLogAdditionCodeCount" },
    { label: i18n.global.t("DNOTE_AVERAGE_GIT_COMMIT_LOG_DELETION_CODE_COUNT"), value: "AggregateAverageGitCommitLogDeletionCodeCount" },
    { label: i18n.global.t("DNOTE_SUM_GIT_COMMIT_LOG_CODE_COUNT"), value: "AggregateSumGitCommitLogCodeCount" },
    { label: i18n.global.t("DNOTE_SUM_GIT_COMMIT_LOG_CODE_ADDITION_COUNT"), value: "AggregateSumGitCommitLogAdditionCodeCount" },
    { label: i18n.global.t("DNOTE_SUM_GIT_COMMIT_LOG_CODE_DELETION_COUNT"), value: "AggregateSumGitCommitLogDeletionCodeCount" },
    { label: i18n.global.t("DNOTE_AVERATE_AVERAGE_KC_NUM_VALUE"), value: "AggregateAverageKCNumValue" },
    { label: i18n.global.t("DNOTE_AVERATE_MAX_KC_NUM_VALUE"), value: "AggregateMaxKCNumValue" },
    { label: i18n.global.t("DNOTE_AVERATE_MIN_KC_NUM_VALUE"), value: "AggregateMinKCNumValue" },
    { label: i18n.global.t("DNOTE_AVERATE_SUM_KC_NUM_VALUE"), value: "AggregateSumKCNumValue" },
])
export default aggregate_target_menu_items