<template>
    <div style="position: relative; min-height: 100px; flex: 1 1 auto; display: flex; flex-direction: column;">
        <v-overlay v-if="is_loading" :model-value="true" class="align-center justify-center" contained persistent>
            <v-progress-circular indeterminate color="primary" />
        </v-overlay>
    <v-card v-if="cloned_kyou.typed_nlog" class="pa-2" variant="flat">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("EDIT_NLOG_TITLE") }}</span>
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
        <!-- 追加画面（とメモ帳の支出）と同じく店名を先に置く -->
        <v-text-field v-if="cloned_kyou.typed_nlog" v-model="nlog_shop_value" :label="i18n.global.t('NLOG_SHOP_NAME_TITLE')"
            :readonly="is_busy" />
        <v-text-field v-if="cloned_kyou.typed_nlog" v-model="nlog_title_value" :label="i18n.global.t('NLOG_TITLE_TITLE')"
            :readonly="is_busy" />
        <v-text-field v-if="cloned_kyou.typed_nlog" v-model="nlog_amount_value" type="number"
            :label="i18n.global.t('NLOG_AMOUNT_TITLE')" :readonly="is_busy" />
        <!-- 金額の符号はここで選ぶ（使ったお金がマイナスで保存される） -->
        <div class="pb-2">
            <v-btn-toggle v-model="nlog_kind" mandatory density="compact" variant="outlined" divided
                color="primary" class="nlog_kind_toggle" :disabled="is_busy">
                <v-btn value="expense" size="small">{{ i18n.global.t("NLOG_KIND_EXPENSE_TITLE") }}</v-btn>
                <v-btn value="income" size="small">{{ i18n.global.t("NLOG_KIND_INCOME_TITLE") }}</v-btn>
            </v-btn-toggle>
        </div>
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_related_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="related_date_string"
                                            :label="i18n.global.t('NLOG_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="related_date_typed"
                                        @update:model-value="show_related_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_busy" v-model="show_related_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="related_time_string"
                                            :label="i18n.global.t('NLOG_TIME_TITLE')" readonly min-width="140"
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="related_time_string" format="24hr"
                                        @update:minute="show_related_time_menu = false" />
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
                                <v-btn dark color="secondary" @click="reset_related_date_time()"
                                    :disabled="is_busy">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                            <td>
                                <v-btn dark color="primary" @click="now_to_related_date_time()"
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
            <KyouView v-if="cloned_kyou.typed_nlog" :application_config="application_config" :gkill_api="gkill_api" :is_image_request_to_thumb_size="false"
                :highlight_targets="highlight_targets" :is_image_view="false" :kyou="cloned_kyou"
                :show_checkbox="false" :show_content_only="false"
                :show_mi_create_time="true" :show_mi_estimate_end_time="true" :show_mi_estimate_start_time="true"
                :show_mi_limit_time="true" :show_timeis_elapsed_time="true" :show_timeis_playing_end_button="true"
                :height="'unset'" :width="'100%'" :enable_context_menu="enable_context_menu"
                :enable_dialog="enable_dialog" :is_readonly_mi_check="true" :show_attached_timeis="true"
                :show_rep_name="true" :force_show_latest_kyou_info="true" :show_update_time="false"
                :show_related_time="true" :show_attached_tags="true" :show_attached_texts="true"
                :show_attached_notifications="true"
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
import KyouView from './kyou-view.vue'
import EditKyouTagsView from './edit-kyou-tags-view.vue'
import ConfirmUnknownTagDialog from '../dialogs/confirm-unknown-tag-dialog.vue'
import type { KyouViewEmits } from './kyou-view-emits'
import type { EditNlogViewProps } from './edit-nlog-view-props'
import { VDatePicker } from 'vuetify/components'
import { VTimePicker } from 'vuetify/components'
import { useEditNlogView } from '@/classes/use-edit-nlog-view'

const props = defineProps<EditNlogViewProps>()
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
    nlog_title_value,
    nlog_amount_value,
    nlog_kind,
    nlog_shop_value,
    related_date_typed,
    related_date_string,
    related_time_string,
    show_kyou,
    show_related_date_menu,
    show_related_time_menu,

    // Methods
    save,
    reset,
    now_to_related_date_time,
    reset_related_date_time,

    // Event relay objects
    crudRelayHandlers,
} = useEditNlogView({ props, emits })

defineExpose({
    save,
    reset,
})
</script>
