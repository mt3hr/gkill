<template>
    <v-row class="pa-0 ma-0">
        <v-col cols="auto" class="pa-0 ma-0">
            <v-checkbox v-model="use_words"
                @change="emits('request_update_use_keyword_query', use_words)"
                :label="i18n.global.t('WORD_QUERY_TITLE')" hide-details class="pa-0 ma-0" />
        </v-col>
        <v-spacer />
        <v-col cols="auto" class="pb-0 mb-0 pr-0 pt-2">
            <v-btn dark color="secondary" @click="emits('request_clear_keyword_query')" hide-details>{{
                i18n.global.t("CLEAR_TITLE") }}</v-btn>
        </v-col>
    </v-row>

    <v-row v-if="is_show_search_modes" v-show="use_words" class="pa-0 ma-0 pb-2">
        <v-col cols="12" class="pa-0 ma-0">
            <v-btn-toggle :model-value="search_mode" @update:model-value="onChangedSearchMode" mandatory
                density="compact" variant="outlined" divided color="primary" class="keyword_query_search_modes">
                <v-btn size="small" class="text-none" value="and" :title="i18n.global.t('DNOTE_LOGIC_AND_TITLE')"
                    :aria-pressed="search_mode === 'and'" prepend-icon="mdi-set-center">And</v-btn>
                <v-btn size="small" class="text-none" value="or" :title="i18n.global.t('DNOTE_LOGIC_OR_TITLE')"
                    :aria-pressed="search_mode === 'or'" prepend-icon="mdi-set-all">Or</v-btn>
                <v-btn size="small" class="text-none" value="semantic"
                    :aria-pressed="search_mode === 'semantic'" prepend-icon="mdi-lightbulb-outline">{{ i18n.global.t('SEMANTIC_QUERY_TITLE') }}</v-btn>
            </v-btn-toggle>
        </v-col>
    </v-row>
    <v-row v-show="use_words" class="pa-0 ma-0">
        <v-col v-if="!is_show_search_modes" cols="2" class="pa-0 ma-0">
            <v-btn v-if="cloned_find_query.words_and" icon="mdi-set-center"
                @click="cloned_find_query.words_and = !cloned_find_query.words_and; emits('request_update_and_search', cloned_find_query.words_and)" />
            <v-btn v-if="!cloned_find_query.words_and" icon="mdi-set-all"
                @click="cloned_find_query.words_and = !cloned_find_query.words_and; emits('request_update_and_search', cloned_find_query.words_and)" />
        </v-col>
        <v-col :cols="is_show_search_modes ? 12 : 10" class="pa-0 ma-0">
            <v-text-field v-model="cloned_find_query.keywords" :label="i18n.global.t('WORD_QUERY_TITLE')" hide-details
                @change="emits('request_update_keywords', cloned_find_query.keywords)" />
        </v-col>
        <v-col v-if="is_show_semantic_pending_count" cols="12"
            class="pa-0 ma-0 pt-1 text-caption text-medium-emphasis keyword_query_semantic_pending_count">
            {{ i18n.global.t('SEMANTIC_PENDING_COUNT_MESSAGE', { count: semantic_pending_count }) }}
        </v-col>
    </v-row>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { KeywordQueryEmits } from './keyword-query-emits'
import type { KeywordQueryProps } from './keyword-query-props'
import { useKeywordQuery } from '@/classes/use-keyword-query'

const props = defineProps<KeywordQueryProps>()
const emits = defineEmits<KeywordQueryEmits>()

const {
    cloned_find_query,
    use_words,
    is_show_search_modes,
    search_mode,
    is_show_semantic_pending_count,
    get_keywords,
    get_use_words,
    get_use_word_and_search,
    get_semantic_text,
    onChangedSearchMode,
} = useKeywordQuery({ props, emits })

defineExpose({ get_keywords, get_use_words, get_use_word_and_search, get_semantic_text })
</script>
