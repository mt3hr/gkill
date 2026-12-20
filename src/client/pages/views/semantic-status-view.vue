<template>
    <div class="semantic_status_view">
        <v-btn size="small" variant="outlined" color="primary" class="text-none" :loading="is_loading"
            :append-icon="is_open ? 'mdi-chevron-up' : 'mdi-chevron-down'" :aria-expanded="is_open"
            @click="onClickedToggle">{{ i18n.global.t('SEMANTIC_STATUS_TITLE') }}</v-btn>
        <table v-if="is_open" class="semantic_status_table text-caption">
            <tbody>
                <tr v-for="row in rows" :key="row.title">
                    <td>{{ row.title }}</td>
                    <td>{{ row.text }}</td>
                </tr>
            </tbody>
        </table>
    </div>
</template>
<script lang="ts" setup>
// 意味検索の様子（モデル・作ったデータの数・残り・概念）。管理者の設定と、利用者ごとの設定の両方から開く
import { i18n } from '@/i18n'
import type { SemanticStatusViewEmits } from './semantic-status-view-emits'
import type { SemanticStatusViewProps } from './semantic-status-view-props'
import { useSemanticStatusView } from '@/classes/use-semantic-status-view'

const props = defineProps<SemanticStatusViewProps>()
const emits = defineEmits<SemanticStatusViewEmits>()

const {
    is_open,
    is_loading,
    rows,
    onClickedToggle,
} = useSemanticStatusView({ props, emits })
</script>
<style lang="css" scoped>
.semantic_status_table td {
    padding: 2px 8px 2px 0;
    vertical-align: top;
    overflow-wrap: anywhere;
}
</style>
