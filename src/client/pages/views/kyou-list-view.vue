<template>
    <v-card elevation="0" class="kyou_list_view_card_wrap" :ripple="false" :link="false"
        @click.prevent="onClickedListView">
        <v-card elevation="0" class="kyou_list_view_card" :ripple="false" :link="false">
            <v-overlay v-model="is_loading" class="align-center justify-center" contained persistent>
                <v-progress-circular indeterminate color="primary" />
            </v-overlay>
            <div v-if="!query.is_image_only" :id="query.query_id.concat('_kyou_list_view')" class="kyou_list_view"
                :style="{
                    height: (list_height.valueOf() - footer_height.valueOf()) + 'px',
                    width: (width.valueOf() + 8) + 'px',
                }" @scrollend.prevent="onScrollEnd">
                <v-virtual-scroll :items="matched_kyous" :item-height="kyou_height_px"
                    :height="list_height.valueOf() - footer_height.valueOf()" renderless ref="kyou_list_view">
                    <template v-slot:default="{ item }">
                        <!-- Android ChromeではVuetifyのVVirtualScrollItemがunmount時に0pxを通知し、
                             offsets再計算でscrollTopが戻ることがある。renderlessでitem測定を避け、
                             固定heightのwrapperだけをスクロールコンテナに置く。 -->
                        <div class="kyou_in_list">
                            <KyouView :application_config="application_config" :gkill_api="gkill_api"
                                :draggable="draggable" :key="item.id" :highlight_targets="[]" :is_image_view="false"
                                :kyou="item" :show_checkbox="show_checkbox" :show_content_only="show_content_only"
                                :show_mi_create_time="true" :show_mi_estimate_end_time="true"
                                :show_mi_estimate_start_time="true" :show_mi_limit_time="true"
                                :show_timeis_elapsed_time="true"
                                :show_timeis_playing_end_button="show_timeis_playing_end_button" :width="width.valueOf()"
                                :show_attached_timeis="false" :is_readonly_mi_check="is_readonly_mi_check"
                                :enable_context_menu="enable_context_menu" :show_rep_name="show_rep_name"
                                :force_show_latest_kyou_info="force_show_latest_kyou_info" :show_update_time="false"
                                :is_image_request_to_thumb_size="true"
                                :show_related_time="should_show_related_time(item)" :sort_time_type="sort_time_type"
                                :semantic_location="semantic_locations?.[item.id]"
                                :enable_dialog="enable_dialog" :height="kyou_height.valueOf()"
                                :show_attached_tags="application_config.show_tags_in_list" :show_attached_texts="false"
                                :show_attached_notifications="false" @focused_kyou="onFocusedKyou"
                                @clicked_kyou="onClickedKyou" v-on="crudRelayHandlers" />
                        </div>
                    </template>
                </v-virtual-scroll>
                <!-- 末尾の余白。右下の＋ボタン（下から60px・高さ50px）が最後の1件に重なって読めず押せないので、
                     最後まで送ったときにボタンの上まで持ち上がるようにする。renderless の v-virtual-scroll は
                     この div を外枠として使うので、行の後ろに置けばスクロールの量にだけ足される -->
                <div class="kyou_list_view_bottom_spacer"></div>
            </div>
            <v-virtual-scroll v-if="query.is_image_only" :id="query.query_id.concat('_kyou_image_list_view')"
                class="kyou_list_view_image" :items="match_kyous_for_image" :item-height="kyou_height_px"
                :height="list_height.valueOf() - footer_height.valueOf()"
                :width="(200 * application_config.rykv_image_list_column_number.valueOf()) + 8"
                @scrollend.prevent="onScrollEnd" ref="kyou_list_image_view">
                <template v-slot:default="{ item }">
                    <table>
                        <tbody>
                            <tr>
                                <td v-for="kyou in item" :key="kyou.id">
                                    <!-- 画像一覧のセルは 200x200 固定なので、参照先を埋め込むビュー(ReKyou/MiReKyou)は
                                         行と同じく詰めた表示にする必要がある。'100%' は is_row_height で行と判定されるので
                                         ここだけは意図的にパーセントを渡している (kyou-row-height.ts のコメント参照) -->
                                    <KyouView class="kyou_image_in_list" :application_config="application_config"
                                        :draggable="draggable" :key="kyou.id" :gkill_api="gkill_api" :highlight_targets="[]"
                                        :is_image_view="true" :kyou="kyou" :show_checkbox="false" :show_content_only="true"
                                        :show_mi_create_time="true" :show_mi_estimate_end_time="true"
                                        :show_mi_estimate_start_time="true" :show_mi_limit_time="true"
                                        :show_timeis_elapsed_time="true" :show_timeis_playing_end_button="true"
                                        :height="'100%'" :width="'100%'" :is_readonly_mi_check="true"
                                        :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
                                        :show_attached_timeis="false" :show_rep_name="true"
                                        :force_show_latest_kyou_info="force_show_latest_kyou_info" :show_update_time="false"
                                        :show_related_time="should_show_related_time(kyou)"
                                        :show_attached_tags="false" :show_attached_texts="false"
                                        :show_attached_notifications="false" :is_image_request_to_thumb_size="true"
                                        @focused_kyou="onFocusedKyou" @clicked_kyou="onClickedKyou"
                                        v-on="crudRelayHandlers" />
                                </td>
                            </tr>
                        </tbody>
                    </table>
                </template>
            </v-virtual-scroll>
        </v-card>
        <v-card v-if="show_footer" :class="footer_class" variant="text" :ripple="false" :link="false">
            <v-row no-gutters>
                <!-- 読み込み中は件数を出さない。列を空にしてから引くので普通は空だが、
                     行が残っている状態で読み込み中になっても途中の件数を見せない -->
                <v-col v-if="is_not_searched" cols="auto" class="py-3 text-grey">
                    {{ i18n.global.t('NOT_SEARCHED_YET_MESSAGE') }}
                </v-col>
                <v-col v-else-if="!has_loaded" cols="auto"
                    class="py-3 text-grey">
                    {{ i18n.global.t('LOADING_MESSAGE') }}
                </v-col>
                <v-col v-else-if="has_loaded && (!matched_kyous || matched_kyous.length === 0)" cols="auto"
                    class="py-3 text-grey">
                    {{ i18n.global.t('NO_RESULTS_MESSAGE') }}
                </v-col>
                <!-- 全件揃うまで件数を出さない。読み込み中は上の LOADING_MESSAGE のままにする。
                     途中の件数を「N件」として見せると最終件数と区別が付かない -->
                <v-col v-else-if="has_loaded && matched_kyous && matched_kyous.length" cols="auto" class="py-3">
                    {{ matched_kyous.length }}{{ i18n.global.t("N_COUNT_ITEMS_TITLE") }}
                </v-col>
                <v-spacer />

                <v-col cols="auto" class="pa-0">
                    <v-tooltip :text="i18n.global.t('TOOLTIP_RELOAD')">
                        <template v-slot:activator="{ props }">
                            <v-btn v-bind="props" class="rounded-sm mx-auto" icon @click.prevent="onRequestedSearch"
                                variant="text">
                                <v-icon>mdi-reload</v-icon>
                            </v-btn>
                        </template>
                    </v-tooltip>
                </v-col>

                <!-- 押すたびに並び順が切り替わる。アイコンとツールチップは今の並び順 -->
                <v-col cols="auto" class="pa-0" v-if="is_show_sort_button">
                    <v-tooltip :text="i18n.global.t(sort_button_display.title_key)">
                        <template v-slot:activator="{ props }">
                            <v-btn v-bind="props" class="rounded-sm mx-auto kyou_list_view_sort_button" icon
                                :aria-label="i18n.global.t(sort_button_display.title_key)"
                                @click.prevent="onRequestedChangeSortType" variant="text">
                                <v-icon>{{ sort_button_display.icon }}</v-icon>
                            </v-btn>
                        </template>
                    </v-tooltip>
                </v-col>

                <v-col cols="auto" class="pa-0" v-if="is_show_doc_image_toggle_button">
                    <v-tooltip :text="i18n.global.t('TOOLTIP_TOGGLE_IMAGE_VIEW')">
                        <template v-slot:activator="{ props }">
                            <v-btn v-bind="props" class="rounded-sm mx-auto" icon
                                @click.prevent="onRequestedChangeImageOnly" variant="text">
                                <v-icon v-show="!query.is_image_only">mdi-file-document-outline</v-icon>
                                <v-icon v-show="query.is_image_only">mdi-image</v-icon>
                            </v-btn>
                        </template>
                    </v-tooltip>
                </v-col>

                <v-col cols="auto" class="pa-0" v-if="is_show_arrow_button">
                    <v-tooltip :text="i18n.global.t('TOOLTIP_TOGGLE_FOCUS_DIRECTION')">
                        <template v-slot:activator="{ props }">
                            <v-btn v-bind="props" class="rounded-sm mx-auto" icon variant="text"
                                @click.prevent="onRequestedChangeFocusKyou">
                                <v-icon v-show="!query.is_focus_kyou_in_list_view">mdi-arrow-down</v-icon>
                                <v-icon v-show="query.is_focus_kyou_in_list_view">mdi-arrow-right</v-icon>
                            </v-btn>
                        </template>
                    </v-tooltip>
                </v-col>

                <v-col cols="auto" class="pa-0">
                    <v-tooltip :text="i18n.global.t('TOOLTIP_CLOSE_COLUMN')">
                        <template v-slot:activator="{ props }">
                            <v-btn v-bind="props" class="rounded-sm mx-auto" icon
                                @click.prevent="onRequestedCloseColumn" :disabled="!closable" variant="text">
                                <v-icon v-show="closable">mdi-close</v-icon>
                            </v-btn>
                        </template>
                    </v-tooltip>
                </v-col>
            </v-row>
        </v-card>
    </v-card>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import type { KyouListViewEmits } from './kyou-list-view-emits'
import type { KyouListViewProps } from './kyou-list-view-props'
import KyouView from './kyou-view.vue'
import { useKyouListView } from '@/classes/use-kyou-list-view'

const props = defineProps<KyouListViewProps>()
const emits = defineEmits<KyouListViewEmits>()

const {
    // Template refs
    kyou_list_view,
    kyou_list_image_view,

    // State
    match_kyous_for_image,
    is_loading,
    has_loaded,
    is_not_searched,

    // Computed
    kyou_height_px,
    footer_height,
    footer_class,
    sort_button_display,
    sort_time_type,

    // Business logic
    should_show_related_time,

    // Exposed methods
    scroll_to,
    scroll_to_kyou,
    scroll_to_time,
    set_loading,
    get_is_loading,
    get_query_id,

    // Template event handlers
    onScrollEnd,
    onClickedListView,
    onFocusedKyou,
    onClickedKyou,
    onRequestedSearch,
    onRequestedChangeImageOnly,
    onRequestedChangeFocusKyou,
    onRequestedChangeSortType,
    onRequestedCloseColumn,

    // Event relay objects
    crudRelayHandlers,
} = useKyouListView({ props, emits })

defineExpose({ scroll_to, scroll_to_kyou, scroll_to_time, set_loading, get_is_loading, get_query_id })
</script>

<style lang="css" scoped>
.kyou_in_list {
    overflow-y: hidden !important;
    overflow-x: hidden !important;
    max-width: 100%;
    height: v-bind(kyou_height_px) !important;
    min-height: v-bind(kyou_height_px) !important;
    max-height: v-bind(kyou_height_px) !important;
    border-top: 1px solid silver;
}

.kyou_image_in_list {
    height: 200px;
    width: 200px;
}

/* コンテナ自身にも塗らないと、子要素が覆っていない余白(v-cardの角丸や
   行が埋めきらない領域)から地の色が透ける。ダークテーマだと黒く見える */
.focused_list,
.focused_list>* {
    background-color: rgb(var(--v-theme-background-focused));
}

/* リスト内ではURLogのURL・タイトルは折り返さず1行ellipsis表示にする (説明は折り返しのまま) */
:deep(.urlog_url),
:deep(.urlog_title) {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

/* リスト内ではタグも折り返さず1行ellipsis表示にする。
   行は高さ固定でoverflow:hiddenなので、タグが2行になるとその分だけ本文が下へ押し出されて
   表示されず、内容が読めなくなる。全文はKyou詳細ペイン / Kyouダイアログで読める */
:deep(.kyou_attached_tags) {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}
</style>
<style lang="css" scoped>
.kyou_list_view_card_wrap .kyou_list_view_card {
    overflow-y: hidden;
}

.kyou_list_view_card_wrap .kyou_list_view {
    max-width: 100vw;
    overflow-x: hidden !important;
}

.kyou_list_view_bottom_spacer {
    height: 64px;
}

.kyou_list_view_card_wrap .kyou_list_view {
    display: block;
    flex: 1 1 auto;
    overflow-y: auto;
    position: relative;
}
</style>
