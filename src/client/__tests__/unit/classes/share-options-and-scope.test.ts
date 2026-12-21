import { beforeAll, describe, expect, test } from 'vitest'

import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { ShareKyousInfo } from '@/classes/datas/share-kyous-info'
import { useShareIncludeOptions } from '@/classes/share-include-options'
import { build_share_scope_lines } from '@/classes/share-scope-lines'
import { i18n } from '@/i18n'

const t = i18n.global.t

beforeAll(() => {
    i18n.global.locale = 'ja'
})

function make_query(): FindKyouQuery {
    const query = new FindKyouQuery()
    query.tags = ['no tags', 'TagA']
    query.reps = ['RepA']
    query.words = null
    query.keywords = ''
    query.calendar_start_time = null
    query.calendar_end_time = null
    return query
}

describe('useShareIncludeOptions', () => {
    test('時間のみをオンにすると、ほかの「含める」が外れ、送る値にも入らない', () => {
        const options = useShareIncludeOptions(new ShareKyousInfo())
        options.is_share_with_tags.value = true
        options.is_share_with_texts.value = true
        options.is_share_with_timeiss.value = true
        options.is_share_with_locations.value = true

        options.is_share_time_only.value = true

        const info = new ShareKyousInfo()
        options.apply_include_options_to(info)
        expect(info.is_share_time_only).toBe(true)
        expect([info.is_share_with_tags, info.is_share_with_texts, info.is_share_with_timeiss, info.is_share_with_locations])
            .toEqual([false, false, false, false])
    })

    test('時間のみがオフなら、選んだとおりに送る', () => {
        const options = useShareIncludeOptions(new ShareKyousInfo())
        options.is_share_time_only.value = false
        options.is_share_with_tags.value = true
        options.is_share_with_locations.value = false

        const info = new ShareKyousInfo()
        options.apply_include_options_to(info)
        expect(info.is_share_with_tags).toBe(true)
        expect(info.is_share_with_locations).toBe(false)
    })
})

describe('build_share_scope_lines', () => {
    test('期間なし・タグなしを含む条件では、その3つを知らせる', () => {
        const lines = build_share_scope_lines(make_query(), 'rykv', false)
        expect(lines[0]).toBe(t('SHARE_SCOPE_RECORDS'))
        expect(lines.some((line) => line.includes(t('SHARE_SCOPE_NO_PERIOD')))).toBe(true)
        expect(lines).toContain(t('SHARE_SCOPE_UNTAGGED'))
        expect(lines).toContain(t('SHARE_SCOPE_LATER_RECORDS'))
    })

    test('「タグなし」を外していれば、タグの無い記録の説明は出さない', () => {
        const query = make_query()
        query.tags = ['TagA']
        expect(build_share_scope_lines(query, 'rykv', false)).not.toContain(t('SHARE_SCOPE_UNTAGGED'))
    })

    test('タグの条件を使っていなければ、タグの無い記録も入ると知らせる', () => {
        const query = make_query()
        query.tags = null
        expect(build_share_scope_lines(query, 'rykv', false)).toContain(t('SHARE_SCOPE_UNTAGGED'))
    })

    test('時間のみとタスク画面では、先頭の説明が変わる', () => {
        expect(build_share_scope_lines(make_query(), 'mi', false)[0]).toBe(t('SHARE_SCOPE_TASKS'))
        expect(build_share_scope_lines(make_query(), 'mi', true)[0]).toBe(t('SHARE_SCOPE_TIME_ONLY'))
    })

    test('名前が多いときは5つまで並べ、残りは件数にする', () => {
        const query = make_query()
        query.tags = ['A', 'B', 'C', 'D', 'E', 'F', 'G']
        const line = build_share_scope_lines(query, 'rykv', false).find((value) => value.startsWith(t('TAG_QUERY_TITLE')))
        expect(line).toContain('A, B, C, D, E')
        expect(line).not.toContain('F')
        expect(line).toContain(t('SHARE_SCOPE_MORE', { count: 2 }))
    })
})
