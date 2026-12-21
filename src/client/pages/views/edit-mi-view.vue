<template>
    <div style="position: relative; min-height: 100px; flex: 1 1 auto; display: flex; flex-direction: column;">
        <v-overlay v-if="is_loading" :model-value="true" class="align-center justify-center" contained persistent>
            <v-progress-circular indeterminate color="primary" />
        </v-overlay>
    <v-card v-if="cloned_kyou.typed_mi" class="pa-2" variant="flat">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("EDIT_MI_TITLE") }}</span>
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-checkbox v-model="show_kyou" :readonly="is_busy" hide-details
                        color="primary">
                        <template v-slot:label>{{ i18n.global.t('SHOW_TARGET_KYOU_TITLE') }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_SHOW_TARGET_KYOU')" /></template>
                    </v-checkbox>
                </v-col>
            </v-row>
        </v-card-title>
        <v-text-field class="input text" type="text" v-model="mi_title" :label="i18n.global.t('MI_TITLE_TITLE')"
            :readonly="is_busy" />
        <table>
            <tbody>
                <tr>
                    <td>
                        <v-select class="select" v-model="mi_board_name" :items="mi_board_names"
                            :readonly="is_busy" :label="i18n.global.t('MI_BOARD_NAME_TITLE')" />
                    </td>
                    <td>
                        <v-btn color="primary" @click="show_new_board_name_dialog()" icon="mdi-plus" dark size="small"
                            :disabled="is_busy"></v-btn>
                    </td>
                </tr>
            </tbody>
        </table>
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <!-- 空に戻すのは欄の中の ×（clearable）。日付は null、時刻は "" にする
                                     ―― 保存側が === "" で未指定を判定するので、時刻へ null を入れてはいけない（ADR-0419） -->
                                <v-menu :disabled="is_busy" v-model="show_start_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="mi_estimate_start_date_string" :clearable="!is_busy"
                                            @click:clear="mi_estimate_start_date_typed = null"
                                            :label="i18n.global.t('MI_START_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="mi_estimate_start_date_typed"
                                        @update:model-value="show_start_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_start_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="mi_estimate_start_time_string" :clearable="!is_busy"
                                            @click:clear="mi_estimate_start_time_string = ''"
                                            :label="i18n.global.t('MI_START_TIME_TITLE')" min-width="140" readonly
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="mi_estimate_start_time_string" format="24hr"
                                        @update:minute="show_start_time_menu = false" />
                                </v-menu>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
            <v-col cols="auto" class="pa-0 ma-0">
                <table class="gkill-field-side-buttons">
                    <tbody>
                        <tr>
                            <td>
                                <v-btn dark color="secondary" @click="reset_estimate_start_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                            <td>
                                <v-btn dark color="primary" @click="now_to_estimate_start_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("CURRENT_DATE_TIME_TITLE") }}</v-btn>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
        </v-row>
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_end_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="mi_estimate_end_date_string" :clearable="!is_busy"
                                            @click:clear="mi_estimate_end_date_typed = null"
                                            :label="i18n.global.t('MI_END_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="mi_estimate_end_date_typed"
                                        @update:model-value="show_end_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_end_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="mi_estimate_end_time_string" :clearable="!is_busy"
                                            @click:clear="mi_estimate_end_time_string = ''"
                                            :label="i18n.global.t('MI_END_TIME_TITLE')" min-width="140" readonly
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="mi_estimate_end_time_string" format="24hr"
                                        @update:minute="show_end_time_menu = false" />
                                </v-menu>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
            <v-col cols="auto" class="pa-0 ma-0">
                <table class="gkill-field-side-buttons">
                    <tbody>
                        <tr>
                            <td>
                                <v-btn dark color="secondary" @click="reset_estimate_end_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                            <td>
                                <v-btn dark color="primary" @click="now_to_estimate_end_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("CURRENT_DATE_TIME_TITLE") }}</v-btn>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
        </v-row>
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_limit_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="mi_limit_date_string" :clearable="!is_busy"
                                            @click:clear="mi_limit_date_typed = null"
                                            :label="i18n.global.t('MI_LIMIT_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="mi_limit_date_typed"
                                        @update:model-value="show_limit_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_limit_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="mi_limit_time_string" :clearable="!is_busy"
                                            @click:clear="mi_limit_time_string = ''"
                                            :label="i18n.global.t('MI_LIMIT_TIME_TITLE')" min-width="140" readonly
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="mi_limit_time_string" format="24hr"
                                        @update:minute="show_limit_time_menu = false" />
                                </v-menu>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
            <v-col cols="auto" class="pa-0 ma-0">
                <table class="gkill-field-side-buttons">
                    <tbody>
                        <tr>
                            <td>
                                <v-btn dark color="secondary" @click="reset_limit_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                            <td>
                                <v-btn dark color="primary" @click="now_to_limit_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("CURRENT_DATE_TIME_TITLE") }}</v-btn>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
        </v-row>
        <EditKyouTagsView :application_config="application_config" :gkill_api="gkill_api" :kyou="cloned_kyou"
            :is_readonly="is_busy" ref="kyou_tags_view" v-on="crudRelayHandlers" />
        <v-row class="pa-0 ma-0 flex-row-reverse gkill-dialog-actions">
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="primary" @click="() => save()" :disabled="is_busy">{{
                    i18n.global.t("SAVE_TITLE")
                }}</v-btn>
            </v-col>
            <v-spacer />
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="secondary" @click="reset()" :disabled="is_busy">{{
                    i18n.global.t("RESET_TITLE")
                }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_ALL')" /></v-btn>
            </v-col>
        </v-row>
        <v-card v-if="show_kyou">
            <KyouView :application_config="application_config" :gkill_api="gkill_api" :show_timeis_elapsed_time="true" :is_image_request_to_thumb_size="false"
                :show_timeis_playing_end_button="false" :highlight_targets="highlight_targets" :is_image_view="false"
                :kyou="cloned_kyou" :show_checkbox="false" :show_content_only="false"
                :show_mi_create_time="true" :show_mi_estimate_end_time="true" :show_mi_estimate_start_time="true"
                :show_mi_limit_time="true" :show_mi_playing_end_button="true" :height="'unset'" :width="'100%'"
                :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog" :is_readonly_mi_check="true"
                :show_rep_name="true" :force_show_latest_kyou_info="true" :show_attached_timeis="true"
                :show_attached_tags="true" :show_attached_texts="true" :show_attached_notifications="true"
                :show_update_time="false" :show_related_time="true"
                v-on="crudRelayHandlers" />
        </v-card>
        <NewBoardNameDialog v-if="cloned_kyou.typed_mi" :application_config="application_config" :gkill_api="gkill_api"
            v-on="newBoardNameDialogHandlers"
            ref="new_board_name_dialog" />
        <!-- 確認はタグ→ボード名の順に1つずつ出す（KFTLと同じ） -->
        <ConfirmUnknownTagDialog :unknown_tags="unknown_tags" :is_requested_submit="is_busy"
            @requested_confirm="confirm_tag_save()" @requested_cancel="cancel_tag_save()"
            ref="confirm_unknown_tag_dialog" />
        <ConfirmUnknownMiBoardDialog :unknown_mi_boards="unknown_mi_boards" :is_requested_submit="is_busy"
            @requested_confirm="confirm_save()" @requested_cancel="cancel_save()"
            ref="confirm_unknown_mi_board_dialog" />
    </v-card>
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { EditMiViewProps } from './edit-mi-view-props'
import type { KyouViewEmits } from './kyou-view-emits'
import KyouView from './kyou-view.vue'
import NewBoardNameDialog from '../dialogs/new-board-name-dialog.vue'
import ConfirmUnknownMiBoardDialog from '../dialogs/confirm-unknown-mi-board-dialog.vue'
import ConfirmUnknownTagDialog from '../dialogs/confirm-unknown-tag-dialog.vue'
import EditKyouTagsView from './edit-kyou-tags-view.vue'
import { VDatePicker } from 'vuetify/components'
import { VTimePicker } from 'vuetify/components'
import { useEditMiView } from '@/classes/use-edit-mi-view'

const props = defineProps<EditMiViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    // Template refs
    new_board_name_dialog,
    kyou_tags_view,
    confirm_unknown_mi_board_dialog,
    confirm_unknown_tag_dialog,

    // Confirm unknown tag
    unknown_tags,
    cancel_tag_save,
    confirm_tag_save,

    // Confirm unknown mi board
    unknown_mi_boards,
    cancel_save,
    confirm_save,

    // State
    is_loading,
    is_busy,
    cloned_kyou,
    show_kyou,
    mi_board_names,
    mi_title,
    mi_board_name,
    mi_estimate_start_date_typed,
    mi_estimate_start_date_string,
    mi_estimate_start_time_string,
    mi_estimate_end_date_typed,
    mi_estimate_end_date_string,
    mi_estimate_end_time_string,
    mi_limit_date_typed,
    mi_limit_date_string,
    mi_limit_time_string,
    show_start_date_menu,
    show_start_time_menu,
    show_end_date_menu,
    show_end_time_menu,
    show_limit_date_menu,
    show_limit_time_menu,

    // Business logic
    show_new_board_name_dialog,
    reset_estimate_start_date_time,
    reset_estimate_end_date_time,
    reset_limit_date_time,
    now_to_estimate_start_date_time,
    now_to_estimate_end_date_time,
    now_to_limit_date_time,
    reset,
    save,

    // Event relay objects
    crudRelayHandlers,
    newBoardNameDialogHandlers,
} = useEditMiView({ props, emits })
</script>
