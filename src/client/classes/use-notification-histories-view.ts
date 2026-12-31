import { type Ref, nextTick, ref, watch } from 'vue'
import { Notification } from '@/classes/datas/notification'
import { mark_past_versions } from '@/classes/past-version'
import type { NotificationHistoriesViewProps } from '@/pages/views/notification-histories-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'

export function useNotificationHistoriesView(options: {
    props: NotificationHistoriesViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits: _emits } = options

    const cloned_notification: Ref<Notification> = ref(props.notification.clone())
    watch(() => props.notification, () => {
        cloned_notification.value = props.notification.clone()
        nextTick(() => load_histories())
    })
    nextTick(() => load_histories())

    async function load_histories(): Promise<void> {
        const loading_notification = cloned_notification.value
        await loading_notification.load_attached_histories()
        mark_past_versions(loading_notification.attached_histories)
    }

    return {
        cloned_notification,
    }
}
