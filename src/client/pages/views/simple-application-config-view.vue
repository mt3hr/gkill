<template>
    <!-- シンプル表示の設定画面（ADR-0423）。項目は絞るが、保存は詳細の設定画面と同じコンポーザブルで行う
         （use-simple-application-config-view.ts の doc コメント）。ログアウトは置かない -->
    <v-card variant="flat" class="simple_application_config_view">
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
                    <v-btn dark color="primary" @click="reload_repositories(false)"
                        v-long-press="() => reload_repositories(true)">{{ i18n.global.t("RELOAD_TITLE") }}</v-btn>
                </v-col>
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-btn dark color="primary" class="simple_application_config_switch_to_detail_view"
                        @click="onClickedSwitchToDetailView()">{{ i18n.global.t("SWITCH_TO_DETAIL_VIEW_TITLE") }}</v-btn>
                </v-col>
            </v-row>
        </v-card-title>
        <v-card variant="flat">
            <table>
                <tbody>
                    <tr>
                        <td>
                            <v-checkbox v-model="use_dark_theme" hide-details
                                :label="i18n.global.t('DARK_THEME_TITLE')" />
                        </td>
                    </tr>
                </tbody>
            </table>
            <table>
                <tbody>
                    <tr>
                        <td>
                            <v-btn dark color="primary" @click="show_edit_tag_dialog">{{
                                i18n.global.t("EDIT_TAG_STRUCT_TITLE") }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_rep_type_dialog">{{
                                i18n.global.t("EDIT_REP_TYPE_STRUCT_TITLE") }}</v-btn>
                            <v-btn dark color="primary" @click="show_edit_kftl_template_dialog">{{
                                i18n.global.t("EDIT_KFTL_TEMPLATE_STRUCT_TITLE") }}</v-btn>
                        </td>
                    </tr>
                </tbody>
            </table>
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
                        i18n.global.t("CANCEL_TITLE") }}</v-btn>
                </v-col>
            </v-row>
        </v-card-action>
        <!-- 子の requested_reload_application_config は意図的に無視する（詳細の設定画面と同じ理由。
             未適用の編集が消えるため。送信は「適用」1箇所に閉じている） -->
        <EditKFTLTemplateDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_kftl_template_struct="(data: KFTLTemplateElementData) => onRequestedApplyKftlTemplateStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_kftl_template_dialog" />
        <EditRepTypeStructDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_rep_type_struct="(data: RepTypeStructElementData) => onRequestedApplyRepTypeStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_rep_type_struct_dialog" />
        <EditTagStructDialog :app_content_height="app_content_height" :app_content_width="app_content_width"
            :application_config="cloned_application_config" :gkill_api="gkill_api"
            v-on="errorMessageRelayHandlers"
            @requested_apply_tag_struct="(data: TagStructElementData) => onRequestedApplyTagStruct(data)"
            @requested_reload_application_config="() => { }" ref="edit_tag_struct_dialog" />
    </v-card>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'

import EditKFTLTemplateDialog from '../dialogs/edit-kftl-template-struct-dialog.vue'
import EditRepTypeStructDialog from '../dialogs/edit-rep-type-struct-dialog.vue'
import EditTagStructDialog from '../dialogs/edit-tag-struct-dialog.vue'

import type { SimpleApplicationConfigViewEmits } from './simple-application-config-view-emits'
import type { SimpleApplicationConfigViewProps } from './simple-application-config-view-props'
import { useSimpleApplicationConfigView } from '@/classes/use-simple-application-config-view'
import type { KFTLTemplateElementData } from "@/classes/datas/kftl-template-element-data"
import type { RepTypeStructElementData } from "@/classes/datas/config/rep-type-struct-element-data"
import type { TagStructElementData } from "@/classes/datas/config/tag-struct-element-data"

const props = defineProps<SimpleApplicationConfigViewProps>()
const emits = defineEmits<SimpleApplicationConfigViewEmits>()

const {
    // Template refs
    edit_rep_type_struct_dialog,
    edit_tag_struct_dialog,
    edit_kftl_template_dialog,

    // State
    is_loading,
    has_pending_child_edits,
    cloned_application_config,
    use_dark_theme,

    // Business logic
    reload_cloned_application_config,
    cancel_pending_changes,
    update_application_config,
    reload_repositories,

    // Dialog show methods
    show_edit_tag_dialog,
    show_edit_rep_type_dialog,
    show_edit_kftl_template_dialog,

    // Event handlers
    onClickedSwitchToDetailView,
    onRequestedApplyKftlTemplateStruct,
    onRequestedApplyRepTypeStruct,
    onRequestedApplyTagStruct,

    // Event relay objects
    errorMessageRelayHandlers,
} = useSimpleApplicationConfigView({ props, emits })

defineExpose({ reload_cloned_application_config, cancel_pending_changes })
</script>
