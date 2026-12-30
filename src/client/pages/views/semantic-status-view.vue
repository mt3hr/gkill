<template>
    <div class="semantic_status_view">
        <v-btn size="small" variant="outlined" color="primary" class="text-none" :loading="is_loading"
            :append-icon="is_open ? 'mdi-chevron-up' : 'mdi-chevron-down'" :aria-expanded="is_open"
            @click="onClickedToggle">{{ i18n.global.t('SEMANTIC_STATUS_TITLE') }}</v-btn>
        <template v-if="is_open">
            <!-- 押せないボタンではツールチップが出ないので、外側の span に付ける -->
            <v-tooltip v-for="action in actions" :key="action.icon" :text="action.tooltip" max-width="320">
                <template v-slot:activator="{ props }">
                    <span v-bind="props" class="semantic_status_action">
                        <v-btn icon size="small" variant="text" :disabled="action.is_disabled || is_loading"
                            :aria-label="action.tooltip" @click="action.on_clicked">
                            <v-icon>{{ action.icon }}</v-icon>
                        </v-btn>
                    </span>
                </template>
            </v-tooltip>
        </template>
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
// 意味検索の様子（モデル・作ったデータの数・残り）と、ログイン中の利用者の分を作り始める・止めるアイコン。
// 管理者の設定と、利用者ごとの設定の両方から開く。設定ではなく操作なので、「適用」を押さなくても効く（ADR-0137）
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
    actions,
    onClickedToggle,
} = useSemanticStatusView({ props, emits })
</script>
<style lang="css" scoped>
.semantic_status_action {
    display: inline-block;
    margin-left: 4px;
    vertical-align: middle;
}

.semantic_status_table td {
    padding: 2px 8px 2px 0;
    vertical-align: top;
    overflow-wrap: anywhere;
}
</style>
