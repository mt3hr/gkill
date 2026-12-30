/**
 * 組み合わせた検索条件（FindKyouQuery の and / or）の純関数のテスト。
 *
 * グループの tags / reps が [] のままだと、エラーも出ずに0件の列になる（[] は「0件」、null が「絞らない」）。
 */
import { describe, expect, test } from 'vitest'

import '@/classes/api/gkill-api'

import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { effective_kyou_sort_type, KyouSortType, normalize_result_options } from '@/classes/api/find_query/kyou-sort-type'
import {
    add_condition, add_group, can_add_conditions, can_add_group, can_move_out, can_wrap_condition, choose_selected_id, duplicate, find_condition,
    has_combination, list_conditions, list_tree_rows, MAX_COMBINATION_CONDITIONS, move_out_of_group, overall_calendar_range, remove_from_tree,
    can_remove, list_conditions_for_new_tags, list_conditions_with_negation, replace_condition, restore_combination, set_combinator, set_not, to_single_condition, with_overall_calendar_range, without_tag_conditions, wrap_in_group,
} from '@/classes/api/find_query/find-query-tree'
import { replace_unusable_semantic_text } from '@/classes/semantic-text-fallback'

function id_maker(): () => string {
    let count = 0
    return () => `id-${++count}`
}

function make_condition(keywords: string, overrides?: Partial<FindKyouQuery>): FindKyouQuery {
    const query = new FindKyouQuery()
    query.query_id = 'column'
    query.words = []
    query.not_words = []
    query.keywords = keywords
    query.tags = ['TagA']
    query.reps = null
    Object.assign(query, overrides)
    return query
}

/** 「(id-1 | !id-2)」のような、条件の ID と組み合わせ方だけの文字列（! は Not） */
function shape_of(query: FindKyouQuery): string {
    const not = query.not ? '!' : ''
    if (!has_combination(query)) {
        return not + query.query_id
    }
    return `${not}(${(query.and ?? query.or ?? []).map(shape_of).join(query.and !== null ? ' & ' : ' | ')})`
}

/** すべてのグループが、自分の欄では絞っていないこと */
function expect_groups_have_no_filter(query: FindKyouQuery): void {
    if (!has_combination(query)) {
        return
    }
    expect(query).toMatchObject({ tags: null, reps: null, hide_tags: [], words: null, calendar_start_time: null, semantic_text: null });
    (query.and ?? query.or ?? []).forEach(expect_groups_have_no_filter)
}

describe('条件を足す・グループにする', () => {
    test('1つの条件に足すと、今の条件とそのコピーの or になる。列の ID と検索全体の指定は外側に残る', () => {
        const query = make_condition('旅行', { is_image_only: true, sort_type: KyouSortType.create_time_desc, is_sort_type_selected: true })
        const added = add_condition(query, query.query_id, query.query_id, id_maker())

        expect(shape_of(added.query)).toBe('(id-1 | id-2)')
        expect(added.selected_id).toBe('id-2')
        expect(added.query).toMatchObject({ query_id: 'column', is_image_only: true, sort_type: KyouSortType.create_time_desc, is_sort_type_selected: true })
        expect_groups_have_no_filter(added.query)
        for (const condition of list_conditions(added.query)) {
            expect(condition).toMatchObject({ keywords: '旅行', tags: ['TagA'], is_image_only: false, is_sort_type_selected: false })
        }
        expect(query.or, '渡した条件は変えない').toBeNull()
    })

    test('(A または B) かつ (C または D) を作れる', () => {
        const new_id = id_maker()
        const query = make_condition('旅行')
        let edit = add_condition(query, 'column', 'column', new_id)
        edit = { ...edit, query: set_combinator(edit.query, 'column', 'and') }
        edit = wrap_in_group(edit.query, 'id-1', new_id)!
        edit = wrap_in_group(edit.query, 'id-2', new_id)!
        expect(shape_of(edit.query)).toBe('((id-1 | id-3) & (id-2 | id-5))')
        expect(edit.selected_id).toBe('id-5')
        expect_groups_have_no_filter(edit.query)

        // 画面の行: 条件とグループの番号は、それぞれ上から数える
        expect(list_tree_rows(edit.query).map(row => [row.kind, row.id, row.depth, 'number' in row ? row.number : null])).toEqual([
            ['group', 'id-4', 0, 1], ['condition', 'id-1', 1, 1], ['condition', 'id-3', 1, 2], ['add', 'id-4', 1, null],
            ['group', 'id-6', 0, 2], ['condition', 'id-2', 1, 3], ['condition', 'id-5', 1, 4], ['add', 'id-6', 1, null],
        ])
    })

    test('グループを足すと、親と違う組み合わせ方の、2つの条件のグループになる', () => {
        const new_id = id_maker()
        const first = add_condition(make_condition('旅行'), 'column', 'column', new_id)
        const edit = add_group(first.query, 'column', first.selected_id, new_id)
        expect(shape_of(edit.query)).toBe('(id-1 | id-2 | (id-3 & id-4))')
        expect(edit.selected_id).toBe('id-3')
        expect(shape_of(add_condition(edit.query, 'id-5', 'id-3', new_id).query)).toBe('(id-1 | id-2 | (id-3 & id-4 & id-6))')
    })

    test('グループのコピーは、中の条件の ID も新しくする', () => {
        const new_id = id_maker()
        const first = add_condition(make_condition('旅行'), 'column', 'column', new_id)
        const grouped = add_group(first.query, 'column', first.selected_id, new_id)
        const copied = duplicate(grouped.query, 'id-5', new_id)!
        const ids = list_conditions(copied.query).map(condition => condition.query_id)
        expect(ids).toHaveLength(6)
        expect(new Set(ids).size).toBe(6)
        expect(find_condition(copied.query, copied.selected_id)).not.toBeNull()
    })
})

describe('減らす', () => {
    function nested() {
        const new_id = id_maker()
        const first = add_condition(make_condition('旅行'), 'column', 'column', new_id)
        return add_group(first.query, 'column', first.selected_id, new_id) // (id-1 | id-2 | (id-3 & id-4))
    }

    test('中の条件が1つになったグループは外れる', () => {
        const edit = remove_from_tree(nested().query, 'id-3', 'id-3')!
        expect(shape_of(edit.query)).toBe('(id-1 | id-2 | id-4)')
        expect(edit.selected_id, '消した条件を選んでいたら、近くの条件を選ぶ').toBe('id-4')
    })

    test('条件が1つに戻ったら、組み合わせの無い元の形に戻る', () => {
        const query = make_condition('旅行', { is_image_only: true })
        const added = add_condition(query, 'column', 'column', id_maker())
        const edit = remove_from_tree(added.query, 'id-1', added.selected_id)!
        expect(edit.query).toEqual(query)
        expect(edit.selected_id).toBe('column')
    })

    test('グループだけが残ったら、いちばん外側がそのグループになる', () => {
        let query = remove_from_tree(nested().query, 'id-1', 'id-3')!.query
        query = remove_from_tree(query, 'id-2', 'id-3')!.query
        expect(shape_of(query)).toBe('(id-3 & id-4)')
        expect(query.query_id).toBe('column')
    })

    test('グループごと消せる。選んでいた条件が残っていれば、選んだまま', () => {
        const edit = remove_from_tree(nested().query, 'id-5', 'id-1')!
        expect(shape_of(edit.query)).toBe('(id-1 | id-2)')
        expect(edit.selected_id).toBe('id-1')
        expect(choose_selected_id(edit.query, 'id-3')).toBe('id-1')
    })

    test('グループから出すと、そのグループのすぐ後ろに並ぶ', () => {
        const new_id = id_maker()
        const first = add_condition(make_condition('旅行'), 'column', 'column', new_id)
        const wrapped = wrap_in_group(first.query, 'id-1', new_id)! // ((id-1 & id-3) | id-2)
        const query = add_condition(wrapped.query, 'id-4', 'id-1', new_id).query // ((id-1 & id-3 & id-5) | id-2)
        expect(shape_of(move_out_of_group(query, 'id-1')!)).toBe('((id-3 & id-5) | id-1 | id-2)')
        expect(can_move_out(query, 'id-2')).toBe(false)
        expect(move_out_of_group(query, 'id-2')).toBeNull()
    })
})

describe('上限', () => {
    test('条件は16個まで', () => {
        const new_id = id_maker()
        let query = make_condition('旅行')
        while (can_add_conditions(query, 1)) {
            query = add_condition(query, 'column', list_conditions(query)[0].query_id, new_id).query
        }
        expect(list_conditions(query)).toHaveLength(MAX_COMBINATION_CONDITIONS)
        expect(can_wrap_condition(query, list_conditions(query)[0].query_id)).toBe(false)
        expect(can_add_group(query, 'column')).toBe(false)
    })

    test('入れ子は4段階まで', () => {
        const new_id = id_maker()
        let query = add_condition(make_condition('旅行'), 'column', 'column', new_id).query
        let depth = 1
        while (can_wrap_condition(query, 'id-1')) {
            query = wrap_in_group(query, 'id-1', new_id)!.query
            depth++
        }
        expect(depth).toBe(4)
        const deepest = list_tree_rows(query).filter(row => row.kind === 'group').at(-1)!
        expect(can_add_group(query, deepest.id)).toBe(false)
    })
})

describe('保存・送信', () => {
    function combined(): FindKyouQuery {
        const added = add_condition(make_condition('旅行 -仕事'), 'column', 'column', id_maker())
        return replace_condition(added.query, 'id-2', make_condition('写真', { calendar_start_time: new Date('2026-08-01T00:00:00.000Z') }))
    }

    test('保存して読み戻しても、コピーしても同じ内容', () => {
        const query = combined()
        expect(FindKyouQuery.parse_find_kyou_query(JSON.parse(JSON.stringify(query)))).toEqual(query)
        expect(query.clone()).toEqual(query)
        expect(query.clone().or![0]).not.toBe(query.or![0])
    })

    test('組み合わせの無い保存データと、空の配列は「使わない」', () => {
        expect(FindKyouQuery.parse_find_kyou_query({})).toMatchObject({ and: null, or: null })
        expect(FindKyouQuery.parse_find_kyou_query({ and: [], or: [] })).toMatchObject({ and: null, or: null })
    })

    test('送信直前の語の組み立てと非表示タグは、中の条件に掛かる', () => {
        const query = combined()
        query.parse_words_and_not_words()
        expect(query.words).toBeNull()
        expect(query.or!.map(condition => [condition.words, condition.not_words])).toEqual([[['旅行'], ['仕事']], [['写真'], []]])

        const application_config = new ApplicationConfig()
        const hidden = new TagStructElementData()
        hidden.tag_name = 'TagHidden'
        hidden.is_force_hide = true
        application_config.tag_struct.children = [hidden]
        query.apply_hide_tags(application_config)
        expect(query.hide_tags, '外側に付けると、中でチェックしたタグまで隠れる').toEqual([])
        expect(query.or!.map(condition => condition.hide_tags)).toEqual([['TagHidden'], ['TagHidden']])
    })

    test('中の条件が「意味」なら近い順になり、使えない環境では中の条件もワード検索になる', () => {
        const query = replace_condition(combined(), 'id-1', make_condition('海', { words: null, not_words: null, semantic_text: '海' }))
        expect(effective_kyou_sort_type(query)).toBe(KyouSortType.semantic_score)
        const selected = query.clone()
        selected.sort_type = KyouSortType.semantic_score
        selected.is_sort_type_selected = true
        normalize_result_options(selected)
        expect(selected.is_sort_type_selected, '中の条件だけが「意味」でも、選んだ並び順を外さない').toBe(true)

        replace_unusable_semantic_text(query, new ApplicationConfig())
        expect(query.or![0]).toMatchObject({ semantic_text: null, words: [], keywords: '海' })
        expect(query.sort_type).toBe(KyouSortType.related_time_desc)
    })
})

describe('全体の期間', () => {
    const day = (text: string) => new Date(`${text}T00:00:00.000Z`)
    const period = (start: string | null, end: string | null) => make_condition('', {
        query_id: `${start}`, calendar_start_time: start === null ? null : day(start), calendar_end_time: end === null ? null : day(end),
    })
    const combine = (key: 'and' | 'or', ...conditions: Array<FindKyouQuery>) => Object.assign(new FindKyouQuery(), { tags: null, reps: null, [key]: conditions })

    test('or は全部を含む範囲、and は重なる範囲。期間の無い条件が or にあれば制限なし', () => {
        const jan = period('2026-01-01', '2026-03-31')
        const aug = period('2026-08-01', '2026-08-31')
        const half = period('2026-02-01', null)
        expect(overall_calendar_range(combine('or', jan, aug))).toEqual({ start: day('2026-01-01'), end: day('2026-08-31') })
        expect(overall_calendar_range(combine('and', jan, half))).toEqual({ start: day('2026-02-01'), end: day('2026-03-31') })
        expect(overall_calendar_range(combine('or', jan, half))).toEqual({ start: day('2026-01-01'), end: null })
        expect(with_overall_calendar_range(combine('or', jan, aug)).calendar_end_time).toEqual(day('2026-08-31'))
        expect(with_overall_calendar_range(jan)).toBe(jan)
    })

    test('Not の条件は制限なしとして扱う', () => {
        const jan = period('2026-01-01', '2026-03-31')
        const not_feb = period('2026-02-01', '2026-02-28')
        not_feb.not = true
        expect(overall_calendar_range(combine('and', jan, not_feb))).toEqual({ start: day('2026-01-01'), end: day('2026-03-31') })
        expect(overall_calendar_range(combine('or', jan, not_feb))).toEqual({ start: null, end: null })
    })
})

describe('Not', () => {
    function pair(combinator: 'and' | 'or' = 'and'): FindKyouQuery {
        const query = make_condition('旅行')
        return set_combinator(add_condition(query, 'column', 'column', id_maker()).query, 'column', combinator)
    }

    test('条件にもグループにも付け外しできる。中身を差し替えても残り、足した条件には付かない', () => {
        const negated = set_not(pair(), 'id-2', true)
        expect(shape_of(negated)).toBe('(id-1 & !id-2)')
        expect(shape_of(set_not(negated, 'id-2', false))).toBe('(id-1 & id-2)')
        expect(shape_of(replace_condition(negated, 'id-2', make_condition('写真')))).toBe('(id-1 & !id-2)')
        expect(shape_of(add_condition(negated, 'column', 'id-2', () => 'added').query)).toBe('(id-1 & !id-2 & added)')

        const grouped = wrap_in_group(pair(), 'id-2', id_maker())!.query
        const group = grouped.and![1]
        expect(set_not(grouped, group.query_id, true).and![1]).toMatchObject({ not: true, and: null })
        expect(set_not(pair(), 'column', true).not, 'いちばん外側には付けられない').toBe(false)
    })

    test('残った1つが Not なら組み合わせのまま。Not を外すと1つの条件に戻る。最後の1つは消せない', () => {
        const only_not = remove_from_tree(set_not(pair(), 'id-2', true), 'id-1', 'id-1')!
        expect(shape_of(only_not.query)).toBe('(!id-2)')
        expect(only_not.query).toMatchObject({ query_id: 'column', not: false })
        expect(only_not.selected_id).toBe('id-2')
        expect(can_remove(only_not.query, 'id-2')).toBe(false)
        expect(can_remove(pair(), 'id-2')).toBe(true)

        const single = set_not(only_not.query, 'id-2', false)
        expect(has_combination(single)).toBe(false)
        expect(single).toMatchObject({ query_id: 'column', keywords: '旅行', not: false })
    })

    test('1つになったグループを外すときは、グループの Not を中の条件へ移す', () => {
        const wrapped = wrap_in_group(pair(), 'id-2', (() => { const ids = ['copy', 'group']; return () => ids.shift()! })())!.query
        const negated = set_not(wrapped, 'group', true)
        expect(shape_of(negated)).toBe('(id-1 & !(id-2 | copy))')
        expect(shape_of(remove_from_tree(negated, 'copy', 'copy')!.query)).toBe('(id-1 & !id-2)')
        expect(shape_of(remove_from_tree(set_not(negated, 'id-2', true), 'copy', 'copy')!.query), '2回裏返すと元に戻る').toBe('(id-1 & id-2)')
    })

    test('複数検索条件のチェックを外すと Not も外れ、入れ直すと戻る', () => {
        const negated = set_not(pair(), 'id-2', true)
        const single = to_single_condition(negated, 'id-2')
        expect(single).toMatchObject({ query_id: 'column', not: false, and: null, or: null })
        expect(shape_of(restore_combination(single, { query: negated, selected_id: 'id-2' }).query)).toBe('(id-1 & !id-2)')
    })

    test('保存して読み戻しても残る。真偽値でない値は付いていないものとして読む', () => {
        const negated = set_not(pair(), 'id-2', true)
        expect(FindKyouQuery.parse_find_kyou_query(JSON.parse(JSON.stringify(negated)))).toEqual(negated)
        expect(FindKyouQuery.parse_find_kyou_query({ not: null }).not).toBe(false)
    })

    test('非表示のタグは、ほかに並ぶ条件が無い Not にだけ付ける', () => {
        const application_config = new ApplicationConfig()
        const hidden = new TagStructElementData()
        hidden.tag_name = 'TagHidden'
        hidden.is_force_hide = true
        application_config.tag_struct.children = [hidden]
        const hide_tags_of = (query: FindKyouQuery) => {
            query.apply_hide_tags(application_config)
            return (query.and ?? query.or ?? []).map(condition => condition.hide_tags)
        }
        expect(hide_tags_of(set_not(pair('and'), 'id-2', true)), '並べた条件でチェックしたタグまで隠さない').toEqual([['TagHidden'], []])
        expect(hide_tags_of(set_not(pair('or'), 'id-2', true))).toEqual([['TagHidden'], ['TagHidden']])
        expect(hide_tags_of(set_not(set_not(pair('and'), 'id-1', true), 'id-2', true))).toEqual([['TagHidden'], ['TagHidden']])
    })

    test('Not の中だけが「意味」なら、近い順にしない', () => {
        const query = set_not(replace_condition(pair(), 'id-2', make_condition('海', { words: null, not_words: null, semantic_text: '海' })), 'id-2', true)
        expect(query.sort_type).toBe(KyouSortType.related_time_desc)
        expect(effective_kyou_sort_type(query)).toBe(KyouSortType.related_time_desc)
    })

    test('新しくできたタグは、タグを選んで裏返した条件には足さない', () => {
        const query = set_not(pair(), 'id-2', true)
        expect(list_conditions_with_negation(query).map(({ is_negated }) => is_negated)).toEqual([false, true])
        expect(list_conditions_for_new_tags(query).map(condition => condition.query_id)).toEqual(['id-1'])
        query.and![1].tags = ['no tags', 'TagA']
        expect(list_conditions_for_new_tags(query).map(condition => condition.query_id), 'タグで絞っていない条件').toEqual(['id-1', 'id-2'])
    })
})

describe('タグの条件を外す', () => {
    test('ふつうの条件は null、Not で裏返る条件は [] にする。渡した条件は変えない', () => {
        const query = FindKyouQuery.parse_find_kyou_query({
            query_id: 'column', tags: null, reps: null, hide_tags: ['TagHidden'],
            and: [
                { query_id: 'plain', tags: ['TagA'], tags_and: true, reps: ['RepA'], hide_tags: ['TagHidden'], timeis_tags: ['TagB'] },
                { query_id: 'negated', tags: ['TagA'], not: true },
                { query_id: 'negated-without-tags', tags: null, not: true },
                {
                    query_id: 'group', tags: null, not: true, or: [
                        { query_id: 'in-negated-group', tags: ['TagA'] },
                        { query_id: 'negated-twice', tags: ['TagA'], not: true },
                    ],
                },
            ],
        })
        const before = JSON.stringify(query)
        const cleared = without_tag_conditions(query)

        expect(Object.fromEntries(list_conditions(cleared).map(condition => [condition.query_id, condition.tags]))).toEqual({
            'plain': null, 'negated': [], 'negated-without-tags': null, 'in-negated-group': [], 'negated-twice': null,
        })
        expect(JSON.stringify(cleared), 'タグ名が残っている').not.toMatch(/Tag/)
        expect(list_conditions(cleared)[0].reps, 'タグ以外の条件まで外している').toEqual(['RepA'])
        expect(JSON.stringify(query)).toBe(before)
    })
})
