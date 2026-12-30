'use strict'

import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { list_conditions_for_new_tags } from '@/classes/api/find_query/find-query-tree'
import { collect_inited_tag_names } from '@/classes/api/find_query/collect-inited-tag-names'
import type { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'
import { is_struct_container_node } from '@/pages/views/foldable-struct-model'

// 「タグ無し」を表す判定用の特別な値。Go 側 find_filter.go の NoTags と同値
const no_tags_sentinel = 'no tags'

/**
 * 列の条件を保存したとき、タグツリーにどのタグがあったか。
 *
 * - `snapshot`: 保存時のタグ名の一覧がある
 * - `legacy`: 一覧を持つ前に保存された列（一覧のキーがまだ無い）
 * - `frozen`: 列の条件を書き換えてはいけない（HTML 出力などの埋め込んだ列）
 */
export type SavedColumnKnownTagNames =
    | { kind: 'snapshot', tag_names: Array<string> }
    | { kind: 'legacy' }
    | { kind: 'frozen' }

/**
 * タグツリーにある実在のタグ名をすべて集める（初期チェックの有無を問わない。まとめ用のフォルダは除く）。
 * 列の条件と一緒に保存し、次に復元するとき「保存した後に増えたタグ」を見分けるのに使う。
 */
export function collect_all_tag_names(tag_struct: TagStructElementData | null | undefined): Array<string> {
    const tag_names = new Array<string>()
    const walk = (tag: TagStructElementData): void => {
        for (const child of tag.children ?? []) {
            if (!is_struct_container_node(child)) {
                tag_names.push(child.tag_name)
            }
            walk(child)
        }
    }
    if (tag_struct) {
        walk(tag_struct)
    }
    return tag_names
}

/**
 * 保存済みの列の条件へ、保存した後に増えたタグを足す。足した列があれば true を返す（querys を直接書き換える）。
 *
 * デフォルトの条件は「タグで絞らない」を `tags = その時点の初期チェック済みタグの列挙` として作る
 * （`generate_default_query_for_rykv` / `_for_mi`）。列の条件は localStorage にそのまま残るので、
 * 保存した後に増えたタグ（他の端末・MCP・メモ帳で作ったもの）の付いた記録は、その列に1件も出ない。
 * タグが1つも無い時期に作った列は `["no tags"]` だけのまま固定され、エラーも警告も出ない（ADR-0404 の根本原因）。
 *
 * 足すのは「今のツリーで初期チェックが付いていて、保存時の一覧に無かったタグ」だけ。
 * 保存時の一覧にあったタグは、利用者が外したのかもしれないので足さない。
 *
 * 変更しない列:
 * - `tags === null`（タグで絞っていない。元から全部通る）
 * - `tags_and === true`（AND に新しいタグを足すと積が空になり、列が丸ごと消える。ADR-0404 と同じ理由）
 * - `frozen`（埋め込んだ列）
 *
 * 保存時の一覧がまだ無い旧データ（`legacy`）は区別がつかないので、`tags` がちょうど `["no tags"]` の列だけを
 * 保存時のまま止まっているものとみなして補う。それ以外の列は、長く使っている利用者の絞り込みかもしれないので変更しない。
 */
export function reconcile_saved_column_tags(
    querys: Array<FindKyouQuery>,
    known: SavedColumnKnownTagNames,
    tag_struct: TagStructElementData | null | undefined,
): boolean {
    if (known.kind === 'frozen' || !tag_struct) {
        return false
    }
    const inited_tag_names = collect_inited_tag_names(tag_struct)
    const known_tag_names = known.kind === 'snapshot' ? new Set(known.tag_names) : null
    let changed = false
    // 条件を組み合わせた列では、タグの条件は中の1つずつが持つ
    for (const query of querys.flatMap(list_conditions_for_new_tags)) {
        if (query.tags === null || query.tags_and) {
            continue
        }
        if (known_tag_names === null && !(query.tags.length === 1 && query.tags[0] === no_tags_sentinel)) {
            continue
        }
        const current = new Set(query.tags)
        const additions = inited_tag_names.filter(tag_name =>
            !current.has(tag_name) && (known_tag_names === null || !known_tag_names.has(tag_name)))
        if (additions.length === 0) {
            continue
        }
        query.tags = query.tags.concat(Array.from(new Set(additions)))
        changed = true
    }
    return changed
}
