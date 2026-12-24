<template>
    <v-card class="pa-0 ma-0" variant="flat">
        <v-alert v-if="is_notification_service_disabled" type="warning" variant="tonal" class="mb-2" density="compact">
            {{ i18n.global.t("NOTIFICATION_SERVICE_IS_DISABLED_MESSAGE") }}
        </v-alert>
        <v-alert v-else-if="is_notification_permission_denied" type="warning" variant="tonal" class="mb-2" density="compact">
            {{ i18n.global.t("NOTIFICATION_PERMISSION_IS_DENIED_MESSAGE") }}
        </v-alert>
        <v-textarea v-model="content_value" :label="i18n.global.t('NOTIFICATION_CONTENT_TITLE')"
            :readonly="is_readonly" />
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <DateTextField v-model="notification_date_typed" :disabled="is_readonly" :label="i18n.global.t('NOTIFICATION_DATE_TITLE')" min-width="160" />
                            </td>
                            <td>
                                <TimeTextField v-model="notification_time_string" :disabled="is_readonly" :label="i18n.global.t('NOTIFICATION_TIME_TITLE')" min-width="140" />
                            </td>
                            <td class="gkill-field-side-buttons">
                                <!-- 日時の横のリセットは通知日時だけを戻す -->
                                <v-btn dark color="secondary" @click="reset_notification_date_time()"
                                    :disabled="is_readonly">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                        </tr>
                    </tbody>
                </table>
                <!-- 下のリセットは通知内容と通知日時の両方を戻す -->
                <v-btn dark color="secondary" @click="reset_notification()" :disabled="is_readonly">{{
                    i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_ALL')" /></v-btn>
            </v-col>
        </v-row>
    </v-card>
</template>
<script lang="ts" setup>
import DateTextField from './date-text-field.vue'
import TimeTextField from './time-text-field.vue'
import { i18n } from '@/i18n'
import type { KyouViewEmits } from './kyou-view-emits'
import type { AddNotificationForAddMiViewProps } from './add-notification-for-add-mi-view-props'
import { useAddNotificationForAddMiView } from '@/classes/use-add-notification-for-add-mi-view'

const props = defineProps<AddNotificationForAddMiViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    // State
    content_value,
    notification_date_typed,
    notification_time_string,

    // Business logic
    get_notification,
    reset_notification_date_time,
    reset_notification,
    is_notification_service_disabled,
    is_notification_permission_denied,
} = useAddNotificationForAddMiView({ props, emits })

defineExpose({ get_notification })
</script>
