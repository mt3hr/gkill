<template>
    <!-- 記録ビュー。**rykv の列の処理（rykv-columns-view）を使わない別実装**（ADR-0423）。
         1列の一覧・ワードと記録分類とタグだけのサイドバー・カレンダー・記録を足すボタンだけを持つ。
         画面切替メニューは持たない（詳細表示との行き来は設定画面だけ）。ポートにも載せない。
         data-gkill-view-ready は E2E の準備完了待ちが見る。真偽値をそのまま bind すると
         false で属性ごと消えるので、文字列にして渡す -->
    <div class="simple_record_view_wrap" ref="simple_record_view_root"
        :data-gkill-view-ready="is_view_ready ? 'true' : 'false'">
        <v-app-bar :height="app_title_bar_height.valueOf()" class="app_bar" color="primary" app flat>
            <v-tooltip :text="i18n.global.t('TOOLTIP_TOGGLE_SIDEBAR')">
                <template v-slot:activator="{ props: tooltip_props }">
                    <v-app-bar-nav-icon v-bind="tooltip_props" @click.stop="toggle_drawer()" :disabled="!inited" />
                </template>
            </v-tooltip>
            <!-- v-toolbar-title は自分で残りの幅へ伸びる（flex: 1）。v-spacer を並べると幅を半分ずつ分け合い、
                 スマホの幅で画面名が切れる -->
            <v-toolbar-title>{{ i18n.global.t('SIMPLE_RECORD_VIEW_APP_NAME') }}</v-toolbar-title>
            <!-- rykv のアプリバーの切替のうちカレンダーだけ（詳細・集計・地図は持たない）。
                 詳細表示（rykv）への導線はここに置かず、設定画面（シンプル）に置く -->
            <v-tooltip :text="i18n.global.t('TOOLTIP_TOGGLE_CALENDAR')">
                <template v-slot:activator="{ props: tooltip_props }">
                    <v-btn v-bind="tooltip_props" icon class="simple_record_view_calendar_button"
                        :disabled="!inited" @click="toggle_kyou_count_calendar()">
                        <v-icon>mdi-calendar</v-icon>
                    </v-btn>
                </template>
            </v-tooltip>
            <v-divider vertical />
            <v-tooltip :text="i18n.global.t('TOOLTIP_HELP')">
                <template v-slot:activator="{ props: tooltip_props }">
                    <v-btn v-bind="tooltip_props" icon="mdi-help-circle-outline" @click="show_help_dialog()" />
                </template>
            </v-tooltip>
            <v-tooltip :text="i18n.global.t('TOOLTIP_SETTINGS')">
                <template v-slot:activator="{ props: tooltip_props }">
                    <v-btn v-bind="tooltip_props" icon="mdi-cog" :disabled="!application_config.is_loaded"
                        @click="emits('requested_show_application_config_dialog')" />
                </template>
            </v-tooltip>
        </v-app-bar>
        <v-navigation-drawer v-model="drawer" app :height="app_content_height" :mobile="drawer_mode_is_mobile"
            :width="sidebar_width">
            <SimpleRecordViewQuerySidebar v-if="inited" :application_config="application_config"
                :gkill_api="gkill_api" :app_content_height="app_content_height"
                @requested_search="onRequestedSearch" ref="query_sidebar"
                @received_errors="(errors: GkillError[]) => emits('received_errors', errors)"
                @received_messages="(messages: GkillMessage[]) => emits('received_messages', messages)" />
        </v-navigation-drawer>
        <v-main class="main">
            <div class="overlay_target">
                <v-overlay v-model="is_loading" class="align-center justify-center" persistent contained>
                    <!-- 設定が取れないと is_loaded が立たず初期化が一度も走らない。
                         スピナーのままにすると永久に固まるので、再試行の導線を出す -->
                    <div v-if="application_config_load_failed" class="text-center">
                        <div class="mb-2">{{ i18n.global.t('FAILED_GET_APPLICATION_CONFIG_MESSAGE') }}</div>
                        <v-btn color="primary" @click="emits('requested_reload_application_config')">
                            {{ i18n.global.t('RELOAD_TITLE') }}
                        </v-btn>
                    </div>
                    <v-progress-circular v-else indeterminate color="primary" />
                </v-overlay>
            </div>
            <!-- 一覧とカレンダーを横に並べる（rykv の列の表と同じ並べ方）。スマホの幅では1枚ずつ横に送る -->
            <div class="simple_record_view_scroll" :class="drawer_mode_is_mobile ? 'scroll_snap_container' : ''">
                <table class="simple_record_view_table">
                    <tbody>
                        <tr>
                            <td valign="top" :class="drawer_mode_is_mobile ? 'scroll_snap_area' : ''">
                                <!-- 一覧の下の矢印（「クリックされた時期までスクロール」）は出さない。rykv では、入れた列を
                                     ほかの列・詳細・地図で押した記録の時期まで送る切り替えだが、ここは一覧が1本だけで、
                                     カレンダーは矢印が無くても一覧を送る。出すと押しても何も起きないボタンになる（mi も出さない） -->
                                <KyouListView :query="querys[0]" :matched_kyous="match_kyous_list[0]"
                                    :is_focused_list="true" :list_height="list_height" :kyou_height="180"
                                    :width="list_width" :show_footer="true" :show_checkbox="false" :closable="false"
                                    :is_readonly_mi_check="false" :enable_context_menu="true" :enable_dialog="true"
                                    :show_content_only="false" :show_timeis_playing_end_button="true"
                                    :is_show_doc_image_toggle_button="false" :is_show_arrow_button="false"
                                    :force_show_latest_kyou_info="true" :show_rep_name="false"
                                    :application_config="application_config" :gkill_api="gkill_api"
                                    v-on="simpleRecordViewHandlers" @requested_search="search()"
                                    ref="kyou_list_view" />
                            </td>
                            <!-- rykv と同じく v-show で隠す（閉じても月の位置を覚えておく）。中身の取得と描画は
                                 is_active が立つまで走らない -->
                            <td valign="top" v-show="is_show_kyou_count_calendar"
                                class="simple_record_view_calendar_area"
                                :class="drawer_mode_is_mobile ? 'scroll_snap_area' : ''"
                                ref="kyou_count_calendar_area">
                                <KyouCountCalendar :application_config="application_config" :gkill_api="gkill_api"
                                    :kyous="match_kyous_list[0]" :for_mi="false"
                                    :is_active="is_show_kyou_count_calendar" :enable_calendar_view="true"
                                    :app_content_height="app_content_height" :app_content_width="app_content_width"
                                    @requested_focus_time="(date: Date) => onCalendarRequestedFocusTime(date)"
                                    @requested_scroll_to_kyou="(kyou: Kyou) => onCalendarRequestedScrollToKyou(kyou)"
                                    @requested_open_rykv_dialog="(kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload) => open_rykv_dialog(kind, kyou, payload)"
                                    @received_errors="(errors: GkillError[]) => emits('received_errors', errors)" />
                            </td>
                        </tr>
                    </tbody>
                </table>
            </div>
            <v-avatar :style="floating_action_button_style()" color="primary" class="position-fixed">
                <v-menu transition="slide-x-transition">
                    <template v-slot:activator="{ props: menu_props }">
                        <v-btn color="white" icon="mdi-plus" variant="text" v-long-press="() => show_kftl_dialog()"
                            v-bind="menu_props" />
                    </template>
                    <v-list>
                        <v-list-item @click="show_kftl_dialog()">
                            <v-list-item-title>{{ i18n.global.t("KFTL_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_mkfl_dialog()">
                            <v-list-item-title>{{ i18n.global.t("MKFL_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_add_kc_dialog()">
                            <v-list-item-title>{{ i18n.global.t("KC_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_urlog_dialog()">
                            <v-list-item-title>{{ i18n.global.t("URLOG_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_timeis_dialog()">
                            <v-list-item-title>{{ i18n.global.t("TIMEIS_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_mi_dialog()">
                            <v-list-item-title>{{ i18n.global.t("MI_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_nlog_dialog()">
                            <v-list-item-title>{{ i18n.global.t("NLOG_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_lantana_dialog()">
                            <v-list-item-title>{{ i18n.global.t("LANTANA_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_upload_file_dialog()">
                            <v-list-item-title>{{ i18n.global.t("UPLOAD_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                        <v-list-item @click="show_save_clipboard_to_file_dialog()">
                            <v-list-item-title>{{ i18n.global.t("SAVE_CLIPBOARD_TO_FILE_APP_NAME") }}</v-list-item-title>
                        </v-list-item>
                    </v-list>
                </v-menu>
            </v-avatar>
            <!-- 追加系のダイアログ。保存した記録は再検索せず一覧へ挿入するので、
                 emit は必ず simpleRecordViewHandlers へ渡す（渡さないと追加した記録が一覧に出ない） -->
            <AddKCDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
                :kyou="new Kyou()" :enable_context_menu="true" :enable_dialog="true"
                v-on="simpleRecordViewHandlers" ref="add_kc_dialog" />
            <AddTimeIsDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
                :kyou="new Kyou()" :enable_context_menu="true" :enable_dialog="true"
                v-on="simpleRecordViewHandlers" ref="add_timeis_dialog" />
            <AddLantanaDialog :application_config="application_config" :gkill_api="gkill_api"
                :highlight_targets="[]" :kyou="new Kyou()" :enable_context_menu="true" :enable_dialog="true"
                v-on="simpleRecordViewHandlers" ref="add_lantana_dialog" />
            <AddUrlogDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
                :kyou="new Kyou()" :enable_context_menu="true" :enable_dialog="true"
                v-on="simpleRecordViewHandlers" ref="add_urlog_dialog" />
            <AddMiDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
                :kyou="new Kyou()" :enable_context_menu="true" :enable_dialog="true"
                v-on="simpleRecordViewHandlers" ref="add_mi_dialog" />
            <AddNlogDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
                :kyou="new Kyou()" :enable_context_menu="true" :enable_dialog="true"
                v-on="simpleRecordViewHandlers" ref="add_nlog_dialog" />
            <KFTLDialogHost :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
                :kyou="new Kyou()" :app_content_height="app_content_height" :enable_context_menu="true"
                :enable_dialog="true" :app_content_width="app_content_width"
                v-on="simpleRecordViewHandlers" @saved_kyou_by_kftl="onSavedKyouByKftl"
                ref="kftl_dialog" />
            <mkflDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
                :kyou="new Kyou()" :app_content_height="app_content_height" :enable_context_menu="true"
                :enable_dialog="true" :app_content_width="app_content_width"
                v-on="simpleRecordViewHandlers" @saved_kyou_by_kftl="onSavedKyouByKftl"
                ref="mkfl_dialog" />
            <UploadFileDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
                :application_config="application_config" :gkill_api="gkill_api"
                v-on="simpleRecordViewHandlers" ref="upload_file_dialog" />
            <SaveClipboardToFileDialog :app_content_height="app_content_height"
                :app_content_width="app_content_width" :application_config="application_config"
                :gkill_api="gkill_api" v-on="simpleRecordViewHandlers" ref="save_clipboard_to_file_dialog" />
            <RykvDialogHost :application_config="application_config" :gkill_api="gkill_api" :dialogs="opened_dialogs"
                :enable_context_menu="true" :enable_dialog="true" v-on="simpleRecordViewHandlers" />
            <HelpDialog screen_name="simple-record-view" ref="help_dialog" />
        </v-main>
    </div>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import { Kyou } from '@/classes/datas/kyou'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import KyouListView from './kyou-list-view.vue'
import KyouCountCalendar from './kyou-count-calendar.vue'
import type { RykvDialogKind, RykvDialogPayload } from './rykv-dialog-kind'
import RykvDialogHost from './rykv-dialog-host.vue'
import KFTLDialogHost from './kftl-dialog-host.vue'
import SimpleRecordViewQuerySidebar from './simple-record-view-query-sidebar.vue'
import HelpDialog from '../dialogs/help-dialog.vue'
import AddKCDialog from '../dialogs/add-kc-dialog.vue'
import AddTimeIsDialog from '../dialogs/add-time-is-dialog.vue'
import AddLantanaDialog from '../dialogs/add-lantana-dialog.vue'
import AddUrlogDialog from '../dialogs/add-ur-log-dialog.vue'
import AddMiDialog from '../dialogs/add-mi-dialog.vue'
import AddNlogDialog from '../dialogs/add-nlog-dialog.vue'
import mkflDialog from '../dialogs/mkfl-dialog.vue'
import UploadFileDialog from '../dialogs/upload-file-dialog.vue'
import SaveClipboardToFileDialog from '../dialogs/save-clipboard-to-file-dialog.vue'
import type { SimpleRecordViewProps } from './simple-record-view-props'
import type { SimpleRecordViewEmits } from './simple-record-view-emits'
import { useSimpleRecordView } from '@/classes/use-simple-record-view'

const props = defineProps<SimpleRecordViewProps>()
const emits = defineEmits<SimpleRecordViewEmits>()

const {
    // Template refs
    simple_record_view_root,
    query_sidebar,
    kyou_list_view,
    add_mi_dialog,
    add_nlog_dialog,
    add_lantana_dialog,
    add_timeis_dialog,
    add_urlog_dialog,
    kftl_dialog,
    add_kc_dialog,
    mkfl_dialog,
    upload_file_dialog,
    save_clipboard_to_file_dialog,
    help_dialog,
    kyou_count_calendar_area,

    // State
    querys,
    match_kyous_list,
    opened_dialogs,
    is_loading,
    inited,
    drawer,
    is_show_kyou_count_calendar,

    // Computed
    drawer_mode_is_mobile,
    sidebar_width,
    list_width,
    list_height,
    is_view_ready,

    // Business logic
    search,

    // Template event handlers
    onRequestedSearch,
    toggle_kyou_count_calendar,
    onCalendarRequestedFocusTime,
    onCalendarRequestedScrollToKyou,
    open_rykv_dialog,
    toggle_drawer,
    onSavedKyouByKftl,

    // Dialog show methods
    show_kftl_dialog,
    show_add_kc_dialog,
    show_mkfl_dialog,
    show_timeis_dialog,
    show_mi_dialog,
    show_nlog_dialog,
    show_lantana_dialog,
    show_urlog_dialog,
    show_upload_file_dialog,
    show_save_clipboard_to_file_dialog,
    show_help_dialog,
    floating_action_button_style,

    // Event relay objects
    simpleRecordViewHandlers,

    // Style
    app_content_height_px,
} = useSimpleRecordView({ props, emits })
</script>
<style lang="css" scoped>
.overlay_target {
    z-index: -10000;
    position: absolute;
    min-height: v-bind(app_content_height_px);
}

.simple_record_view_wrap {
    overflow-x: hidden;
}

.simple_record_view_scroll {
    display: flex;
    /* はみ出したとき（カレンダーを開いた狭い PC 幅）に左端が切れないよう safe を付ける */
    justify-content: safe center;
    overflow-x: auto;
}

.simple_record_view_table {
    border-collapse: collapse;
}

.simple_record_view_calendar_area {
    background-color: rgb(var(--v-theme-background));
}

.scroll_snap_container {
    scroll-snap-type: x proximity;
    justify-content: flex-start;
    width: 100%;
}

.scroll_snap_area {
    scroll-snap-align: start;
}
</style>
