<template>
    <div style="position: relative; min-height: 100px; flex: 1 1 auto; display: flex; flex-direction: column;">
        <v-overlay v-if="is_loading" :model-value="true" class="align-center justify-center" contained persistent>
            <v-progress-circular indeterminate color="primary" />
        </v-overlay>
    <v-card v-if="cloned_kyou.typed_timeis" class="pa-2" variant="flat">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("EDIT_TIMEIS_TITLE") }}</span>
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
        <v-text-field class="input text" type="text" v-model="timeis_title" :label="i18n.global.t('TIMEIS_TITLE_TITLE')"
            :readonly="is_busy" />
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_start_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="timeis_start_date_string"
                                            :label="i18n.global.t('TIMEIS_START_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="timeis_start_date_typed"
                                        @update:model-value="show_start_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_start_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="timeis_start_time_string"
                                            :label="i18n.global.t('TIMEIS_START_TIME_TITLE')" min-width="140" readonly
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="timeis_start_time_string" format="24hr"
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
                                <v-btn dark color="secondary" @click="reset_start_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                            <td>
                                <v-btn dark color="primary" @click="now_to_start_date_time()"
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
                                <!-- 空に戻すのは欄の中の ×（clearable）。日付は null、時刻は "" にする
                                     ―― 保存側が === "" で未指定を判定するので、時刻へ null を入れてはいけない（ADR-0419） -->
                                <v-menu :disabled="is_busy" v-model="show_end_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="timeis_end_date_string" :clearable="!is_busy"
                                            @click:clear="timeis_end_date_typed = null"
                                            :label="i18n.global.t('TIMEIS_END_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="timeis_end_date_typed"
                                        @update:model-value="show_end_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_end_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field :model-value="timeis_end_time_string" :clearable="!is_busy"
                                            @click:clear="timeis_end_time_string = ''"
                                            :label="i18n.global.t('TIMEIS_END_TIME_TITLE')" min-width="140" readonly
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="timeis_end_time_string" format="24hr"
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
                                <v-btn dark color="secondary" @click="reset_end_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                            <td>
                                <v-btn dark color="primary" @click="now_to_end_date_time()"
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
            <KyouView :application_config="application_config" :gkill_api="gkill_api" :is_image_request_to_thumb_size="false"
                :highlight_targets="highlight_targets" :is_image_view="false" :kyou="cloned_kyou"
                :show_checkbox="false" :show_content_only="false"
                :show_mi_create_time="true" :show_mi_estimate_end_time="true" :show_mi_estimate_start_time="true"
                :show_mi_limit_time="true" :show_timeis_elapsed_time="true" :show_timeis_playing_end_button="true"
                :height="'unset'" :width="'100%'" :enable_context_menu="enable_context_menu"
                :enable_dialog="enable_dialog" :is_readonly_mi_check="true" :show_attached_timeis="true"
                :show_rep_name="true" :force_show_latest_kyou_info="true" :show_update_time="false"
                :show_related_time="true"
                :show_attached_tags="true" :show_attached_texts="true" :show_attached_notifications="true"
                v-on="crudRelayHandlers" />
        </v-card>
        <ConfirmUnknownTagDialog :unknown_tags="unknown_tags" :is_requested_submit="is_busy"
            @requested_confirm="confirm_save()" @requested_cancel="cancel_save()"
            ref="confirm_unknown_tag_dialog" />
    </v-card>
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { EditTimeIsViewProps } from './edit-time-is-view-props'
import type { KyouViewEmits } from './kyou-view-emits'
import KyouView from './kyou-view.vue'
import EditKyouTagsView from './edit-kyou-tags-view.vue'
import ConfirmUnknownTagDialog from '../dialogs/confirm-unknown-tag-dialog.vue'
import { VDatePicker } from 'vuetify/components'
import { VTimePicker } from 'vuetify/components'
import { useEditTimeIsView } from '@/classes/use-edit-time-is-view'

const props = defineProps<EditTimeIsViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    // Template refs
    kyou_tags_view,
    confirm_unknown_tag_dialog,

    // Confirm unknown tag
    unknown_tags,
    cancel_save,
    confirm_save,

    // State
    is_loading,
    is_busy,
    cloned_kyou,
    show_kyou,
    timeis_title,
    timeis_start_date_typed,
    timeis_start_date_string,
    timeis_start_time_string,
    timeis_end_date_typed,
    timeis_end_date_string,
    timeis_end_time_string,
    show_start_date_menu,
    show_start_time_menu,
    show_end_date_menu,
    show_end_time_menu,

    // Business logic
    reset,
    reset_start_date_time,
    reset_end_date_time,
    now_to_start_date_time,
    now_to_end_date_time,
    save,

    // Event relay objects
    crudRelayHandlers,
} = useEditTimeIsView({ props, emits })
</script>
