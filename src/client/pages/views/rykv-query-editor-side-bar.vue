<template>
    <div>
        <v-card class="sidebar_header_wrap background-white pa-0 ma-0" :height="header_height">
            <ShareKyouFooter v-if="is_show_share_footer" class="sidebar_footer"
                :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                @request_open_manage_share_kyou_dialog="show_manage_share_kyou_dialog()"
                @request_open_share_kyou_dialog="show_share_kyou_dialog()"
                @requested_export_kyou_html="emits('requested_export_kyou_html')"
                @received_messages="(messages: GkillMessage[]) => emits('received_messages', messages)"
                @received_errors="(errors: GkillError[]) => emits('received_errors', errors)" />
            <SidebarHeader class="sidebar_header" :application_config="application_config" :gkill_api="gkill_api"
                :find_kyou_query="query" @requested_search="onSidebarHeaderRequestedSearch"
                :inited="inited_sidebar_header_for_query_sidebar"
                @requested_search_with_update_cache="onSidebarHeaderRequestedSearchWithUpdateCache"
                @requested_clear_find_query="emits_default_query()" ref="sidebar_header" />
            <v-avatar v-if="saved_find_querys.length > 0 && !application_config.for_export_kyou" color="primary"
                class="saved_find_query_fab">
                <v-menu transition="slide-x-transition">
                    <template v-slot:activator="{ props }">
                        <v-btn color="white" icon="mdi-bookmark-multiple" variant="text" v-bind="props"
                            :title="i18n.global.t('OPEN_SAVED_FIND_QUERY_LIST_TITLE')" />
                    </template>
                    <v-list>
                        <v-list-item v-for="item in saved_find_querys" :key="item.id" @click="apply_saved_query(item)">
                            <v-list-item-title>{{ item.title }}</v-list-item-title>
                        </v-list-item>
                    </v-list>
                </v-menu>
            </v-avatar>
        </v-card>
        <div class="rykv_sidebar">
            <!--
                出力先では隠す節（Kyou 単体では判定できない条件）。
                **v-if ではなく v-show で隠すこと。** generate_query() が各節の
                template ref から値を集めるので、v-if で落とすと null 参照になる。
                線引きは kyou-local-insert.ts の can_decide_query_locally と同じ
            -->
            <div v-show="!application_config.for_export_kyou">
                <KeywordQuery :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                    :is_semantic_selectable="true" :semantic_pending_count="semantic_pending_count"
                    @request_update_and_search="emits_current_query()" @request_update_keywords="emits_current_query()"
                    @request_update_use_keyword_query="emits_current_query()"
                    @request_clear_keyword_query="emits_cleard_keyword_query()"
                    :inited="inited_keyword_query_for_query_sidebar" @inited="onKeywordQueryInited"
                    ref="keyword_query" />
                <v-divider />
            </div>
            <RepQuery :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                @request_update_checked_reps="onRepQueryRequestUpdateCheckedReps"
                :is_use_toggleable="true" @request_update_use_rep="onRepQueryRequestUpdateUseRep"
                @request_clear_rep_query="emits_cleard_rep_query()" ref="rep_query"
                :inited="inited_rep_query_for_query_sidebar" @inited="onRepQueryInited" />
            <div> <v-divider /> </div>
            <TagQuery :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                @request_update_and_search_tags="emits_current_query()"
                @request_update_checked_tags="onTagQueryRequestUpdateCheckedTags"
                :is_use_toggleable="true" @request_update_use_tag="onTagQueryRequestUpdateUseTag"
                @request_clear_tag_query="emits_cleard_tag_query()" ref="tag_query"
                :inited="inited_tag_query_for_query_sidebar" @inited="onTagQueryInited" />
            <div> <v-divider /> </div>
            <!-- 使えない環境では中身が出ない。区切り線は SemanticClusterQuery の中に持つ（外に置くと、線だけが残る） -->
            <div v-show="!application_config.for_export_kyou">
                <SemanticClusterQuery :application_config="application_config" :gkill_api="gkill_api"
                    :find_kyou_query="query" :inited="true" @request_update_semantic_clusters="emits_current_query()"
                    @request_clear_semantic_cluster_query="emits_cleard_semantic_cluster_query()"
                    @received_errors="(errors: GkillError[]) => emits('received_errors', errors)" ref="semantic_cluster_query" />
            </div>
            <div v-show="!application_config.for_export_kyou">
                <TimeIsQuery :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                    @request_update_and_search_timeis_tags="emits_current_query()"
                    @request_update_and_search_timeis_word="emits_current_query()"
                    @request_update_checked_timeis_tags="(tags: string[], is_by_user: boolean) => onTimeIsQueryRequestUpdateCheckedTimeisTags(tags, is_by_user)"
                    :inited="inited_timeis_query_for_query_sidebar" @inited="onTimeIsQueryInited"
                    @request_update_timeis_keywords="emits_current_query()"
                    @request_update_use_timeis_query="emits_current_query()"
                    @request_clear_timeis_query="emits_cleard_timeis_query()" ref="timeis_query" />
                <v-divider />
            </div>
            <PeriodOfTimeQuery :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                :inited="inited_period_of_time_query_for_query_sidebar"
                @request_update_use_period_of_time="emits_current_query()"
                @request_update_period_of_time="emits_current_query()"
                @request_clear_use_period_of_time_query="emits_cleard_period_of_time_query()"
                ref="period_of_time_query" />
            <div> <v-divider /> </div>
            <div>
                <CalendarQuery :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                    @request_update_dates="emits_current_query()"
                    @request_update_use_calendar_query="emits_current_query()"
                    @request_clear_calendar_query="emits_cleard_calendar_query()"
                    :inited="inited_calendar_query_for_query_sidebar"
                    @inited="onCalendarQueryInited" ref="calendar_query" />
            </div>
            <div v-show="!application_config.for_export_kyou">
                <v-divider />
                <MapQuery :application_config="application_config" :gkill_api="gkill_api" :find_kyou_query="query"
                    @request_update_area="emits_current_query()" @request_update_use_map_query="emits_current_query()"
                    @request_clear_map_query="emits_cleard_map_query()" :inited="inited_map_query_for_query_sidebar"
                    @inited="onMapQueryInited" ref="map_query" />
            </div>
        </div>
    </div>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import CalendarQuery from './calendar-query.vue'
import KeywordQuery from './keyword-query.vue'
import SemanticClusterQuery from './semantic-cluster-query.vue'
import MapQuery from './map-query.vue'
import RepQuery from './rep-query.vue'
import SidebarHeader from './sidebar-header.vue'
import ShareKyouFooter from './share-kyou-footer.vue'
import TagQuery from './tag-query.vue'
import TimeIsQuery from './time-is-query.vue'
import PeriodOfTimeQuery from './period-of-time-query.vue'
import type { RykvQueryEditorSidebarEmits } from './rykv-query-editor-sidebar-emits'
import type { RykvQueryEditorSidebarProps } from './rykv-query-editor-sidebar-props'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { useRykvQueryEditorSideBar } from '@/classes/use-rykv-query-editor-side-bar'

const props = defineProps<RykvQueryEditorSidebarProps>()
const emits = defineEmits<RykvQueryEditorSidebarEmits>()

const {
    // Template refs
    sidebar_header,
    keyword_query,
    semantic_cluster_query,
    timeis_query,
    rep_query,
    tag_query,
    calendar_query,
    map_query,
    period_of_time_query,

    // State
    query,
    inited_sidebar_header_for_query_sidebar,
    inited_keyword_query_for_query_sidebar,
    inited_timeis_query_for_query_sidebar,
    inited_rep_query_for_query_sidebar,
    inited_tag_query_for_query_sidebar,
    inited_calendar_query_for_query_sidebar,
    inited_map_query_for_query_sidebar,
    inited_period_of_time_query_for_query_sidebar,

    // Computed
    is_show_share_footer,
    header_margin,
    header_height,
    sidebar_height,
    header_top_px,
    sidebar_top_px,
    saved_find_querys,

    // Business logic / exposed
    generate_query,
    get_default_query,
    apply_saved_query,

    // Template event handlers
    emits_current_query,
    emits_cleard_keyword_query,
    emits_cleard_semantic_cluster_query,
    emits_cleard_timeis_query,
    emits_cleard_rep_query,
    emits_cleard_tag_query,
    emits_cleard_map_query,
    emits_cleard_calendar_query,
    emits_cleard_period_of_time_query,
    emits_default_query,
    show_manage_share_kyou_dialog,
    show_share_kyou_dialog,
    onSidebarHeaderRequestedSearch,
    onSidebarHeaderRequestedSearchWithUpdateCache,
    onRepQueryRequestUpdateCheckedReps,
    onTagQueryRequestUpdateCheckedTags,
    onRepQueryRequestUpdateUseRep,
    onTagQueryRequestUpdateUseTag,
    onTimeIsQueryRequestUpdateCheckedTimeisTags,
    onKeywordQueryInited,
    onRepQueryInited,
    onTagQueryInited,
    onTimeIsQueryInited,
    onCalendarQueryInited,
    onMapQueryInited,
} = useRykvQueryEditorSideBar({ props, emits })

defineExpose({ generate_query, get_default_query })
</script>
<style lang="css" scoped>
.sidebar_header_wrap {
    top: v-bind(header_top_px);
    position: sticky;
    border-top: solid 2px #2672ed;
    z-index: 10000;
    border-radius: 0;
    /* 保存済み検索条件FABをバーの上へはみ出させるため(v-cardの既定はhidden) */
    overflow: visible;
}

.saved_find_query_fab {
    position: absolute;
    top: -60px;
    right: 10px;
    height: 50px;
    width: 50px;
}

.sidebar_header {
    position: relative;
    top: calc(v-bind("(header_margin / 2).toString().concat('px')"));
    margin-bottom: calc(v-bind("(header_margin / 2).toString().concat('px')"));
}

.sidebar_footer {
    position: relative;
    top: calc(v-bind("(header_margin / (2 * 2)).toString().concat('px')"));
}

.rykv_sidebar {
    min-height: v-bind(sidebar_height);
    top: v-bind(sidebar_top_px);
    position: relative;
}
</style>