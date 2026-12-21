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
        <v-textarea v-model="content_value" :label="i18n.global.t('NOTIFICATION_CONTENT_TITLE')"
            :rules="[(v: string) => !!v || i18n.global.t('REQUIRED_FIELD_MESSAGE')]"
            :readonly="is_requested_submit" />
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <v-menu :disabled="is_requested_submit" v-model="show_notification_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="notification_date_string"
                                            :label="i18n.global.t('NOTIFICATION_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="notification_date_typed"
                                        @update:model-value="onCloseDateMenu" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_requested_submit" v-model="show_notification_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="notification_time_string"
                                            :label="i18n.global.t('NOTIFICATION_TIME_TITLE')" readonly min-width="140"
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="notification_time_string" format="24hr"
                                        @update:minute="onCloseTimeMenu" />
                                </v-menu>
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
import { i18n } from '@/i18n'
import type { KyouViewEmits } from './kyou-view-emits'
import KyouView from './kyou-view.vue'
import type { AddNotificationViewProps } from './add-notification-view-props'
import { VDatePicker } from 'vuetify/components'
import { VTimePicker } from 'vuetify/components'
import { useAddNotificationView } from '@/classes/use-add-notification-view'

const props = defineProps<AddNotificationViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    is_requested_submit,
    show_kyou,
    content_value,
    notification_date_typed,
    notification_date_string,
    notification_time_string,
    show_notification_date_menu,
    show_notification_time_menu,
    save,
    reset_notification_date_time,
    onCloseDateMenu,
    onCloseTimeMenu,
    kyouViewHandlers,
    is_notification_service_disabled,
} = useAddNotificationView({ props, emits })
</script>
