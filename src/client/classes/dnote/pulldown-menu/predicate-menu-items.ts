import { computed, type ComputedRef } from "vue";
import { i18n } from "@/i18n";
import type DnoteSelectItem from "@/classes/dnote/dnote-select-item";

// 言語の切り替えに合わせて変わるよう computed（gkill-page-list.ts と同じ形）。読み込んだ時点で訳した配列にすると、
// アプリは日本語で起動してから利用者の言語へ切り替えるので、どの言語でも選択肢が日本語のまま出る
const predicate_menu_items: ComputedRef<Array<DnoteSelectItem>> = computed(() => [
    { label: i18n.global.t("DNOTE_DATA_TYPE_PREFIX_PREDICATE"), value: "DataTypePrefixPredicate" },
    { label: i18n.global.t("DNOTE_TAG_EQUAL_PREDICATE"), value: "TagEqualPredicate" },
    { label: i18n.global.t("DNOTE_KMEMO_CONTENT_CONTAINS_PREDICATE"), value: "KmemoContentContainsPredicate" },
    { label: i18n.global.t("DNOTE_KMEMO_CONTENT_EQUAL_PREDICATE"), value: "KmemoContentEqualPredicate" },
    { label: i18n.global.t("DNOTE_TEXT_CONTENT_CONTAINS_PREDICATE"), value: "KmemoContentContainsPredicate" },
    { label: i18n.global.t("DNOTE_TEXT_CONTENT_EQUAL_PREDICATE"), value: "KmemoContentEqualPredicate" },
    { label: i18n.global.t("DNOTE_TIMEIS_TITLE_CONTAINS_PREDICATE"), value: "TimeIsTitleContainsPredicate" },
    { label: i18n.global.t("DNOTE_TIMEIS_TITLE_EQUAL_PREDICATE"), value: "TimeIsTitleEqualPredicate" },
    { label: i18n.global.t("DNOTE_KC_TITLE_CONTAINS_PREDICATE"), value: "KCTitleContainsPredicate" },
    { label: i18n.global.t("DNOTE_KC_TITLE_EQUAL_PREDICATE"), value: "KCTitleEqualPredicate" },
    { label: i18n.global.t("DNOTE_MI_TITLE_CONTAINS_PREDICATE"), value: "MiTitleContainsPredicate" },
    { label: i18n.global.t("DNOTE_MI_TITLE_EQUAL_PREDICATE"), value: "MiTitleEqualPredicate" },
    { label: i18n.global.t("DNOTE_NLOG_TITLE_CONTAINS_PREDICATE"), value: "NlogTitleContainsPredicate" },
    { label: i18n.global.t("DNOTE_NLOG_TITLE_EQUAL_PREDICATE"), value: "NlogTitleEqualPredicate" },
    { label: i18n.global.t("DNOTE_NLOG_AMOUNT_GREATER_THAN_PREDICATE"), value: "NlogAmountGreaterThanPredicate" },
    { label: i18n.global.t("DNOTE_NLOG_AMOUNT_LESS_THAN_PREDICATE"), value: "NlogAmountLessThanPredicate" },
    { label: i18n.global.t("DNOTE_NLOG_SHOP_CONTAINS_PREDICATE"), value: "NlogShopContainsPredicate" },
    { label: i18n.global.t("DNOTE_NLOG_SHOP_EQUAL_PREDICATE"), value: "NlogShopEqualPredicate" },
    { label: i18n.global.t("DNOTE_LANTANA_MOOD_GREATER_THAN_PREDICATE"), value: "LantanaMoodGreaterThanPredicate" },
    { label: i18n.global.t("DNOTE_LANTANA_MOOD_LESS_THAN_PREDICATE"), value: "LantanaMoodLessThanPredicate" },
    { label: i18n.global.t("DNOTE_LANTANA_MOOD_EQUAL_PREDICATE"), value: "LantanaMoodEqualPredicate" },
    { label: i18n.global.t("DNOTE_RELATED_TIME_WEEK_PREDICATE"), value: "RelatedTimeWeekPredicate" },
    { label: i18n.global.t("DNOTE_GIT_COMMIT_LOG_CODE_GREATER_THAN_PREDICATE"), value: "GitCommitLogCodeGreaterThanPredicate" },
    { label: i18n.global.t("DNOTE_GIT_COMMIT_LOG_CODE_LESS_THAN_PREDICATE"), value: "GitCommitLogCodeLessThanPredicate" },
    { label: i18n.global.t("DNOTE_GIT_COMMIT_LOG_ADDITION_CODE_GREATER_THAN_PREDICATE"), value: "GitCommitLogCodeAdditionGreaterThanPredicate" },
    { label: i18n.global.t("DNOTE_GIT_COMMIT_LOG_ADDITION_CODE_LESS_THAN_PREDICATE"), value: "GitCommitLogCodeAdditionLessThanPredicate" },
    { label: i18n.global.t("DNOTE_GIT_COMMIT_LOG_DELETION_CODE_GREATER_THAN_PREDICATE"), value: "GitCommitLogCodeDeletionGreaterThanPredicate" },
    { label: i18n.global.t("DNOTE_GIT_COMMIT_LOG_DELETION_CODE_LESS_THAN_PREDICATE"), value: "GitCommitLogCodeDeletionLessThanPredicate" },
    { label: i18n.global.t("DNOTE_EQUAL_TITLE_TARGET_KYOU_PREDICATE"), value: "EqualTitleTargetKyouPredicate" },
    { label: i18n.global.t("DNOTE_EQUAL_TAGS_AND_TARGET_KYOU_PREDICATE"), value: "EqualTagsAndTargetKyouPredicate" },
    { label: i18n.global.t("DNOTE_EQUAL_TAGS_OR_TARGET_KYOU_PREDICATE"), value: "EqualTagsOrTargetKyouPredicate" },
    { label: i18n.global.t("DNOTE_EQUAL_DATA_TYPE_TARGET_KYOU_PREDICATE"), value: "EqualDataTypeTargetKyouPredicate" },
    { label: i18n.global.t("DNOTE_EQUAL_ID_TARGET_KYOU_PREDICATE"), value: "EqualIdTargetKyouPredicate" },
])
export default predicate_menu_items