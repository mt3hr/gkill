<template>
    <!-- 出力した HTML では、組み合わせた列でだけ、変えられない一覧として見せる -->
    <div v-show="is_combined || !is_readonly" class="query_combination">
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <v-checkbox :model-value="is_combined" :disabled="is_readonly" class="pa-0 ma-0 query_combination_use"
                    @update:model-value="(use_combination: boolean | null) => emits('request_update_use_combination', use_combination === true)"
                    :label="i18n.global.t('COMBINATION_TITLE')" hide-details />
            </v-col>
            <v-spacer />
            <v-col v-if="!is_readonly" cols="auto" class="pb-0 mb-0 pr-0 pt-2">
                <v-btn dark color="secondary" @click="emits('request_clear_combination')" hide-details>{{
                    i18n.global.t("CLEAR_TITLE") }}</v-btn>
            </v-col>
        </v-row>
        <div v-if="is_combined" class="pa-1 pt-0">
            <SearchLogicToggle :model_value="combinator" :is_disabled="is_readonly" class="mb-2"
                @changed_search_logic="(changed) => onChangedCombinator(root_id, changed)" />
            <div v-for="row in rows" :key="`${row.kind}_${row.id}`" class="query_combination_row"
                :style="{ marginLeft: `${row.depth * 12}px` }" :class="{ query_combination_row_in_group: row.depth > 0, query_combination_row_group: row.kind === 'group' }">
                <template v-if="row.kind === 'condition'">
                    <v-btn size="small" class="text-none query_combination_condition"
                        :variant="row.id === selected_condition_id ? 'tonal' : 'outlined'"
                        :color="row.id === selected_condition_id ? 'primary' : undefined" :aria-pressed="row.id === selected_condition_id"
                        :disabled="is_readonly" :title="describe_row(row)" @click="emits('requested_select_condition', row.id)">
                        <span class="query_combination_condition_text">{{ describe_row(row) }}</span>
                    </v-btn>
                </template>
                <template v-else-if="row.kind === 'group'">
                    <span class="text-body-2 text-no-wrap query_combination_group_title">{{ i18n.global.t('COMBINATION_GROUP_TITLE', { number: row.number }) }}</span>
                    <v-spacer />
                    <SearchLogicToggle :model_value="row.combinator" :is_disabled="is_readonly"
                        @changed_search_logic="(changed) => onChangedCombinator(row.id, changed)" />
                </template>
                <v-btn v-else-if="!is_readonly" size="small" variant="text" color="primary" prepend-icon="mdi-plus"
                    class="text-none query_combination_add_condition_in_group" :disabled="!is_condition_addable"
                    :title="add_condition_tooltip" @click="onAddCondition(row.id)">{{
                        i18n.global.t('COMBINATION_ADD_CONDITION_TITLE') }}</v-btn>
                <v-btn v-if="row.kind !== 'add' && (row.is_not || !is_readonly)" size="small" class="text-none ml-1 query_combination_not"
                    :variant="row.is_not ? 'flat' : 'text'" :color="row.is_not ? 'primary' : undefined" :aria-pressed="row.is_not"
                    :disabled="is_readonly" :title="i18n.global.t('DNOTE_LOGIC_NOT_TITLE')" @click="onToggledNot(row)">Not</v-btn>
                <v-menu v-if="row.kind !== 'add' && !is_readonly">
                    <template v-slot:activator="{ props: menu_props }">
                        <v-btn v-bind="menu_props" icon="mdi-dots-vertical" size="x-small" variant="text"
                            class="query_combination_more" :aria-label="i18n.global.t('TOOLTIP_MORE_ACTIONS')" />
                    </template>
                    <v-list density="compact">
                        <v-list-item v-for="action in list_actions(row)" :key="action.title" :title="action.title"
                            :prepend-icon="action.icon" :disabled="!action.is_enabled" @click="action.run()" />
                    </v-list>
                </v-menu>
            </div>
            <template v-if="!is_readonly">
                <div class="d-flex flex-wrap">
                    <v-btn size="small" variant="text" color="primary" prepend-icon="mdi-plus"
                        class="text-none query_combination_add_condition" :disabled="!is_condition_addable"
                        :title="add_condition_tooltip" @click="onAddCondition(root_id)">{{
                            i18n.global.t('COMBINATION_ADD_CONDITION_TITLE') }}</v-btn>
                    <v-btn size="small" variant="text" color="primary" prepend-icon="mdi-plus"
                        class="text-none query_combination_add_group" :disabled="!is_group_addable" @click="onAddGroup()">{{
                            i18n.global.t('COMBINATION_ADD_GROUP_TITLE') }}</v-btn>
                </div>
                <v-divider />
                <div class="text-body-2 text-medium-emphasis pt-1 query_combination_editing">{{
                    i18n.global.t('COMBINATION_EDITING_TITLE', { number: selected_number }) }}</div>
            </template>
        </div>
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import SearchLogicToggle from './search-logic-toggle.vue'
import type { QueryCombinationEmits } from './query-combination-emits'
import type { QueryCombinationProps } from './query-combination-props'
import { useQueryCombination } from '@/classes/use-query-combination'

const props = defineProps<QueryCombinationProps>()
const emits = defineEmits<QueryCombinationEmits>()

const {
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
} = useQueryCombination({ props, emits })
</script>
<style lang="css" scoped>
.query_combination_row {
    display: flex;
    align-items: center;
    padding-bottom: 4px;
}

.query_combination_row_in_group {
    border-left: solid 2px rgb(var(--v-theme-primary));
    padding-left: 6px;
}

/* 言語によっては見出しと切り替えが1行に入らない。見出しの番号が切れないように折り返す */
.query_combination_row_group {
    flex-wrap: wrap;
}

/* 1条件1行。はみ出す要約は「…」にして、全文はツールチップで読む */
.query_combination_condition {
    flex: 1 1 0;
    min-width: 0;
    justify-content: start;
}

/* 狭い幅で、条件の要約が読める幅を残す */
.query_combination_not {
    min-width: 0;
    padding: 0 6px;
}

.query_combination_condition :deep(.v-btn__content) {
    min-width: 0;
}

.query_combination_condition_text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}
</style>
