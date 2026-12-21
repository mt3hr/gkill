<template>
    <div v-for="(notification, index) in cloned_notification.attached_histories" :key="notification.update_time.getTime()">
        <NotificationView class="notification_history" :application_config="application_config" :gkill_api="gkill_api"
            :notification="notification" :kyou="kyou"
            :highlight_targets="highlight_targets" 
             :enable_context_menu="enable_context_menu"
            :enable_dialog="enable_dialog" v-on="crudRelayHandlers" />
        <v-tooltip v-if="index === 0" activator="parent" :text="i18n.global.t('TOOLTIP_LATEST_HISTORY')" />
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import NotificationView from './notification-view.vue';
import type { KyouViewEmits } from './kyou-view-emits'
import type { NotificationHistoriesViewProps } from './notification-histories-view-props';
import { useNotificationHistoriesView } from '@/classes/use-notification-histories-view'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'

const props = defineProps<NotificationHistoriesViewProps>()
const emits = defineEmits<KyouViewEmits>()

const crudRelayHandlers = build_kyou_view_relay(emits)

const {
    cloned_notification,
} = useNotificationHistoriesView({ props, emits })
</script>
<style lang="css">
.notification_history .highlighted_notification,
.notification_history .notification {
    width: 400px;
}
</style>
