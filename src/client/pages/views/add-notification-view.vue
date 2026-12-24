<template>
    <v-card class="pa-2" variant="flat">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("ADD_NOTIFICATION_TITLE") }}</span>
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-checkbox v-model="show_kyou" :readonly="is_requested_submit" hide-details color="primary">
                        <template v-slot:label>{{ i18n.global.t('SHOW_TARGET_KYOU_TITLE') }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_SHOW_TARGET_KYOU')" /></template>
                    </v-checkbox>
                </v-col>
            </v-row>
        </v-card-title>
        <v-alert v-if="is_notification_service_disabled" type="warning" variant="tonal" class="mb-2" density="compact">
            {{ i18n.global.t("NOTIFICATION_SERVICE_IS_DISABLED_MESSAGE") }}
        </v-alert>
        <v-alert v-else-if="is_notification_permission_denied" type="warning" variant="tonal" class="mb-2" density="compact">
            {{ i18n.global.t("NOTIFICATION_PERMISSION_IS_DENIED_MESSAGE") }}
        </v-alert>
        <v-textarea v-model="content_value" :label="i18n.global.t('NOTIFICATION_CONTENT_TITLE')"
            :error-messages="content_errors"
            :readonly="is_requested_submit" />
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <DateTextField v-model="notification_date_typed" :disabled="is_requested_submit" :label="i18n.global.t('NOTIFICATION_DATE_TITLE')" min-width="160" />
                            </td>
                            <td>
                                <TimeTextField v-model="notification_time_string" :disabled="is_requested_submit" :label="i18n.global.t('NOTIFICATION_TIME_TITLE')" min-width="140" />
                            </td>
                            <td class="gkill-field-side-buttons">
                                <v-btn dark color="secondary" @click="reset_notification_date_time()"
                                    :disabled="is_requested_submit">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
        </v-row>
        <v-row class="pa-0 ma-0 gkill-dialog-actions">
            <v-spacer />
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="primary" @click="() => save()" :disabled="is_requested_submit">{{
                    i18n.global.t("SAVE_TITLE")
                }}</v-btn>
            </v-col>
        </v-row>
        <v-card v-if="show_kyou">
            <KyouView :application_config="application_config" :gkill_api="gkill_api" :is_image_request_to_thumb_size="false"
                :highlight_targets="highlight_targets" :is_image_view="false" :kyou="kyou"
                :show_checkbox="false" :show_content_only="false"
                :show_mi_create_time="true" :show_mi_estimate_end_time="true" :show_mi_estimate_start_time="true"
                :show_mi_limit_time="true" :show_timeis_elapsed_time="true" :show_timeis_playing_end_button="true"
                :height="'unset'" :width="'100%'" :enable_context_menu="enable_context_menu"
                :enable_dialog="enable_dialog" :is_readonly_mi_check="false" :show_attached_timeis="true"
                :show_rep_name="true" :force_show_latest_kyou_info="true" :show_update_time="false"
                :show_related_time="true" :show_attached_tags="true" :show_attached_texts="true"
                :show_attached_notifications="true"
                v-on="kyouViewHandlers" />
        </v-card>
    </v-card>
</template>
<script lang="ts" setup>
import DateTextField from './date-text-field.vue'
import TimeTextField from './time-text-field.vue'
import { i18n } from '@/i18n'
import type { KyouViewEmits } from './kyou-view-emits'
import KyouView from './kyou-view.vue'
import type { AddNotificationViewProps } from './add-notification-view-props'
import { useAddNotificationView } from '@/classes/use-add-notification-view'

const props = defineProps<AddNotificationViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    is_requested_submit,
    show_kyou,
    content_value,
    notification_date_typed,
    notification_time_string,
    save,
    reset_notification_date_time,
    kyouViewHandlers,
    is_notification_service_disabled,
    is_notification_permission_denied,
    content_errors,
} = useAddNotificationView({ props, emits })
</script>
