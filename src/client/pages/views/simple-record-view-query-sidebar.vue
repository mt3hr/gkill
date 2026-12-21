<template>
    <!-- 記録ビューの検索条件。ワード・記録分類・タグだけ。見た目は rykv のサイドバーの同じ節に揃えるが、
         部品は別物（rykv のサイドバーは列の処理とやり取りする。こちらは条件を丸ごと emit するだけ） -->
    <div class="simple_record_view_query_sidebar">
        <div class="simple_record_view_sidebar_body">
            <!-- ワード（rykv の keyword-query.vue と同じ並び。AND / OR の切替は持たない ―― 全部を含む） -->
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-checkbox v-model="use_keywords" @change="onChangedUseKeywords()"
                        :label="i18n.global.t('WORD_QUERY_TITLE')" hide-details
                        class="pa-0 ma-0 simple_record_view_use_keywords" />
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pb-0 mb-0 pr-0 pt-2">
                    <v-btn dark color="secondary" @click="onClearKeywords()" hide-details>{{
                        i18n.global.t("CLEAR_TITLE") }}</v-btn>
                </v-col>
            </v-row>
            <v-row v-show="use_keywords" class="pa-0 ma-0">
                <v-col cols="12" class="pa-0 ma-0">
                    <v-text-field v-model="keywords" :label="i18n.global.t('WORD_QUERY_TITLE')" hide-details
                        class="simple_record_view_keywords" @change="onChangedKeywords()" />
                </v-col>
            </v-row>
            <v-divider />
            <!-- 記録分類（rykv の rep-query.vue の「記録分類」と同じツリー。プロファイル・記録先詳細は持たない） -->
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-checkbox v-model="use_rep_types" @change="onChangedUseRepTypes()"
                        :label="i18n.global.t('REP_QUERY_TYPES_TITLE')" hide-details
                        class="simple_record_view_use_rep_types" />
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pb-0 mb-0 pr-0 pt-2">
                    <v-btn dark color="secondary" @click="onClearRepTypes()" hide-details>{{
                        i18n.global.t("CLEAR_TITLE") }}</v-btn>
                </v-col>
            </v-row>
            <table v-show="use_rep_types" class="simple_record_view_rep_type_list">
                <FoldableStruct :application_config="cloned_application_config" :gkill_api="gkill_api"
                    :folder_name="''" :is_open="true" :struct_obj="cloned_application_config.rep_type_struct"
                    :is_editable="false" :is_root="true" :is_show_checkbox="true"
                    @clicked_items="onClickedRepTypes"
                    @requested_update_check_state="onRequestedUpdateRepTypeCheckState"
                    @received_errors="(errors: GkillError[]) => emits('received_errors', errors)"
                    @received_messages="(messages: GkillMessage[]) => emits('received_messages', messages)"
                    ref="foldable_struct_rep_types" />
            </table>
            <v-divider />
            <!-- タグ（rykv の tag-query.vue と同じ並び。AND / OR の切替は持たない ―― どれかを含む） -->
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-checkbox v-model="use_tags" @change="onChangedUseTags()"
                        :label="i18n.global.t('TAG_QUERY_TITLE')" hide-details class="simple_record_view_use_tags" />
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pb-0 mb-0 pr-0 pt-2">
                    <v-btn dark color="secondary" @click="onClearTags()" hide-details>{{
                        i18n.global.t("CLEAR_TITLE") }}</v-btn>
                </v-col>
            </v-row>
            <table v-show="use_tags" class="simple_record_view_taglist">
                <FoldableStruct :application_config="cloned_application_config" :gkill_api="gkill_api"
                    :folder_name="''" :is_open="true" :struct_obj="cloned_application_config.tag_struct"
                    :is_editable="false" :is_root="true" :is_show_checkbox="true"
                    @clicked_items="onClickedTags" @requested_update_check_state="onRequestedUpdateTagCheckState"
                    @received_errors="(errors: GkillError[]) => emits('received_errors', errors)"
                    @received_messages="(messages: GkillMessage[]) => emits('received_messages', messages)"
                    ref="foldable_struct_tags" />
            </table>
        </div>
        <!-- 下端の「検索 / クリア」（rykv の sidebar-header.vue と同じ部品と同じバー） -->
        <v-card class="simple_record_view_sidebar_footer pa-0 ma-0" :height="footer_height">
            <v-row class="py-0 my-0 simple_record_view_sidebar_footer_row">
                <v-col cols="auto" class="py-0 my-0">
                    <SearchButton @requested_search="onRequestedSearch()"
                        @requested_search_with_update_cache="onRequestedSearchWithUpdateCache()" />
                </v-col>
                <v-spacer class="pa-0 ma-0" />
                <v-col cols="auto" class="py-0 my-0">
                    <ClearQueryButton @requested_clear_find_query="clear_condition()" />
                </v-col>
            </v-row>
        </v-card>
    </div>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import FoldableStruct from './foldable-struct.vue'
import SearchButton from './search-button.vue'
import ClearQueryButton from './clear-query-button.vue'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { SimpleRecordViewQuerySidebarProps } from './simple-record-view-query-sidebar-props'
import type { SimpleRecordViewQuerySidebarEmits } from './simple-record-view-query-sidebar-emits'
import { useSimpleRecordViewQuerySidebar } from '@/classes/use-simple-record-view-query-sidebar'

const props = defineProps<SimpleRecordViewQuerySidebarProps>()
const emits = defineEmits<SimpleRecordViewQuerySidebarEmits>()

const {
    // Template refs
    foldable_struct_tags,
    foldable_struct_rep_types,

    // State
    cloned_application_config,
    keywords,
    use_keywords,
    use_rep_types,
    use_tags,

    // Computed
    footer_height,
    footer_margin_px,
    sidebar_height_px,

    // Template event handlers
    onClickedTags,
    onRequestedUpdateTagCheckState,
    onClickedRepTypes,
    onRequestedUpdateRepTypeCheckState,
    onChangedKeywords,
    onChangedUseKeywords,
    onChangedUseRepTypes,
    onChangedUseTags,
    onClearKeywords,
    onClearRepTypes,
    onClearTags,
    onRequestedSearch,
    onRequestedSearchWithUpdateCache,
    clear_condition,

    // Exposed methods
    current_condition,
    add_checked_tags,
} = useSimpleRecordViewQuerySidebar({ props, emits })

defineExpose({ current_condition, add_checked_tags })
</script>
<style lang="css" scoped>
.simple_record_view_query_sidebar {
    display: flex;
    flex-direction: column;
    height: v-bind(sidebar_height_px);
}

.simple_record_view_sidebar_body {
    flex: 1;
    overflow-y: auto;
}

/* rykv のサイドバーの「検索 / クリア」のバー（rykv-query-editor-side-bar.vue の .sidebar_header_wrap）と同じ見た目 */
.simple_record_view_sidebar_footer {
    flex: none;
    border-top: solid 2px #2672ed;
    border-radius: 0;
}

.simple_record_view_sidebar_footer_row {
    position: relative;
    top: v-bind(footer_margin_px);
}

.simple_record_view_rep_type_list,
.simple_record_view_taglist {
    width: 100%;
}
</style>
