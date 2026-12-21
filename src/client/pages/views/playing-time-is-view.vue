<template>
    <!-- data-gkill-view-ready は E2E の待ち合わせ用。真偽値をそのまま bind すると
         Vue は false のとき属性ごと消すので、必ず文字列の三項で書く -->
    <div class="playing_timeis_view_wrap" ref="playing_timeis_root"
        :data-gkill-view-ready="is_view_ready ? 'true' : 'false'">
        <KyouListView :kyou_height="180" :width="timeis_kyou_list_view_width" :list_height="kyou_list_view_height"
            :show_timeis_playing_end_button="true" :application_config="application_config" :gkill_api="gkill_api"
            :matched_kyous="match_kyous_list" :query="query" :is_focused_list="true" :closable="false"
            :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog" :is_readonly_mi_check="false"
            :show_checkbox="true" :show_footer="true" :show_content_only="true" :show_rep_name="true"
            :force_show_latest_kyou_info="true" :is_show_doc_image_toggle_button="false" :is_show_arrow_button="false"
            v-on="{ ...crudRelayHandlers, ...reloadListRequestHandlers, ...rykvDialogRelayHandlers }"
            @requested_search="search(false)" ref="kyou_list_views" />
        <AddKCDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="crudRelayHandlers" ref="add_kc_dialog" />
        <AddTimeIsDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="{ ...crudRelayHandlers, ...dialogReloadRequestHandlers }" ref="add_timeis_dialog" />
        <AddLantanaDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="{ ...crudRelayHandlers, ...dialogReloadRequestHandlers }" ref="add_lantana_dialog" />
        <AddUrlogDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="{ ...crudRelayHandlers, ...dialogReloadRequestHandlers }" ref="add_urlog_dialog" />
        <AddMiDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="{ ...crudRelayHandlers, ...dialogReloadRequestHandlers }" ref="add_mi_dialog" />
        <AddNlogDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="{ ...crudRelayHandlers, ...dialogReloadRequestHandlers }" ref="add_nlog_dialog" />
        <KFTLDialogHost :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :app_content_height="app_content_height" :enable_context_menu="enable_context_menu"
            :enable_dialog="enable_dialog" :app_content_width="app_content_width"
            v-on="{ ...crudRelayHandlers, ...dialogReloadRequestHandlers }"
            @saved_kyou_by_kftl="(last_added_request_time: Date, tag_names: Array<string>) => emits('saved_kyou_by_kftl', last_added_request_time, tag_names)"
            ref="kftl_dialog" />
        <mkflDialog :application_config="application_config" :gkill_api="gkill_api" :highlight_targets="[]"
            :kyou="new Kyou()" :app_content_height="app_content_height" :enable_context_menu="enable_context_menu"
            :enable_dialog="enable_dialog" :app_content_width="app_content_width"
            v-on="{ ...crudRelayHandlers, ...dialogReloadRequestHandlers }"
            @saved_kyou_by_kftl="(last_added_request_time: Date, tag_names: Array<string>) => emits('saved_kyou_by_kftl', last_added_request_time, tag_names)"
            ref="mkfl_dialog" />
        <UploadFileDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="application_config" :gkill_api="gkill_api" v-on="crudRelayHandlers"
            ref="upload_file_dialog" />
        <SaveClipboardToFileDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="application_config" :gkill_api="gkill_api" v-on="crudRelayHandlers"
            ref="save_clipboard_to_file_dialog" />
        <RykvDialogHost :application_config="application_config" :gkill_api="gkill_api" :dialogs="opened_dialogs"
            :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            @closed="(id: string) => close_rykv_dialog(id)"
            v-on="{ ...crudRelayHandlers, ...reloadListRequestHandlers, ...rykvDialogRelayHandlers }" />
        <!-- 打刻メモ帳ダイアログやポート(rudbeckia)の中ではFABを出さない。
             .position-fixed は position: fixed なのでダイアログを抜けて画面右下に残り、
             呼び出し元のページのFABと重なる -->
        <v-avatar v-if="!is_hosted_in_dialog" :style="floating_action_button_style()" color="primary" class="position-fixed">
            <v-menu transition="slide-x-transition">
                <template v-slot:activator="{ props }">
                    <v-btn color="white" v-long-press="() => show_kftl_dialog()" icon="mdi-plus" variant="text"
                        v-bind="props" />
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
    </div>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import { Kyou } from '@/classes/datas/kyou'
import AddKCDialog from '../dialogs/add-kc-dialog.vue'
import AddMiDialog from '../dialogs/add-mi-dialog.vue'
import AddNlogDialog from '../dialogs/add-nlog-dialog.vue'
import KyouListView from './kyou-list-view.vue'
import KFTLDialogHost from './kftl-dialog-host.vue'
import mkflDialog from '../dialogs/mkfl-dialog.vue'
import AddLantanaDialog from '../dialogs/add-lantana-dialog.vue'
import AddTimeIsDialog from '../dialogs/add-time-is-dialog.vue'
import AddUrlogDialog from '../dialogs/add-ur-log-dialog.vue'
import UploadFileDialog from '../dialogs/upload-file-dialog.vue'
import SaveClipboardToFileDialog from '../dialogs/save-clipboard-to-file-dialog.vue'
import type { PlayingTimeIsViewProps } from './playing-time-is-view-props'
import type { PlayingTimeIsViewEmits } from './playing-time-is-view-emits'
import RykvDialogHost from './rykv-dialog-host.vue'
import { usePlayingTimeIsView } from '@/classes/use-playing-time-is-view'

const props = defineProps<PlayingTimeIsViewProps>()
const emits = defineEmits<PlayingTimeIsViewEmits>()

const {
    // Template refs
    playing_timeis_root,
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
    kyou_list_views,

    // State
    enable_context_menu,
    enable_dialog,
    opened_dialogs,
    query,
    match_kyous_list,

    // Computed
    kyou_list_view_height,
    timeis_kyou_list_view_width,
    is_view_ready,

    // Business logic
    reload_list,
    search,
    set_last_added_request_time,
    close_rykv_dialog,

    // Dialog show methods
    show_kftl_dialog,
    show_mkfl_dialog,
    show_add_kc_dialog,
    show_urlog_dialog,
    show_timeis_dialog,
    show_mi_dialog,
    show_nlog_dialog,
    show_lantana_dialog,
    show_upload_file_dialog,
    show_save_clipboard_to_file_dialog,
    floating_action_button_style,

    // Event relay objects
    crudRelayHandlers,
    reloadListRequestHandlers,
    dialogReloadRequestHandlers,
    rykvDialogRelayHandlers,
} = usePlayingTimeIsView({ props, emits })

defineExpose({ reload_list, set_last_added_request_time })
</script>
