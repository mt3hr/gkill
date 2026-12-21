<template>
    <v-card class="pa-0 ma-0" variant="flat">
        <v-alert v-if="is_notification_service_disabled" type="warning" variant="tonal" class="mb-2" density="compact">
            {{ i18n.global.t("NOTIFICATION_SERVICE_IS_DISABLED_MESSAGE") }}
        </v-alert>
        <v-textarea v-model="content_value" :label="i18n.global.t('NOTIFICATION_CONTENT_TITLE')"
            :readonly="is_readonly" />
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <v-menu :disabled="is_readonly" v-model="show_notification_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="notification_date_string"
                                            :label="i18n.global.t('NOTIFICATION_DATE_TITLE')" readonly v-bind="props"
                                            min-width="160" />
                                    </template>
                                    <v-date-picker v-model="notification_date_typed"
                                        @update:model-value="show_notification_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_readonly" v-model="show_notification_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="notification_time_string"
                                            :label="i18n.global.t('NOTIFICATION_TIME_TITLE')" readonly min-width="140"
                                            v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="notification_time_string" format="24hr"
                                        @update:minute="show_notification_time_menu = false" />
                                </v-menu>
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
import { i18n } from '@/i18n'
import type { KyouViewEmits } from './kyou-view-emits'
import type { AddNotificationForAddMiViewProps } from './add-notification-for-add-mi-view-props'
import { VDatePicker } from 'vuetify/components'
import { VTimePicker } from 'vuetify/components'
import { useAddNotificationForAddMiView } from '@/classes/use-add-notification-for-add-mi-view'

const props = defineProps<AddNotificationForAddMiViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    // State
    content_value,
    notification_date_typed,
    notification_date_string,
    notification_time_string,
    show_notification_date_menu,
    show_notification_time_menu,

    // Business logic
    get_notification,
    reset_notification_date_time,
    reset_notification,
    is_notification_service_disabled,
} = useAddNotificationForAddMiView({ props, emits })

defineExpose({ get_notification })
</script>
