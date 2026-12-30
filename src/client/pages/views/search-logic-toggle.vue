<template>
    <v-btn-toggle :model-value="model_value"
        @update:model-value="(search_logic: SearchLogic) => emits('changed_search_logic', search_logic)" mandatory
        density="compact" variant="outlined" divided color="primary" class="search_logic_toggle" :disabled="is_disabled">
        <v-btn size="small" class="text-none" value="and" :title="i18n.global.t('DNOTE_LOGIC_AND_TITLE')"
            :aria-pressed="model_value === 'and'" prepend-icon="mdi-set-center">And</v-btn>
        <v-btn size="small" class="text-none" value="or" :title="i18n.global.t('DNOTE_LOGIC_OR_TITLE')"
            :aria-pressed="model_value === 'or'" prepend-icon="mdi-set-all">Or</v-btn>
        <v-btn v-if="is_show_semantic" size="small" class="text-none" value="semantic"
            :aria-pressed="model_value === 'semantic'" prepend-icon="mdi-lightbulb-outline">{{ i18n.global.t('SEMANTIC_QUERY_TITLE') }}</v-btn>
        <v-btn v-if="is_show_similar" size="small" class="text-none" value="similar"
            :aria-pressed="model_value === 'similar'" prepend-icon="mdi-file-find-outline">{{ i18n.global.t('SIMILAR_QUERY_TITLE') }}</v-btn>
    </v-btn-toggle>
</template>
<script lang="ts" setup>
// 検索条件の And / Or（/ 意味 / 類似）の切り替え。いまの状態が文字で読めるよう、選択肢を全部並べる。
// キーワード・タグ・状況・状況タグ・条件の組み合わせで同じものを使う（アイコンだけのボタンへ戻さない）
import { i18n } from '@/i18n'
import type { SearchLogicToggleEmits } from './search-logic-toggle-emits'
import type { SearchLogic, SearchLogicToggleProps } from './search-logic-toggle-props'

defineProps<SearchLogicToggleProps>()
const emits = defineEmits<SearchLogicToggleEmits>()
</script>
