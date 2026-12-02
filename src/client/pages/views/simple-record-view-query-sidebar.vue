<template>
    <!-- 記録ビューの検索条件。タグとワードだけ。rykv のサイドバーとは別物（列の機構と話さない） -->
    <div class="simple_record_view_query_sidebar">
        <div class="d-flex align-center px-2 pt-2">
            <v-text-field v-model="keywords" :label="i18n.global.t('WORD_QUERY_TITLE')" density="compact"
                hide-details clearable class="simple_record_view_keywords"
                @keydown.enter="onSubmitKeywords()" @click:clear="onClearKeywords()" />
            <v-tooltip :text="i18n.global.t('SEARCH_TITLE')">
                <template v-slot:activator="{ props: tooltip_props }">
                    <v-btn v-bind="tooltip_props" icon="mdi-magnify" variant="text" class="ml-1"
                        @click="onSubmitKeywords()" />
                </template>
            </v-tooltip>
        </div>
        <div class="d-flex align-center px-2 pt-3">
            <span class="text-subtitle-2">{{ i18n.global.t('TAG_QUERY_TITLE') }}</span>
            <v-spacer />
            <v-btn color="secondary" size="small" @click="clear_condition()">{{ i18n.global.t('CLEAR_TITLE') }}</v-btn>
        </div>
        <div class="px-2 pb-1 text-caption text-medium-emphasis">{{ i18n.global.t('SIMPLE_RECORD_VIEW_TAG_HINT') }}</div>
        <table class="simple_record_view_taglist">
            <FoldableStruct :application_config="cloned_application_config" :gkill_api="gkill_api"
                :folder_name="''" :is_open="true" :struct_obj="cloned_application_config.tag_struct"
                :is_editable="false" :is_root="true" :is_show_checkbox="true"
                @clicked_items="onClickedItems" @requested_update_check_state="onRequestedUpdateCheckState"
                @received_errors="(errors: GkillError[]) => emits('received_errors', errors)"
                @received_messages="(messages: GkillMessage[]) => emits('received_messages', messages)"
                ref="foldable_struct" />
        </table>
    </div>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import FoldableStruct from './foldable-struct.vue'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { SimpleRecordViewQuerySidebarProps } from './simple-record-view-query-sidebar-props'
import type { SimpleRecordViewQuerySidebarEmits } from './simple-record-view-query-sidebar-emits'
import { useSimpleRecordViewQuerySidebar } from '@/classes/use-simple-record-view-query-sidebar'

const props = defineProps<SimpleRecordViewQuerySidebarProps>()
const emits = defineEmits<SimpleRecordViewQuerySidebarEmits>()

const {
    // Template refs
    foldable_struct,

    // State
    cloned_application_config,
    keywords,

    // Template event handlers
    onClickedItems,
    onRequestedUpdateCheckState,
    onSubmitKeywords,
    onClearKeywords,
    clear_condition,

    // Exposed methods
    current_condition,
} = useSimpleRecordViewQuerySidebar({ props, emits })

defineExpose({ current_condition })
</script>
<style lang="css" scoped>
.simple_record_view_query_sidebar {
    overflow-y: auto;
    max-height: v-bind('props.app_content_height.toString().concat("px")');
}

.simple_record_view_taglist {
    width: 100%;
}
</style>
