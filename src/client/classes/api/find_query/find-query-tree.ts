'use strict'

import { FindKyouQuery } from './find-kyou-query'
import { normalize_result_options } from './kyou-sort-type'

/**
 * 画面で組み合わせた検索条件（FindKyouQuery の and / or / not）を調べる・作り変える純関数。
 *
 * 画面が作る形:
 * - 条件: and / or を持たない FindKyouQuery
 * - グループ: and か or の片方だけを持ち、自分の欄では絞らない（tags / reps は null、hide_tags は空）。
 *   コンストラクタの tags / reps は [] で「0件」になるので、グループは必ず new_group で作る
 * - 条件とグループには Not を付けられる。中身に合わない記録になる
 * - いちばん外側: 条件が1つなら条件そのもの（Not の条件1つならグループ）、2つ以上ならグループ。列の query_id と検索全体の指定（並び順など）を持つ
 *
 * 中の条件とグループの query_id は、画面が条件を見分けるための ID。列の query_id とは別で、作った後は変えない。
 * 作り変える関数は、渡した条件を変えずに新しい条件を返す。
 *
 * 形の決め方と却下案: documents/adr/0434-combine-conditions-in-sidebar.md
 */

export type Combinator = 'and' | 'or'

/** 入れ子にできる段階の数と、組み合わせられる条件の数。サーバ（api/find/find_query_combination.go）と同じ値 */
export const MAX_COMBINATION_DEPTH = 4
export const MAX_COMBINATION_CONDITIONS = 16

/** 新しい ID を返す関数（画面では gkill_api.generate_uuid） */
export type NewId = () => string

/** 作り変えた条件と、次に中身を見せる条件の ID */
export interface TreeEdit {
    query: FindKyouQuery
    selected_id: string
}

/** 画面に上から並べる1行 */
export type TreeRow =
    | { kind: 'condition', id: string, depth: number, number: number, is_not: boolean, condition: FindKyouQuery }
    | { kind: 'group', id: string, depth: number, number: number, is_not: boolean, combinator: Combinator }
    /** そのグループの最後に置く「条件を足す」 */
    | { kind: 'add', id: string, depth: number }

// ── 調べる ──

export function has_combination(query: FindKyouQuery): boolean {
    return children_of(query).length !== 0
}

export function combinator_of(group: FindKyouQuery): Combinator {
    return group.and !== null ? 'and' : 'or'
}

function children_of(query: FindKyouQuery): Array<FindKyouQuery> {
    return (query.and ?? []).concat(query.or ?? [])
}

/** 条件を画面の並びで返す。組み合わせていなければ、渡した条件だけ */
export function list_conditions(query: FindKyouQuery): Array<FindKyouQuery> {
    return has_combination(query) ? children_of(query).flatMap(list_conditions) : [query]
}

/** 条件を画面の並びで返す。is_negated は、入っているグループの Not も合わせて、その条件が裏返るか */
export function list_conditions_with_negation(query: FindKyouQuery, is_negated = query.not): Array<{ condition: FindKyouQuery, is_negated: boolean }> {
    return has_combination(query)
        ? children_of(query).flatMap(child => list_conditions_with_negation(child, is_negated !== child.not))
        : [{ condition: query, is_negated }]
}

/**
 * 新しくできたタグを足してよい条件。
 * 裏返る条件で「写真」だけを選んでいるときに足すと、そのタグの記録が一覧から消える。
 * 「タグなし」も選んでいれば、タグで絞っていない条件なので足す
 */
export function list_conditions_for_new_tags(query: FindKyouQuery): Array<FindKyouQuery> {
    return list_conditions_with_negation(query)
        .filter(({ condition, is_negated }) => !is_negated || (condition.tags ?? []).includes('no tags'))
        .map(({ condition }) => condition)
}

/** Not を付けた条件の、裏返す前の中身。非表示のタグは裏返さないので外す（Go の PositiveCondition と同じ） */
export function positive_condition(query: FindKyouQuery): FindKyouQuery {
    const positive = query.clone()
    const clear_hide_tags = (target: FindKyouQuery): void => {
        target.hide_tags = []
        children_of(target).forEach(clear_hide_tags)
    }
    clear_hide_tags(positive)
    positive.not = false
    return positive
}

/**
 * タグの条件を外したコピー。タグを含めずに出力した HTML で使う（記録側にタグが無いので判定できない）。
 *
 * 判定できない条件を理由に記録を消さないため、ふつうの条件では null（絞らない）、
 * Not で裏返る条件では [] （どれにも合わない → 裏返すと全部残る）にする。
 * 裏返る条件まで null にすると、「タグAではない」が「どれにも合わない」に変わって0件になる。
 * Go の removeExportTagNames（export_config_struct.go）と同じ決まり
 */
export function without_tag_conditions(query: FindKyouQuery): FindKyouQuery {
    const cleared = query.clone()
    const clear = (target: FindKyouQuery, is_negated: boolean): void => {
        target.tags = is_negated && target.tags !== null ? [] : null
        target.tags_and = false
        target.hide_tags = []
        target.timeis_tags = null
        target.timeis_tags_and = false
        children_of(target).forEach(child => clear(child, is_negated !== child.not))
    }
    clear(cleared, cleared.not)
    return cleared
}

/** 自分と、組み合わせた条件の非表示のタグの全部 */
export function hide_tags_in_any(query: FindKyouQuery): Array<string> {
    return query.hide_tags.concat(children_of(query).flatMap(hide_tags_in_any))
}

/** 条件かグループを消せるか。最後の1つは消せない */
export function can_remove(query: FindKyouQuery, id: string): boolean {
    const target = path_to(query, id).pop()
    return target !== undefined && list_conditions(target).length < list_conditions(query).length
}

export function find_condition(query: FindKyouQuery, id: string): FindKyouQuery | null {
    return list_conditions(query).find(condition => condition.query_id === id) ?? null
}

/** 組み合わせた条件を、画面に並べる行にする。いちばん外側のグループは行にしない */
export function list_tree_rows(query: FindKyouQuery): Array<TreeRow> {
    const rows = new Array<TreeRow>()
    let condition_number = 0
    let group_number = 0
    const walk = (group: FindKyouQuery, depth: number): void => {
        for (const child of children_of(group)) {
            if (!has_combination(child)) {
                condition_number++
                rows.push({ kind: 'condition', id: child.query_id, depth, number: condition_number, is_not: child.not, condition: child })
                continue
            }
            group_number++
            rows.push({ kind: 'group', id: child.query_id, depth, number: group_number, is_not: child.not, combinator: combinator_of(child) })
            walk(child, depth + 1)
            rows.push({ kind: 'add', id: child.query_id, depth: depth + 1 })
        }
    }
    walk(query, 0)
    return rows
}

/** id の条件かグループの、外側から見た親子の並び（先頭がいちばん外側、末尾が自分）。無ければ空 */
function path_to(query: FindKyouQuery, id: string): Array<FindKyouQuery> {
    if (query.query_id === id) {
        return [query]
    }
    for (const child of children_of(query)) {
        const path = path_to(child, id)
        if (path.length !== 0) {
            return [query, ...path]
        }
    }
    return []
}

/** 条件を count 個足せるか */
export function can_add_conditions(query: FindKyouQuery, count: number): boolean {
    return list_conditions(query).length + count <= MAX_COMBINATION_CONDITIONS
}

/** parent_id のグループの中に、もう1段グループを作れるか */
export function can_add_group(query: FindKyouQuery, parent_id: string): boolean {
    // path の長さ = そのグループの中の条件がある段階。その中にグループを作ると、条件はもう1段深くなる
    return can_add_conditions(query, 2) && path_to(query, parent_id).length + 1 <= MAX_COMBINATION_DEPTH
}

/** 条件を、その場でグループにまとめられるか */
export function can_wrap_condition(query: FindKyouQuery, id: string): boolean {
    return can_add_conditions(query, 1) && path_to(query, id).length <= MAX_COMBINATION_DEPTH
}

/** 条件かグループが、いちばん外側ではないグループの中にあるか（外へ出せるか） */
export function can_move_out(query: FindKyouQuery, id: string): boolean {
    return path_to(query, id).length > 2
}

// ── 作り変える ──

/** 組み合わせの中に置く条件にする。検索全体の指定は、いちばん外側だけが持つ */
export function to_inner_condition(query: FindKyouQuery): FindKyouQuery {
    const defaults = new FindKyouQuery()
    const inner = query.clone()
    copy_overall_options(inner, defaults)
    inner.include_end_timeis = defaults.include_end_timeis
    normalize_result_options(inner)
    return inner
}

function copy_overall_options(target: FindKyouQuery, source: FindKyouQuery): void {
    target.update_cache = source.update_cache
    target.sort_type = source.sort_type
    target.is_sort_type_selected = source.is_sort_type_selected
    target.is_image_only = source.is_image_only
    target.is_focus_kyou_in_list_view = source.is_focus_kyou_in_list_view
    target.include_create_mi = source.include_create_mi
    target.include_check_mi = source.include_check_mi
    target.include_limit_mi = source.include_limit_mi
    target.include_start_mi = source.include_start_mi
    target.include_end_mi = source.include_end_mi
}

function new_group(id: string, combinator: Combinator, children: Array<FindKyouQuery>): FindKyouQuery {
    const group = new FindKyouQuery()
    group.query_id = id
    group.tags = null
    group.reps = null
    set_children(group, combinator, children)
    return group
}

function set_children(group: FindKyouQuery, combinator: Combinator, children: Array<FindKyouQuery>): void {
    group.and = combinator === 'and' ? children : null
    group.or = combinator === 'or' ? children : null
}

/** 条件かグループを、ID を新しくしてコピーする */
function copy_with_new_ids(query: FindKyouQuery, new_id: NewId): FindKyouQuery {
    const copied = query.clone()
    const renew = (target: FindKyouQuery): void => {
        target.query_id = new_id()
        children_of(target).forEach(renew)
    }
    renew(copied)
    return copied
}

function opposite(combinator: Combinator): Combinator {
    return combinator === 'and' ? 'or' : 'and'
}

/**
 * 中の条件が1つになったグループを外し、組み合わせが1つの条件だけになったら、組み合わせの無い形に戻す。
 * Not はいちばん外側には付けられないので、残った1つが Not なら、いちばん外側のグループは外さない
 */
function simplify(query: FindKyouQuery, is_outermost = true): FindKyouQuery {
    if (!has_combination(query)) {
        return query
    }
    const children = children_of(query).map(child => simplify(child, false))
    if (children.length !== 1 || (is_outermost && children[0].not)) {
        set_children(query, combinator_of(query), children)
        return query
    }
    children[0].not = children[0].not !== query.not
    return children[0]
}

/** simplify したものに、列の ID と検索全体の指定を付け直す */
function finish(edited: FindKyouQuery, original: FindKyouQuery): FindKyouQuery {
    const query = simplify(edited)
    query.query_id = original.query_id
    copy_overall_options(query, original)
    // 類似検索では、打刻の開始と終了は1件になる（サイドバーの generate_query と同じ決め方）
    query.include_end_timeis = query.similar_kyou_id === null
    normalize_result_options(query)
    return query
}

/** 親の children を書き換えて、仕上げた条件を返す。id が見つからなければ null */
function edit_siblings(query: FindKyouQuery, id: string, edit: (siblings: Array<FindKyouQuery>, index: number, ancestors: Array<FindKyouQuery>) => void): FindKyouQuery | null {
    const edited = query.clone()
    const path = path_to(edited, id)
    if (path.length < 2) {
        return null
    }
    const parent = path[path.length - 2]
    const siblings = children_of(parent)
    edit(siblings, siblings.findIndex(child => child.query_id === id), path)
    set_children(parent, combinator_of(parent), siblings)
    return finish(edited, query)
}

/** id の条件の中身を condition に差し替える（ID はそのまま）。組み合わせていなければ、condition そのもの */
export function replace_condition(query: FindKyouQuery, id: string, condition: FindKyouQuery): FindKyouQuery {
    if (!has_combination(query)) {
        return condition
    }
    const inner = to_inner_condition(condition)
    inner.query_id = id
    return edit_siblings(query, id, (siblings, index) => {
        // Not は中身ではないので、各節から作った condition には入っていない
        inner.not = siblings[index].not
        siblings.splice(index, 1, inner)
    }) ?? query
}

/** 組み合わせをやめて、id の条件だけにする。全体の ID と検索全体の指定は残す */
export function to_single_condition(query: FindKyouQuery, id: string): FindKyouQuery {
    const condition = find_condition(query, id)
    if (!has_combination(query) || !condition) {
        return query
    }
    const single = condition.clone()
    single.not = false
    return finish(single, query)
}

/** やめた組み合わせ（previous）に戻す。選んでいた条件の中身は、いまの条件（query）にする */
export function restore_combination(query: FindKyouQuery, previous: TreeEdit): TreeEdit {
    return { query: finish(replace_condition(previous.query, previous.selected_id, query), query), selected_id: previous.selected_id }
}

export function set_combinator(query: FindKyouQuery, group_id: string, combinator: Combinator): FindKyouQuery {
    const edited = query.clone()
    const group = path_to(edited, group_id).pop()
    if (group && has_combination(group)) {
        set_children(group, combinator, children_of(group))
    }
    return edited
}

/** 条件かグループの Not を付け外しする */
export function set_not(query: FindKyouQuery, id: string, not: boolean): FindKyouQuery {
    return edit_siblings(query, id, (siblings, index) => { siblings[index].not = not }) ?? query
}

/** 足す条件にするコピー。Not は引き継がない */
function copy_to_add(source: FindKyouQuery, new_id: NewId): FindKyouQuery {
    const added = copy_with_new_ids(source, new_id)
    added.not = false
    return added
}

/** source_id の条件のコピーを parent_id のグループの最後に足す。組み合わせていなければ、「どれか」の2つの条件にする */
export function add_condition(query: FindKyouQuery, parent_id: string, source_id: string, new_id: NewId): TreeEdit {
    if (!has_combination(query)) {
        return combine_with_copy(query, new_id)
    }
    const edited = query.clone()
    const parent = path_to(edited, parent_id).pop()
    const source = find_condition(edited, source_id)
    if (!parent || !source || !has_combination(parent)) {
        return { query, selected_id: source_id }
    }
    const added = copy_to_add(source, new_id)
    set_children(parent, combinator_of(parent), children_of(parent).concat(added))
    return { query: finish(edited, query), selected_id: added.query_id }
}

function combine_with_copy(query: FindKyouQuery, new_id: NewId): TreeEdit {
    const first = copy_with_new_ids(to_inner_condition(query), new_id)
    const second = copy_with_new_ids(first, new_id)
    return { query: finish(new_group(query.query_id, 'or', [first, second]), query), selected_id: second.query_id }
}

/**
 * parent_id のグループの最後に、source_id の条件のコピー2つを入れたグループを足す。
 * 1つしか入っていないグループは作らない（すぐに外れるため）。親と違う組み合わせ方にする（同じだと、分ける意味が無い）
 */
export function add_group(query: FindKyouQuery, parent_id: string, source_id: string, new_id: NewId): TreeEdit {
    const edited = query.clone()
    const parent = path_to(edited, parent_id).pop()
    const source = find_condition(edited, source_id)
    if (!parent || !source || !has_combination(parent)) {
        return { query, selected_id: source_id }
    }
    const conditions = [copy_to_add(source, new_id), copy_to_add(source, new_id)]
    const combinator = combinator_of(parent)
    set_children(parent, combinator, children_of(parent).concat(new_group(new_id(), opposite(combinator), conditions)))
    return { query: finish(edited, query), selected_id: conditions[0].query_id }
}

/** 条件かグループのコピーを、すぐ後ろに足す */
export function duplicate(query: FindKyouQuery, id: string, new_id: NewId): TreeEdit | null {
    let selected_id = id
    const edited = edit_siblings(query, id, (siblings, index) => {
        const copied = copy_with_new_ids(siblings[index], new_id)
        siblings.splice(index + 1, 0, copied)
        selected_id = list_conditions(copied)[0].query_id
    })
    return edited && { query: edited, selected_id }
}

/** 条件を、そのコピーと2つでグループにまとめる。親と違う組み合わせ方にする */
export function wrap_in_group(query: FindKyouQuery, id: string, new_id: NewId): TreeEdit | null {
    let selected_id = id
    const edited = edit_siblings(query, id, (siblings, index, path) => {
        const copied = copy_with_new_ids(siblings[index], new_id)
        siblings.splice(index, 1, new_group(new_id(), opposite(combinator_of(path[path.length - 2])), [siblings[index], copied]))
        selected_id = copied.query_id
    })
    return edited && { query: edited, selected_id }
}

/** 条件かグループを、入っているグループのすぐ後ろへ出す */
export function move_out_of_group(query: FindKyouQuery, id: string): FindKyouQuery | null {
    if (!can_move_out(query, id)) {
        return null
    }
    const edited = query.clone()
    const path = path_to(edited, id)
    const [grand_parent, parent, target] = path.slice(-3)
    set_children(parent, combinator_of(parent), children_of(parent).filter(child => child !== target))
    const siblings = children_of(grand_parent)
    siblings.splice(siblings.indexOf(parent) + 1, 0, target)
    set_children(grand_parent, combinator_of(grand_parent), siblings)
    return finish(edited, query)
}

/** 条件かグループを消す。selected_id の条件が残っていなければ、消した場所の近くの条件を選ぶ */
export function remove_from_tree(query: FindKyouQuery, id: string, selected_id: string): TreeEdit | null {
    const removed = path_to(query, id).pop()
    const removed_index = removed ? list_conditions(query).indexOf(list_conditions(removed)[0]) : 0
    const edited = edit_siblings(query, id, (siblings, index) => siblings.splice(index, 1))
    return edited && { query: edited, selected_id: choose_selected_id(edited, selected_id, removed_index) }
}

/** 中身を見せる条件を決める。前に選んでいた条件が残っていればそれ、無ければ fallback_index の近くの条件 */
export function choose_selected_id(query: FindKyouQuery, selected_id: string, fallback_index = 0): string {
    const conditions = list_conditions(query)
    return (conditions.find(condition => condition.query_id === selected_id)
        ?? conditions[Math.max(0, Math.min(fallback_index, conditions.length - 1))]).query_id
}

// ── 期間 ──

export interface CalendarRange {
    start: Date | null
    end: Date | null
}

function later(a: Date | null, b: Date | null): Date | null {
    return a === null || (b !== null && b.getTime() > a.getTime()) ? b : a
}

function earlier(a: Date | null, b: Date | null): Date | null {
    return a === null || (b !== null && b.getTime() < a.getTime()) ? b : a
}

/**
 * 組み合わせた条件に当てはまる記録がありうる期間（null は制限なし）。
 * and は全部の期間が重なるところ、or は全部の期間を含む範囲。Not の条件は制限なしとして扱う（Go の OverallCalendarRange と同じ）
 */
export function overall_calendar_range(query: FindKyouQuery): CalendarRange {
    const range = { start: query.calendar_start_time, end: query.calendar_end_time }
    const range_of_child = (child: FindKyouQuery): CalendarRange => child.not ? { start: null, end: null } : overall_calendar_range(child)
    for (const child of (query.and ?? []).map(range_of_child)) {
        range.start = later(range.start, child.start)
        range.end = earlier(range.end, child.end)
    }
    const or_ranges = (query.or ?? []).map(range_of_child)
    if (or_ranges.length === 0) {
        return range
    }
    // 1つでも制限の無い条件があれば、全体も制限なし
    const starts = or_ranges.map(child => child.start)
    const ends = or_ranges.map(child => child.end)
    const or_start = starts.includes(null) ? null : starts.reduce(earlier)
    const or_end = ends.includes(null) ? null : ends.reduce(later)
    return { start: later(range.start, or_start), end: earlier(range.end, or_end) }
}

/** 期間の欄だけを、組み合わせ全体の期間にしたコピーを返す。集計のように、期間を1つだけ受け取る所へ渡す */
export function with_overall_calendar_range(query: FindKyouQuery): FindKyouQuery {
    if (!has_combination(query)) {
        return query
    }
    const copied = query.clone()
    const range = overall_calendar_range(query)
    copied.calendar_start_time = range.start
    copied.calendar_end_time = range.end
    return copied
}
