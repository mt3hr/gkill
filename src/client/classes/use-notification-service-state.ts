import { ref, type Ref } from 'vue'
import type { GkillAPI } from '@/classes/api/gkill-api'
import { GetGkillNotificationPublicKeyRequest } from '@/classes/api/req_res/get-gkill-notification-public-key-request'

/**
 * サーバ設定の「通知サービス有効」がオフかどうか。通知を付ける画面が、付けても届かないことを知らせるのに使う。
 *
 * サーバは、オフのとき通知の公開鍵を空で返す。確かめられなかったときは何も知らせない。
 */
export function useNotificationServiceState(gkill_api: GkillAPI): { is_notification_service_disabled: Ref<boolean> } {
    const is_notification_service_disabled = ref(false)

    async function load(): Promise<void> {
        const res = await gkill_api.get_gkill_notification_public_key(new GetGkillNotificationPublicKeyRequest())
        if (res.errors && res.errors.length !== 0) {
            return
        }
        is_notification_service_disabled.value = res.gkill_notification_public_key === ""
    }
    load().catch(err => console.error(err))

    return { is_notification_service_disabled }
}
