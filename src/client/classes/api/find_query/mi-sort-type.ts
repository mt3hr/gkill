'use strict'

export enum MiSortType {

    create_time = "create_time",

    estimate_start_time = "estimate_start_time",

    estimate_end_time = "estimate_end_time",

    limit_time = "limit_time",

}

/** 並び順の欄を触っていないときの値 */
export const default_mi_sort_type = MiSortType.estimate_start_time
