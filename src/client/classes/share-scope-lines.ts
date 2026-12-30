'use strict'

import moment from 'moment'
import { i18n } from '@/i18n'
import { combinator_of, has_combination, list_conditions_with_negation } from '@/classes/api/find_query/find-query-tree'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { describe_names, describe_tag_names } from '@/classes/find-query-summary'

const no_tags_name = 'no tags'

/**
 * 共有リンクを作る前に出す「相手に見えるもの」の行を作る。
 *
 * 共有されるのは今の検索結果ではなく検索条件なので、あとから書いた記録や、
 * タグを付け忘れた記録も相手に見える。作る人が気づきにくいのはこの2つなので、必ず書く。
 */
export function build_share_scope_lines(query: FindKyouQuery, view_type: string, is_share_time_only: boolean): Array<string> {
    const t = i18n.global.t
    const lines = new Array<string>()
    const is_tasks_only = is_share_time_only || view_type === 'mi'

    if (is_share_time_only) {
        lines.push(t('SHARE_SCOPE_TIME_ONLY'))
    } else {
        lines.push(t(is_tasks_only ? 'SHARE_SCOPE_TASKS' : 'SHARE_SCOPE_RECORDS'))
    }

    const conditions = list_conditions_with_negation(query)
    if (has_combination(query)) {
        // 条件ごとの行。入れ子の形までは書かず、いちばん外側の合わせ方だけを書く
        lines.push(`${t('COMBINATION_TITLE')}: ${combinator_of(query) === 'or' ? 'Or' : 'And'}`)
        conditions.forEach(({ condition, is_negated }, i) => {
            const title = t('COMBINATION_CONDITION_TITLE', { number: i + 1 })
            lines.push(`${is_negated ? 'Not ' : ''}${title}: ${build_condition_lines(condition, is_tasks_only).join(' / ')}`)
        })
    } else {
        lines.push(...build_condition_lines(query, is_tasks_only))
    }

    if (conditions.some(({ condition, is_negated }) => is_negated || condition.tags === null || condition.tags.includes(no_tags_name))) {
        lines.push(t('SHARE_SCOPE_UNTAGGED'))
    }
    lines.push(t('SHARE_SCOPE_LATER_RECORDS'))
    return lines
}

/** 条件1つで絞っている内容 */
function build_condition_lines(query: FindKyouQuery, is_tasks_only: boolean): Array<string> {
    const t = i18n.global.t
    const lines = new Array<string>()
    lines.push(`${t('CALENDAR_QUERY_TITLE')}: ${describe_period(query.calendar_start_time, query.calendar_end_time)}`)
    // 画面の条件では、入力した語は keywords にだけ入っている。words が null なら、欄に文字が残っていても使われない
    if (query.words !== null && query.keywords.trim() !== '') {
        lines.push(`${t('WORD_QUERY_TITLE')}: ${query.keywords.trim()}`)
    }
    if (query.mi_board_name !== null && query.for_mi) {
        lines.push(`${t('BOARD_TITLE')}: ${query.mi_board_name}`)
    }
    if (query.reps !== null && !is_tasks_only) {
        lines.push(`${t('REP_QUERY_REPS_TITLE')}: ${describe_names(query.reps)}`)
    }
    if (query.tags !== null) {
        lines.push(`${t('TAG_QUERY_TITLE')}: ${describe_tag_names(query.tags)}`)
    }
    return lines
}

function describe_period(start: Date | null, end: Date | null): string {
    if (!start && !end) {
        return i18n.global.t('SHARE_SCOPE_NO_PERIOD')
    }
    const format = (time: Date | null) => time ? moment(time).format('YYYY-MM-DD HH:mm') : ''
    return `${format(start)} - ${format(end)}`.trim()
}
