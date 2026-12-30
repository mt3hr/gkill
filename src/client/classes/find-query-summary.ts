'use strict'

import moment from 'moment'
import { i18n } from '@/i18n'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'

/** 名前を並べる上限。タグは全部にチェックが入っているのがふつうなので、全部並べると画面が埋まる */
const max_listed_names = 5

const no_tags_name = 'no tags'

export function describe_names(names: ReadonlyArray<string>): string {
    if (names.length === 0) {
        return '-'
    }
    const listed = names.slice(0, max_listed_names).join(', ')
    const rest = names.length - max_listed_names
    return rest > 0 ? `${listed} ${i18n.global.t('SHARE_SCOPE_MORE', { count: rest })}` : listed
}

export function describe_tag_names(tags: ReadonlyArray<string>): string {
    return describe_names(tags.map(tag => tag === no_tags_name ? i18n.global.t('NO_TAGS_NAME') : tag))
}

/** 今年の日付なら年を省く。サイドバーの1行に、期間がなるべく収まるように */
function describe_period(start: Date | null, end: Date | null): string {
    const times = [start, end].filter(time => time !== null)
    const format = times.every(time => moment(time).year() === moment().year()) ? 'MM-DD' : 'YYYY-MM-DD'
    return `${start ? moment(start).format(format) : ''} - ${end ? moment(end).format(format) : ''}`.trim()
}

function has_same_names(a: ReadonlyArray<string>, b: ReadonlyArray<string> | null): boolean {
    const names = new Set(a)
    return b !== null && names.size === new Set(b).size && b.every(name => names.has(name))
}

/**
 * 条件1つの中身を1行で表す。組み合わせた条件の一覧に出す。
 * default_query（サイドバーのデフォルトの条件）と同じタグ・記録保管場所は、選んだものではないので書かない
 */
export function describe_condition(query: FindKyouQuery, default_query: FindKyouQuery): string {
    const t = i18n.global.t
    const parts = new Array<string>()
    if (query.similar_kyou_id !== null) {
        parts.push(`${t('SIMILAR_QUERY_TITLE')}: ${query.similar_kyou_id}`)
    } else if (query.semantic_text !== null) {
        parts.push(`${t('SEMANTIC_QUERY_TITLE')}: ${query.semantic_text.trim()}`)
    } else if (query.words !== null && query.keywords.trim() !== '') {
        parts.push(query.keywords.trim())
    }
    if (query.tags !== null && !has_same_names(query.tags, default_query.tags)) {
        parts.push(`${t('TAG_QUERY_TITLE')}: ${describe_tag_names(query.tags)}`)
    }
    if (query.timeis_words !== null) {
        parts.push(`${t('PLAYING_TIMEIS_QUERY_TITLE')}: ${query.timeis_keywords.trim() || '-'}`)
    }
    if (query.calendar_start_time !== null || query.calendar_end_time !== null) {
        parts.push(describe_period(query.calendar_start_time, query.calendar_end_time))
    }
    if (query.period_of_time_start_time_second !== null || query.period_of_time_end_time_second !== null || query.period_of_time_week_of_days !== null) {
        parts.push(t('PERIOD_OF_TIME_QUERY_TITLE'))
    }
    if (query.map_latitude !== null && query.map_longitude !== null && query.map_radius !== null) {
        parts.push(t('MAP_QUERY_TITLE'))
    }
    if (query.reps !== null && !has_same_names(query.reps, default_query.reps)) {
        parts.push(`${t('REP_QUERY_TITLE')}: ${describe_names(query.reps)}`)
    }
    return parts.length === 0 ? t('COMBINATION_NO_FILTER_TITLE') : parts.join(' / ')
}
