<template>
    <v-card variant="flat">
        <v-overlay v-model="is_loading" class="align-center justify-center" persistent>
            <v-card class="pa-4 text-center" role="status">
                <v-progress-circular indeterminate color="primary" />
                <div class="pt-2">{{ i18n.global.t("NOW_LOADING_MESSAGE") }}</div>
            </v-card>
        </v-overlay>
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("APPLICATION_CONFIG_TITLE") }}</span>
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-btn dark color="primary" v-if="cloned_application_config.account_is_admin"
                        @click="show_server_config_dialog()">{{ i18n.global.t("SERVER_CONFIG_TITLE") }}</v-btn>
                </v-col>
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-btn dark color="primary" @click="reload_repositories(false)"
                        v-long-press="() => reload_repositories(true)">{{ i18n.global.t("RELOAD_TITLE")
                        }}</v-btn>
                </v-col>
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-tooltip :text="i18n.global.t('LOGOUT_TITLE')">
                        <template v-slot:activator="{ props }">
                            <v-btn v-bind="props" icon="mdi-logout" variant="text" density="comfortable"
                                :aria-label="i18n.global.t('LOGOUT_TITLE')"
                                @click="() => logout(false)" v-long-press="() => logout(true)" />
                        </template>
                    </v-tooltip>
                </v-col>
            </v-row>
        </v-card-title>
        <v-card variant="flat">
            <table>
                <tbody>
                    <tr>
                        <td>
                            {{ i18n.global.t("LOCALE_TITLE") }}
                        </td>
                        <td>
                            <v-row class="pa-0 ma-0">
                                <v-col class="pa-0 ma-0">
                                    <v-select class="select" v-model="locale_name" :items="[
                                        { locale_title: i18n.global.t('LOCALE_JA_TITLE'), locale_name: 'ja' },
                                        { locale_title: i18n.global.t('LOCALE_EN_TITLE'), locale_name: 'en' },
                                        { locale_title: i18n.global.t('LOCALE_ZH_TITLE'), locale_name: 'zh' },
                                        { locale_title: i18n.global.t('LOCALE_KO_TITLE'), locale_name: 'ko' },
                                        { locale_title: i18n.global.t('LOCALE_ES_TITLE'), locale_name: 'es' },
                                        { locale_title: i18n.global.t('LOCALE_FR_TITLE'), locale_name: 'fr' },
                                        { locale_title: i18n.global.t('LOCALE_DE_TITLE'), locale_name: 'de' },
                                    ]" item-title="locale_title" item-value="locale_name" />
                                </v-col>
                            </v-row>
                        </td>
                    </tr>
                </tbody>
            </table>
            <table>
                <tbody>
                    <tr>
                        <td>
                            <v-checkbox v-model="use_dark_theme" hide-detail :label="i18n.global.t('DARK_THEME_TITLE')" />
                        </td>
                    </tr>
                    <tr>
                        <td>
                            <v-checkbox v-model="rykv_hot_reload" hide-detail :label="i18n.global.t('HOT_RELOAD_TITLE')" />
                        </td>
                    </tr>
                    <tr>
                        <td>
                            <v-checkbox v-model="show_tags_in_list" hide-detail
                                :label="i18n.global.t('SHOW_TAGS_IN_LIST')" />
                        </td>
                    </tr>
                    <tr>
                        <td>
                            <v-checkbox v-model="is_show_share_footer" hide-detail
                                :label="i18n.global.t('SHOW_SHARE_FOOTER')" />
                        </td>
                    </tr>
                </tbody>
            </table>
            <table>
                <tbody>
                    <tr>
                        <td>
                            <v-checkbox v-model="is_checked_use_rykv_period" hide-detail>
                                <template v-slot:label>
                                    <v-tooltip :text="i18n.global.t('TOOLTIP_RYKV_DEFAULT_PERIOD')" max-width="360">
                                        <template v-slot:activator="{ props }">
                                            <span v-bind="props">{{ i18n.global.t("RYKV_DEFAULT_PERIOD_TITLE") }}</span>
                                        </template>
                                    </v-tooltip>
                                </template>
                            </v-checkbox>
                        </td>
                        <td v-show="rykv_default_period !== -1">
                            <v-text-field type="number" min="-1" v-model="rykv_default_period" />
                        </td>
                    </tr>
                    <tr v-if="cloned_application_config.is_semantic_search_available">
                        <td>
                            {{ i18n.global.t("SEMANTIC_MIN_SCORE_TITLE") }}
                        </td>
                        <td>
                            <v-text-field class="application_config_semantic_min_score" type="number" min="-1" max="1"
                                step="0.01" v-model="semantic_min_score_text" persistent-placeholder
                                :placeholder="cloned_application_config.default_semantic_min_score.toString()" />
                        </td>
                    </tr>
                    <tr v-if="cloned_application_config.is_semantic_search_available">
                        <td colspan="2">
                            <SemanticStatusView :application_config="application_config" :gkill_api="gkill_api"
                                @received_errors="(errors: Array<GkillError>) => emits('received_errors', errors)" />
                        </td>
                    </tr>
                    <tr>
                        <td>
                            <v-tooltip :text="i18n.global.t('TOOLTIP_DISPLAY_MODE')" max-width="360">
                                <template v-slot:activator="{ props }">
                                    <span v-bind="props">{{ i18n.global.t("DISPLAY_MODE_TITLE") }}</span>
                                </template>
                            </v-tooltip>
                        </td>
                        <td>
                            <v-row class="pa-0 ma-0">
                                <v-col class="pa-0 ma-0">
                                    <v-select class="select application_config_display_mode" v-model="display_mode"
                                        :items="display_modes" item-title="title" item-value="value" />
                                </v-col>
                            </v-row>
                        </td>
                    </tr>
                    <!-- シンプル表示のデフォルトの画面は記録ビューで決まっているので、詳細表示のときだけ選ばせる -->
                    <tr v-show="display_mode === 'detail'">
                        <td>
                            <v-tooltip :text="i18n.global.t('TOOLTIP_DEFAULT_VIEW')" max-width="360">
                                <template v-slot:activator="{ props }">
                                    <span v-bind="props">{{ i18n.global.t("DEFAULT_VIEW_TITLE") }}</span>
                                </template>
                            </v-tooltip>
                        </td>
                        <td>
                            <v-row class="pa-0 ma-0">
                                <v-col class="pa-0 ma-0">
                                    <v-select class="select" v-model="default_page" :items="pages" item-title="app_name"
                                        item-value="page_name" />
                                </v-col>
                            </v-row>
                        </td>
                    </tr>
                    <tr>
                        <td>
                            {{ i18n.global.t("RYKV_IMAGE_LIST_COLUMN_NUMBER_TITLE") }}
                        </td>
                        <td>
                            <v-text-field type="number" min="1" max="10" v-model="rykv_image_list_column_number" />
                        </td>
                    </tr>
                    <tr>
                        <td>
                            {{ i18n.global.t("MI_DEFAULT_BOARD_NAME_TITLE") }}
                        </td>
                        <td>
                            <v-row class="pa-0 ma-0">
                                <v-col class="pa-0 ma-0">
                                    <v-select class="select" v-model="mi_default_board" :items="mi_board_names" />
                                </v-col>
                                <v-col class="pa-0 ma-0 pt-2">
                                    <v-btn color="primary" @click="show_new_board_name_dialog()" icon="mdi-plus" dark
                                        size="small"></v-btn>
                                </v-col>
                            </v-row>
                        </td>
                    </tr>

                    <tr>
                        <td>
                            <v-tooltip :text="i18n.global.t('TOOLTIP_URLOG_BOOKMARKLET')" max-width="360">
                                <template v-slot:activator="{ props }">
                                    <span v-bind="props">{{ i18n.global.t("URLOG_BOOKMARKLET_ADDRESS_TITLE") }}</span>
                                </template>
                            </v-tooltip>
                        </td>
                        <td>
                            <v-text-field v-model="urlog_bookmarklet" readonly
                                @focus="$event.target.select()"></v-text-field>
                        </td>
                    </tr>
                    <tr>
                        <td>
                            {{ i18n.global.t("GOOGLE_MAP_API_KEY_TITLE") }}
                        </td>
                        <td>
                            <v-text-field v-model="google_map_api_key"></v-text-field>
                        </td>
                    </tr>
                </tbody>
            </table>
            <table>
                <tbody>
                    <tr>
                        <td>
                            <v-btn dark color="primary" @click="show_edit_tag_dialog">{{
                                i18n.global.t("EDIT_TAG_STRUCT_TITLE")
                            }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_rep_dialog">{{
                                i18n.global.t("EDIT_REP_STRUCT_TITLE")
                            }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_device_dialog">{{
                                i18n.global.t("EDIT_DEVICE_STRUCT_TITLE")
                            }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_rep_type_dialog">{{
                                i18n.global.t("EDIT_REP_TYPE_STRUCT_TITLE") }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_mi_board_dialog">{{
                                i18n.global.t("EDIT_MI_BOARD_STRUCT_TITLE") }}</v-btn>
                        </td>
                    </tr>
                    <tr>
                        <td>
                            <v-btn dark color="primary" @click="show_edit_kftl_template_dialog">{{
                                i18n.global.t("EDIT_KFTL_TEMPLATE_STRUCT_TITLE") }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_dnote_dialog">{{
                                i18n.global.t("EDIT_DNOTE_TITLE") }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_ryuu_dialog">{{
                                i18n.global.t("EDIT_RYUU_TITLE") }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_saved_find_query_dialog">{{
                                i18n.global.t("EDIT_SAVED_FIND_QUERY_TITLE") }}</v-btn>
                            <v-btn dark color="primary" @click="show_manage_skill_list_dialog">{{
                                i18n.global.t("SKILL_LIST_TITLE") }}</v-btn>
                        </td>
                    </tr>
                </tbody>
            </table>
            <a href="https://github.com/mt3hr/gkill" style="color:inherit;text-decoration:none;" target="_blank">
                <p class="gkill_version_info">gkill v-{{ application_config.version }} ({{
                    application_config.build_time.toLocaleString()
                    }})</p>
                <p class="gkill_version_info">{{ application_config.commit_hash }}</p>
            </a>
        </v-card>
        <v-card-action>
            <!-- 子の画面の「適用」はこの画面に溜まるだけで、まだ保存されていない -->
            <div v-if="has_pending_child_edits" class="application_config_unsaved pa-2 bg-warning" role="status">
                {{ i18n.global.t("UNSAVED_APPLICATION_CONFIG_MESSAGE") }}
            </div>
            <v-row class="pa-0 ma-0 flex-row-reverse gkill-dialog-actions">
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-btn dark @click="update_application_config" color="primary">{{ i18n.global.t("APPLY_TITLE")
                    }}</v-btn>
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-btn dark color="secondary" @click="emits('requested_close_dialog')">{{
                        i18n.global.t("CANCEL_TITLE")
                    }}</v-btn>
                </v-col>
            </v-row>
        </v-card-action>
        <!-- 子の requested_reload_application_config は意図的に無視する。
             設定画面は cloned_application_config を編集していて、途中で props から
             読み直すと未適用の編集が消えるため。送信は「適用」1箇所に閉じている -->
        <EditDeviceStructDialog :application_config="cloned_application_config" :folder_name="''" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_device_struct="(data: DeviceStructElementData) => onRequestedApplyDeviceStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_device_struct_dialog" />
        <EditKFTLTemplateDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_kftl_template_struct="(data: KFTLTemplateElementData) => onRequestedApplyKftlTemplateStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_kftl_template_dialog" />
        <EditRepStructDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_rep_struct="(data: RepStructElementData) => onRequestedApplyRepStruct(data)"
            @requested_reload_application_config="() => { }"
            ref="edit_rep_struct_dialog" />
        <EditRepTypeStructDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_rep_type_struct="(data: RepTypeStructElementData) => onRequestedApplyRepTypeStruct(data)"
            @requested_reload_application_config="() => { }"
            ref="edit_rep_type_struct_dialog" />
        <EditTagStructDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_tag_struct="(data: TagStructElementData) => onRequestedApplyTagStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_tag_struct_dialog" />
        <EditMiBoardStructDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_mi_board_struct="(data: MiBoardStructElementData) => onRequestedApplyMiBoardStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_mi_board_struct_dialog" />
        <EditDnoteDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_dnote="(data: DnoteData) => onRequestedApplyDnote(data)"
            @requested_reload_application_config="() => { }" ref="edit_dnote_dialog" />
        <EditRyuuDialog :app_content_height="app_content_height"
            :app_content_width="app_content_width" :application_config="cloned_application_config"
            :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_ryuu_struct="(data: RyuuData) => onRequestedApplyRyuuStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_ryuu_dialog" />
        <EditSavedFindQueryDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_saved_find_query_struct="(data: SavedFindQueryData) => onRequestedApplySavedFindQueryStruct(data)"
            @requested_apply_dashboard_struct="(data: DashboardData) => onRequestedApplyDashboardStruct(data)"
            @requested_apply_playing_timeis="(data: PlayingTimeIsData) => onRequestedApplyPlayingTimeIs(data)"
            @requested_reload_application_config="() => { }" ref="edit_saved_find_query_dialog" />
        <NewBoardNameDialog :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @setted_new_board_name="(board_name: string) => update_board_name(board_name)"
            ref="new_board_name_dialog" />
        <ServerConfigDialog :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            ref="server_config_dialog" />
        <ManageSkillListDialog :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            ref="manage_skill_list_dialog" />
    </v-card>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'

import type { GkillError } from '@/classes/api/gkill-error'
import SemanticStatusView from './semantic-status-view.vue'
import EditDeviceStructDialog from '../dialogs/edit-device-struct-dialog.vue'
import EditKFTLTemplateDialog from '../dialogs/edit-kftl-template-struct-dialog.vue'
import EditRepStructDialog from '../dialogs/edit-rep-struct-dialog.vue'
import EditRepTypeStructDialog from '../dialogs/edit-rep-type-struct-dialog.vue'
import EditTagStructDialog from '../dialogs/edit-tag-struct-dialog.vue'
import EditMiBoardStructDialog from '../dialogs/edit-mi-board-struct-dialog.vue'
import EditDnoteDialog from '../dialogs/edit-dnote-dialog.vue'
import NewBoardNameDialog from '../dialogs/new-board-name-dialog.vue'
import ServerConfigDialog from '../dialogs/server-config-dialog.vue'
import ManageSkillListDialog from '../dialogs/manage-skill-list-dialog.vue'
import EditRyuuDialog from '../dialogs/edit-ryuu-dialog.vue'
import EditSavedFindQueryDialog from '../dialogs/edit-saved-find-query-dialog.vue'

import type { ApplicationConfigViewEmits } from './application-config-view-emits'
import type { ApplicationConfigViewProps } from './application-config-view-props'
import { useApplicationConfigView } from '@/classes/use-application-config-view'
import type { DeviceStructElementData } from "@/classes/datas/config/device-struct-element-data"
import type { KFTLTemplateElementData } from "@/classes/datas/kftl-template-element-data"
import type { RepStructElementData } from "@/classes/datas/config/rep-struct-element-data"
import type { RepTypeStructElementData } from "@/classes/datas/config/rep-type-struct-element-data"
import type { TagStructElementData } from "@/classes/datas/config/tag-struct-element-data"
import type { MiBoardStructElementData } from "@/classes/datas/config/mi-board-struct-element-data"
type DnoteData = Array<Record<string, unknown>>
type RyuuData = Array<Record<string, unknown>>
type DashboardData = Record<string, unknown>
type PlayingTimeIsData = Record<string, unknown>
type SavedFindQueryData = Record<string, unknown>

const props = defineProps<ApplicationConfigViewProps>()
const emits = defineEmits<ApplicationConfigViewEmits>()

const {
    // Template refs
    new_board_name_dialog,
    edit_device_struct_dialog,
    edit_rep_struct_dialog,
    edit_rep_type_struct_dialog,
    edit_tag_struct_dialog,
    edit_mi_board_struct_dialog,
    edit_kftl_template_dialog,
    edit_dnote_dialog,
    edit_ryuu_dialog,
    edit_saved_find_query_dialog,
    server_config_dialog,
    manage_skill_list_dialog,

    // State
    is_loading,
    has_pending_child_edits,
    cloned_application_config,
    locale_name,
    google_map_api_key,
    rykv_image_list_column_number,
    rykv_hot_reload,
    show_tags_in_list,
    mi_default_board,
    mi_board_names,
    rykv_default_period,
    semantic_min_score_text,
    is_checked_use_rykv_period,
    use_dark_theme,
    is_show_share_footer,
    default_page,
    pages,
    display_mode,
    display_modes,

    // Computed
    urlog_bookmarklet,

    // Business logic
    reload_cloned_application_config,
    cancel_pending_changes,
    update_application_config,
    logout,
    reload_repositories,

    // Dialog show methods
    show_edit_device_dialog,
    show_edit_rep_dialog,
    show_edit_tag_dialog,
    show_edit_rep_type_dialog,
    show_edit_mi_board_dialog,
    show_edit_kftl_template_dialog,
    show_edit_dnote_dialog,
    show_edit_ryuu_dialog,
    show_edit_saved_find_query_dialog,
    show_new_board_name_dialog,
    show_server_config_dialog,
    show_manage_skill_list_dialog,

    // Event handlers
    update_board_name,
    onRequestedApplyDeviceStruct,
    onRequestedApplyKftlTemplateStruct,
    onRequestedApplyRepStruct,
    onRequestedApplyRepTypeStruct,
    onRequestedApplyTagStruct,
    onRequestedApplyMiBoardStruct,
    onRequestedApplyDnote,
    onRequestedApplyRyuuStruct,
    onRequestedApplyDashboardStruct,
    onRequestedApplyPlayingTimeIs,
    onRequestedApplySavedFindQueryStruct,

    // Event relay objects
    errorMessageRelayHandlers,
} = useApplicationConfigView({ props, emits })

defineExpose({ reload_cloned_application_config, cancel_pending_changes })
</script>
<style lang="css" scoped>
.gkill_version_info {
    text-align: right;
    font-size: x-small;
    margin: 0px;
}
</style>
