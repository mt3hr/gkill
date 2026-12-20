<template>
    <v-row class="pa-0 ma-0">
        <v-col cols="auto" class="pa-0 ma-0">
            <v-checkbox v-model="use_words"
                @change="emits('request_update_use_keyword_query', use_words)"
                :label="i18n.global.t('WORD_QUERY_TITLE')" hide-details class="pa-0 ma-0" />
        </v-col>
        <v-spacer />
        <v-col cols="auto" class="pb-0 mb-0 pr-0 pt-2">
            <v-btn dark color="secondary" @click="onClickedClear()" hide-details>{{
                i18n.global.t("CLEAR_TITLE") }}</v-btn>
        </v-col>
    </v-row>

    <v-row v-show="use_words" class="pa-0 ma-0 pb-2">
        <v-col cols="12" class="pa-0 ma-0">
            <SearchLogicToggle :model_value="search_logic" :is_show_semantic="is_show_semantic" :is_show_similar="is_show_similar"
                class="keyword_query_search_logic" @changed_search_logic="onChangedSearchLogic" />
        </v-col>
    </v-row>
    <v-row v-show="use_words" class="pa-0 ma-0">
        <v-col cols="12" class="pa-0 ma-0">
            <v-text-field v-if="search_logic === 'similar'" v-model="similar_kyou_id" class="keyword_query_similar_kyou_id"
                :label="i18n.global.t('SIMILAR_KYOU_ID_TITLE')" hide-details @change="onChangedSimilarKyouId" />
            <v-text-field v-else v-model="cloned_find_query.keywords" :label="i18n.global.t('WORD_QUERY_TITLE')" hide-details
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
import SearchLogicToggle from './search-logic-toggle.vue'
import { useKeywordQuery } from '@/classes/use-keyword-query'

const props = defineProps<KeywordQueryProps>()
const emits = defineEmits<KeywordQueryEmits>()

const {
    cloned_find_query,
    use_words,
    similar_kyou_id,
    is_show_semantic,
    is_show_similar,
    search_logic,
    is_show_semantic_pending_count,
    get_keywords,
    get_use_words,
    get_use_word_and_search,
    get_semantic_text,
    get_similar_kyou_id,
    onClickedClear,
    onChangedSearchLogic,
    onChangedSimilarKyouId,
} = useKeywordQuery({ props, emits })

defineExpose({ get_keywords, get_use_words, get_use_word_and_search, get_semantic_text, get_similar_kyou_id })
</script>
