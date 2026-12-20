export enum RelatedTimeMatchType {
    near_related_time = "near_related_time",
    near_related_time_before = "near_related_time_before",
    near_related_time_after = "near_related_time_after",
    // 対象の記録にいちばん似た記録。時刻では絞らない
    similar_to_target = "similar_to_target",
}