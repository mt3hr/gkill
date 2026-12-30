'use strict'

import { computed, ref, type Ref, type WritableComputedRef } from 'vue'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import {
    add_condition, choose_selected_id, find_condition, has_combination, replace_condition, restore_combination, to_single_condition,
    type NewId, type TreeEdit,
} from '@/classes/api/find_query/find-query-tree'

/**
 * 組み合わせた検索条件のうち、中身を画面の各節（キーワード・タグ・期間など）に出す1つを選んで編集するための状態。
 * サイドバー（use-rykv-query-editor-side-bar.ts）と、保存する条件の編集画面（use-find-query-editor-view.ts）が使う。
 *
 * 条件を組み合わせていなければ、whole_query と query は同じもの。
 */
export function useCombinedQuery() {
    /** 列の条件の全体 */
    const whole_query: Ref<FindKyouQuery> = ref(new FindKyouQuery())
    const selected_condition_id = ref('')

    /** selected_id を渡さなければ、今選んでいる条件が残っていれば選んだままにする */
    function set_whole_query(query: FindKyouQuery, selected_id?: string): void {
        whole_query.value = query
        selected_condition_id.value = choose_selected_id(query, selected_id ?? selected_condition_id.value)
    }

    /** 選んでいる条件の中身を condition にした全体。全体の ID は condition のものになる */
    function build_whole_query(condition: FindKyouQuery): FindKyouQuery {
        const edited = replace_condition(whole_query.value, selected_condition_id.value, condition)
        edited.query_id = condition.query_id
        return edited
    }

    /** 選んでいる条件。代入すると、全体のその場所が差し替わる */
    const query: WritableComputedRef<FindKyouQuery> = computed({
        get: () => find_condition(whole_query.value, selected_condition_id.value) ?? whole_query.value,
        set: (condition) => set_whole_query(build_whole_query(condition)),
    })

    /** 「複数検索条件」のチェックを外した列の、外す前の組み合わせ（列の ID → 組み合わせ）。もう一度チェックを入れたら戻す */
    const unchecked_combinations = new Map<string, TreeEdit>()

    /**
     * 「複数検索条件」のチェックを付け外しする。current は、各節に入力中の内容を入れた全体。
     * 外すと、選んでいる条件だけで検索する。入れると、外す前の組み合わせか、いまの条件とそのコピーになる。
     */
    function set_use_combination(use_combination: boolean, current: FindKyouQuery, new_id: NewId): void {
        const id = current.query_id
        if (use_combination === has_combination(current)) {
            return
        }
        if (!use_combination) {
            unchecked_combinations.set(id, { query: current, selected_id: selected_condition_id.value })
            set_whole_query(to_single_condition(current, selected_condition_id.value))
            return
        }
        const previous = unchecked_combinations.get(id)
        const edited = previous ? restore_combination(current, previous) : add_condition(current, id, id, new_id)
        unchecked_combinations.delete(id)
        set_whole_query(edited.query, edited.selected_id)
    }

    /** 外す前の組み合わせを忘れる。条件を作り直したとき（クリア・保存した条件の呼び出し）に、前の組み合わせへ戻さないため */
    function forget_combination(): void {
        unchecked_combinations.delete(whole_query.value.query_id)
    }

    return { whole_query, selected_condition_id, query, set_whole_query, build_whole_query, set_use_combination, forget_combination }
}
