'use strict'

// 地図の位置情報を検索条件で絞るための、画面側の関数。絞る処理はサーバ（api/find_filter_position.go）にある。
// 仕様と却下案: documents/adr/0436-narrow-map-positions-by-find-query.md

import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { has_combination, list_conditions } from '@/classes/api/find_query/find-query-tree'
import type { GPSLog } from '@/classes/datas/gps-log'
import { GPSLogRange } from '@/classes/datas/gps-log-range'

/** get_gps_log に渡す検索条件 */
export interface GPSLogCondition {
    /** 検索したときの条件のまま。**期間を書き換えない**（何日も続く打刻の途中の日が0点になる） */
    find_query: FindKyouQuery | null
    /** 条件の期間を見ないか。期間の外の日を選んだとき（期間まで見ると必ず0点になる） */
    ignores_calendar: boolean
    /** 打刻（状況）の条件があるか。あると、位置情報が1点も合わない月が多い */
    has_timeis: boolean
    /** 位置情報に関係する条件が同じなら、同じ値。これが変わったときだけ取り直す */
    key: string
}

// 位置情報の絞り込みに関係しない項目
const IGNORED_KEYS = new Set([
    'query_id', 'update_cache', 'sort_type', 'is_sort_type_selected', 'mi_sort_type',
    'devices_in_sidebar', 'rep_types_in_sidebar', 'is_enable_map_circle_in_sidebar', 'is_focus_kyou_in_list_view',
])

function has_timeis_condition(query: FindKyouQuery): boolean {
    return query.timeis_words !== null || query.timeis_not_words !== null
}

function condition_key(query: FindKyouQuery): string {
    if (has_combination(query)) {
        // Not の中では、タグや記録保管場所が同じかどうかでも結果が変わるので、全部を比べる
        return JSON.stringify(query, (key, value) => IGNORED_KEYS.has(key) ? undefined : value)
    }
    // タグや語は位置情報を絞らない。含めると、新しいタグを作って列の条件に足されただけで全部の月を取り直す
    return JSON.stringify([
        query.calendar_start_time, query.calendar_end_time,
        query.period_of_time_start_time_second, query.period_of_time_end_time_second, query.period_of_time_week_of_days,
        query.map_latitude, query.map_longitude, query.map_radius,
        has_timeis_condition(query) ? [
            query.timeis_keywords, query.timeis_words, query.timeis_not_words, query.timeis_words_and,
            query.timeis_tags, query.timeis_tags_and, query.hide_tags,
        ] : null,
    ])
}

/**
 * 選んだ日の位置が、条件の期間だけを理由に、1点も合わないと決まるか。
 *
 * 期間の端と比べるだけでは足りない。「1月 または 3月」の2月や、Not で除いた月も、期間の外になる。
 * 合う＝1、決められない＝0、合わない＝-1 で計算する（api/find_filter_position.go と同じ3通りの判定）。
 * 見落として期間を見ると必ず0点になるが、期間を見ない指定にしたときは、ほかの条件をサーバが見るので、余分な点は出ない。
 */
function is_out_of_calendar(query: FindKyouQuery, day: { start: Date, end: Date }): boolean {
    const match_own = (condition: FindKyouQuery, is_negated: boolean): number => {
        const start = condition.calendar_start_time
        const end = condition.calendar_end_time
        if (start !== null && day.end < start || end !== null && day.start > end) {
            return -1
        }
        if (start !== null && day.start < start || end !== null && day.end > end) {
            return 0
        }
        if (!is_negated) {
            return 1
        }
        // 期間のほかにも位置を絞る Not（2月の夜を除く、など）は、その日の位置を全部は除かない
        const has_other_condition = has_timeis_condition(condition)
            || condition.period_of_time_start_time_second !== null || condition.period_of_time_end_time_second !== null
            || condition.period_of_time_week_of_days !== null
            || condition.map_latitude !== null && condition.map_longitude !== null && condition.map_radius !== null
        const is_narrowing_calendar = start !== null || end !== null || has_combination(condition)
        return has_other_condition || !is_narrowing_calendar ? 0 : 1
    }
    const match = (condition: FindKyouQuery, is_negated: boolean): number => {
        const match_child = (child: FindKyouQuery): number => {
            const matched = match(child, is_negated || child.not)
            return child.not ? -matched : matched
        }
        const result = Math.min(match_own(condition, is_negated), ...(condition.and ?? []).map(match_child))
        return condition.or ? Math.min(result, Math.max(...condition.or.map(match_child))) : result
    }
    return match(query, false) === -1
}

/**
 * picked_day は、地図で選んだ日（選んでいなければ null）。
 * searched_count は、列を検索した回数。状況の条件では、条件が同じでも、打刻を直せば合う位置が変わるので、検索するたびに取り直す
 */
export function build_gps_log_condition(
    find_query: FindKyouQuery | null,
    picked_day: { start: Date, end: Date } | null,
    is_for_export: boolean,
    searched_count = 0,
): GPSLogCondition {
    if (!find_query) {
        return { find_query: null, ignores_calendar: false, has_timeis: false, key: '' }
    }
    const ignores_calendar = picked_day !== null && is_out_of_calendar(find_query, picked_day)
    const has_timeis = list_conditions(find_query).some(has_timeis_condition)
    return {
        find_query,
        ignores_calendar,
        has_timeis,
        // 出力した HTML では、条件が同じでも、列ごとに埋め込んだ範囲が違うことがある
        key: [condition_key(find_query), ignores_calendar, is_for_export ? find_query.query_id : '', has_timeis ? searched_count : ''].join('|'),
    }
}

/**
 * 点を、続けて条件に合った範囲ごとに分ける。points も ranges も古い順。ranges が null なら1つにまとめる。
 * 点を間引いた後は、点の無い範囲もある（その分は返さない）。
 */
export function split_by_ranges(points: Array<GPSLog>, ranges: Array<GPSLogRange> | null): Array<Array<GPSLog>> {
    if (ranges === null) {
        return points.length === 0 ? [] : [points]
    }
    const groups = new Array<Array<GPSLog>>()
    let index = 0
    let group: Array<GPSLog> | null = null
    for (let i = 0; i < points.length; i++) {
        const time = points[i].related_time.getTime()
        while (index < ranges.length && ranges[index].end_time.getTime() < time) {
            index++
            group = null
        }
        if (index >= ranges.length) {
            break
        }
        if (time < ranges[index].start_time.getTime()) {
            continue
        }
        if (!group) {
            group = new Array<GPSLog>()
            groups.push(group)
        }
        group.push(points[i])
    }
    return groups
}

// 点がこれ以上空いたら、間で条件から外れたかが分からないので、範囲を分ける（api/find_filter_position.go の positionGapToSplit と同じ）
const GAP_TO_SPLIT_MS = 30 * 60 * 1000

/**
 * ranges の中にあって is_matched にも合う点だけを残し、除いた所で範囲を切り直す。点は古い順にして返す。
 * is_matched が null なら ranges だけで選ぶ。splits_by_gap は、点が長く空いた所でも切るか。
 */
export function narrow_gps_logs_by_ranges(
    gps_logs: ReadonlyArray<GPSLog>,
    ranges: Array<GPSLogRange>,
    is_matched: ((time: Date) => boolean) | null,
    splits_by_gap: boolean,
): { gps_logs: Array<GPSLog>, matched_ranges: Array<GPSLogRange> } {
    const sorted = [...gps_logs].sort((a, b) => a.related_time.getTime() - b.related_time.getTime())
    const kept = new Array<GPSLog>()
    const matched_ranges = new Array<GPSLogRange>()
    for (const group of split_by_ranges(sorted, ranges)) {
        let current: GPSLogRange | null = null
        for (const gps_log of group) {
            const time = gps_log.related_time
            if (is_matched && !is_matched(time)) {
                current = null
                continue
            }
            if (!current || is_matched && splits_by_gap && time.getTime() - current.end_time.getTime() >= GAP_TO_SPLIT_MS) {
                current = new GPSLogRange()
                current.start_time = time
                matched_ranges.push(current)
            }
            current.end_time = time
            kept.push(gps_log)
        }
    }
    return { gps_logs: kept, matched_ranges }
}

/**
 * 時刻にいちばん近い点。時刻を含む範囲があれば、その範囲の中の点から選ぶ
 * （別の日の点のほうが近いことがある）。範囲の中に点が無ければ、全部の点から選ぶ。
 */
export function nearest_gps_log(points: Array<GPSLog>, ranges: Array<GPSLogRange> | null, time: number): GPSLog | null {
    const range = ranges?.find(r => r.start_time.getTime() <= time && time <= r.end_time.getTime()) ?? null
    const nearest_in = (from: number, to: number): GPSLog | null => {
        let nearest: GPSLog | null = null
        let nearest_gap = Infinity
        for (let i = 0; i < points.length; i++) {
            const at = points[i].related_time.getTime()
            const gap = Math.abs(at - time)
            if (from <= at && at <= to && gap < nearest_gap) {
                nearest = points[i]
                nearest_gap = gap
            }
        }
        return nearest
    }
    return (range && nearest_in(range.start_time.getTime(), range.end_time.getTime())) ?? nearest_in(-Infinity, Infinity)
}
