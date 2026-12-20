<template>
    <div v-if="is_show" class="semantic_cluster_query">
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <v-checkbox v-model="use_clusters" @change="onChangedUseClusters"
                    :label="i18n.global.t('SEMANTIC_CLUSTER_QUERY_TITLE')" hide-details />
            </v-col>
            <v-spacer />
            <v-col cols="auto" class="pb-0 mb-0 pr-0 pt-2">
                <v-btn dark color="secondary" @click="onClickedClear" hide-details>{{
                    i18n.global.t("CLEAR_TITLE") }}</v-btn>
            </v-col>
        </v-row>
        <!-- AND / OR の切替も、見出しを外したらツリーと一緒に隠す -->
        <v-row v-show="use_clusters" class="pa-0 ma-0 pb-2">
            <v-col cols="auto" class="pa-0 ma-0">
                <SearchLogicToggle :model_value="is_and_search ? 'and' : 'or'" class="semantic_cluster_query_search_logic"
                    @changed_search_logic="onChangedSearchLogic" />
            </v-col>
        </v-row>
        <div v-show="use_clusters">
            <v-progress-linear v-if="is_loading" indeterminate color="primary" />
            <table v-show="cluster_struct.children?.length" class="semantic_cluster_tree">
                <FoldableStruct :application_config="application_config" :folder_name="''" :gkill_api="gkill_api"
                    :is_open="true" :struct_obj="cluster_struct" :is_editable="false" :is_root="true"
                    :is_show_checkbox="true" @clicked_items="onClickedItems"
                    @requested_update_check_state="onRequestedUpdateCheckState" ref="foldable_struct" />
            </table>
        </div>
        <v-divider />
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import FoldableStruct from './foldable-struct.vue'
import SearchLogicToggle from './search-logic-toggle.vue'
import type { SemanticClusterQueryEmits } from './semantic-cluster-query-emits'
import type { SemanticClusterQueryProps } from './semantic-cluster-query-props'
import { useSemanticClusterQuery } from '@/classes/use-semantic-cluster-query'

const props = defineProps<SemanticClusterQueryProps>()
const emits = defineEmits<SemanticClusterQueryEmits>()

const {
    // Template refs
    foldable_struct,

    // State
    use_clusters,
    is_and_search,
    cluster_struct,
    is_loading,

    // Computed
    is_show,

    // Business logic
    get_semantic_cluster_ids,
    get_is_and_search,
    turn_off,

    // Template event handlers
    onChangedUseClusters,
    onChangedSearchLogic,
    onClickedClear,
    onClickedItems,
    onRequestedUpdateCheckState,
} = useSemanticClusterQuery({ props, emits })

defineExpose({ get_semantic_cluster_ids, get_is_and_search, turn_off })
</script>
<style lang="css" scoped>
/* 概念の名前は自動で付くので、長さを利用者が決められない。サイドバーからはみ出さないように折り返す */
.semantic_cluster_tree :deep(.tree_item) {
    min-width: 120px;
    overflow-wrap: anywhere;
}
</style>
