/**
 * 保存済みの列の条件へ、保存した後に増えたタグを足す補正（saved-column-tag-reconcile.ts）。
 *
 * デフォルトの条件は「タグで絞らない」を、その時点の初期チェック済みタグの列挙として作る。
 * 列の条件は localStorage にそのまま残るので、保存した後に増えたタグの付いた記録はその列に出ない。
 * タグが1つも無い時期に作った列は ["no tags"] だけで固定され、エラーも警告も出ない（ADR-0404 の根本原因）。
 *
 * ここで固定するのは「足してよいのは、保存時の一覧に無かったタグだけ」という線引き。
 * 保存時の一覧にあったタグは、利用者が外したのかもしれないので足してはいけない。
 */
import { describe, expect, test } from 'vitest'
import {
    collect_all_tag_names,
    reconcile_saved_column_tags,
    type SavedColumnKnownTagNames,
} from '@/classes/saved-column-tag-reconcile'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { TagStructElementData } from '@/classes/datas/config/tag-struct-element-data'

function tag_node(tag_name: string, options?: Partial<TagStructElementData>): TagStructElementData {
    return {
        name: tag_name,
        id: null,
        tag_name: tag_name,
        check_when_inited: true,
        is_force_hide: false,
        children: null,
        key: tag_name,
        is_checked: false,
        indeterminate: false,
        is_dir: false,
        ...options,
    }
}

// 今のタグツリー: no tags・TagA・TagB（初期チェックあり）、TagHidden（初期チェックなし）、フォルダの中に TagC
function current_tree(): TagStructElementData {
    return tag_node('__root__', {
        is_dir: true,
        children: [
            tag_node('no tags'),
            tag_node('TagA'),
            tag_node('TagB'),
            tag_node('TagHidden', { check_when_inited: false }),
            tag_node('Folder', { is_dir: true, children: [tag_node('TagC')] }),
        ],
    })
}

function column(tags: Array<string> | null, tags_and = false): FindKyouQuery {
    return { query_id: 'q', tags, tags_and } as unknown as FindKyouQuery
}

const snapshot = (tag_names: Array<string>): SavedColumnKnownTagNames => ({ kind: 'snapshot', tag_names })

describe('collect_all_tag_names', () => {
    test('初期チェックの有無を問わず、入れ物を除いた実在のタグ名を集める', () => {
        expect(collect_all_tag_names(current_tree())).toEqual(['no tags', 'TagA', 'TagB', 'TagHidden', 'TagC'])
    })

    test('ツリーが無ければ空', () => {
        expect(collect_all_tag_names(null)).toEqual([])
    })
})

describe('reconcile_saved_column_tags', () => {
    test('保存した後に増えたタグ（初期チェックあり）を足す', () => {
        const querys = [column(['no tags', 'TagA'])]

        const changed = reconcile_saved_column_tags(querys, snapshot(['no tags', 'TagA', 'TagHidden']), current_tree())

        expect(changed).toBe(true)
        expect(querys[0].tags).toEqual(['no tags', 'TagA', 'TagB', 'TagC'])
    })

    // 利用者が外したタグは保存時の一覧に入っている。足すと絞り込みが勝手に戻る
    test('保存時の一覧にあったタグは、列に無くても足さない', () => {
        const querys = [column(['TagA'])]

        const changed = reconcile_saved_column_tags(querys, snapshot(['no tags', 'TagA', 'TagB', 'TagC']), current_tree())

        expect(changed).toBe(false)
        expect(querys[0].tags).toEqual(['TagA'])
    })

    test('初期チェックの無いタグは、増えていても足さない', () => {
        const querys = [column(['no tags'])]

        reconcile_saved_column_tags(querys, snapshot(['no tags', 'TagA', 'TagB', 'TagC']), current_tree())

        expect(querys[0].tags).toEqual(['no tags'])
    })

    test('タグで絞っていない列（tags=null）は触らない', () => {
        const querys = [column(null)]

        expect(reconcile_saved_column_tags(querys, snapshot([]), current_tree())).toBe(false)
        expect(querys[0].tags).toBeNull()
    })

    // AND に新しいタグを足すと積が空になり、列が丸ごと消える（ADR-0404 と同じ理由）
    test('AND の列は触らない', () => {
        const querys = [column(['no tags'], true)]

        expect(reconcile_saved_column_tags(querys, snapshot(['no tags']), current_tree())).toBe(false)
        expect(querys[0].tags).toEqual(['no tags'])
    })

    describe('保存時の一覧がまだ無い旧データ', () => {
        // タグが無い時期に作られて条件が固定された列。テストで報告された形
        test('["no tags"] だけの列は、今の初期チェック済みタグをすべて足す', () => {
            const querys = [column(['no tags'])]

            const changed = reconcile_saved_column_tags(querys, { kind: 'legacy' }, current_tree())

            expect(changed).toBe(true)
            expect(querys[0].tags).toEqual(['no tags', 'TagA', 'TagB', 'TagC'])
        })

        // 長く使っている利用者の絞り込みかもしれない。区別がつかないので触らない
        test('それ以外の列は触らない', () => {
            const querys = [column(['TagA'])]

            expect(reconcile_saved_column_tags(querys, { kind: 'legacy' }, current_tree())).toBe(false)
            expect(querys[0].tags).toEqual(['TagA'])
        })
    })

    test('埋め込んだ列（frozen）は書き換えない', () => {
        const querys = [column(['no tags'])]

        expect(reconcile_saved_column_tags(querys, { kind: 'frozen' }, current_tree())).toBe(false)
        expect(querys[0].tags).toEqual(['no tags'])
    })

    test('列ごとに判定し、足したタグを重複させない', () => {
        const querys = [column(['no tags']), column(['TagB']), column(null)]

        reconcile_saved_column_tags(querys, snapshot(['no tags', 'TagC']), current_tree())

        expect(querys[0].tags).toEqual(['no tags', 'TagA', 'TagB'])
        expect(querys[1].tags).toEqual(['TagB', 'TagA'])
        expect(querys[2].tags).toBeNull()
    })
})
