'use strict'

import { computed } from 'vue'
import { i18n } from '@/i18n'
import {
    add_condition, add_group, can_add_conditions, can_add_group, can_move_out, can_remove, can_wrap_condition, combinator_of, duplicate, has_combination,
    list_conditions, list_tree_rows, MAX_COMBINATION_CONDITIONS, move_out_of_group, remove_from_tree, set_combinator, set_not, wrap_in_group,
    type TreeRow,
} from '@/classes/api/find_query/find-query-tree'
import { describe_condition } from '@/classes/find-query-summary'
import type { QueryCombinationEmits } from '@/pages/views/query-combination-emits'
import type { QueryCombinationProps } from '@/pages/views/query-combination-props'
import type { SearchLogic } from '@/pages/views/search-logic-toggle-props'

/** 条件かグループの「︙」に出す操作 */
interface RowAction {
    title: string
    icon: string
    is_enabled: boolean
    run: () => void
}

export function useQueryCombination(options: {
    props: QueryCombinationProps,
    emits: QueryCombinationEmits,
}) {
    const { props, emits } = options

    const new_id = () => props.gkill_api.generate_uuid()

    // ── Computed ──
    const is_combined = computed(() => has_combination(props.find_kyou_query))
    const combinator = computed(() => combinator_of(props.find_kyou_query))
    const rows = computed(() => list_tree_rows(props.find_kyou_query))
    const root_id = computed(() => props.find_kyou_query.query_id)
    const is_condition_addable = computed(() => can_add_conditions(props.find_kyou_query, 1))
    const is_group_addable = computed(() => can_add_group(props.find_kyou_query, root_id.value))
    const add_condition_tooltip = computed(() => is_condition_addable.value
        ? i18n.global.t('COMBINATION_ADD_CONDITION_TITLE')
        : i18n.global.t('COMBINATION_LIMIT_MESSAGE', { count: MAX_COMBINATION_CONDITIONS }))
    const selected_number = computed(() =>
        list_conditions(props.find_kyou_query).findIndex(condition => condition.query_id === props.selected_condition_id) + 1)

    // ── Business logic ──
    function describe_row(row: TreeRow & { kind: 'condition' }): string {
        const title = i18n.global.t('COMBINATION_CONDITION_TITLE', { number: row.number })
        return `${title}: ${describe_condition(row.condition, props.default_query)}`
    }

    function onAddCondition(parent_id: string): void {
        emits('requested_edit_tree', (query, selected_id) => add_condition(query, parent_id, selected_id, new_id))
    }

    function onAddGroup(): void {
        emits('requested_edit_tree', (query, selected_id) => add_group(query, query.query_id, selected_id, new_id))
    }

    function onChangedCombinator(group_id: string, changed: SearchLogic): void {
        if (changed !== 'and' && changed !== 'or') {
            return
        }
        emits('requested_edit_tree', (query, selected_id) => ({ query: set_combinator(query, group_id, changed), selected_id }))
    }

    function onToggledNot(row: TreeRow & { kind: 'condition' | 'group' }): void {
        emits('requested_edit_tree', (query, selected_id) => ({ query: set_not(query, row.id, !row.is_not), selected_id }))
    }

    function list_actions(row: TreeRow): Array<RowAction> {
        const query = props.find_kyou_query
        const t = i18n.global.t
        const condition_count = row.kind === 'group' ? count_conditions_in(row.id) : 1
        const actions: Array<RowAction> = [{
            title: t('COMBINATION_DUPLICATE_TITLE'), icon: 'mdi-content-copy', is_enabled: can_add_conditions(query, condition_count),
            run: () => emits('requested_edit_tree', current => duplicate(current, row.id, new_id)),
        }]
        if (row.kind === 'condition') {
            actions.push({
                title: t('COMBINATION_WRAP_TITLE'), icon: 'mdi-code-brackets', is_enabled: can_wrap_condition(query, row.id),
                run: () => emits('requested_edit_tree', current => wrap_in_group(current, row.id, new_id)),
            })
        }
        if (can_move_out(query, row.id)) {
            actions.push({
                title: t('COMBINATION_MOVE_OUT_TITLE'), icon: 'mdi-arrow-collapse-left', is_enabled: true,
                run: () => emits('requested_edit_tree', (current, selected_id) => {
                    const edited = move_out_of_group(current, row.id)
                    return edited && { query: edited, selected_id }
                }),
            })
        }
        actions.push({
            title: t('DELETE_TITLE'), icon: 'mdi-delete', is_enabled: can_remove(query, row.id),
            run: () => emits('requested_edit_tree', (current, selected_id) => remove_from_tree(current, row.id, selected_id)),
        })
        return actions
    }

    /** グループの中の条件の数。グループの行から、同じグループの「条件を足す」の行までにある条件を数える */
    function count_conditions_in(group_id: string): number {
        const start = rows.value.findIndex(row => row.kind === 'group' && row.id === group_id)
        const end = rows.value.findIndex(row => row.kind === 'add' && row.id === group_id)
        return rows.value.slice(start, end).filter(row => row.kind === 'condition').length
    }

    // ── Return ──
    return {
        is_combined,
        combinator,
        rows,
        root_id,
        is_condition_addable,
        is_group_addable,
        add_condition_tooltip,
        selected_number,
        describe_row,
        list_actions,
        onAddCondition,
        onAddGroup,
        onChangedCombinator,
        onToggledNot,
    }
}
