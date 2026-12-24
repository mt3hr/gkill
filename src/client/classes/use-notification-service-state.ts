import { ref, type Ref } from 'vue'
import type { GkillAPI } from '@/classes/api/gkill-api'
import { GetGkillNotificationPublicKeyRequest } from '@/classes/api/req_res/get-gkill-notification-public-key-request'

/**
 * 通知を付けても届かない状態かどうか。通知を付ける画面が、保存する前に知らせるのに使う。
 *
 * - is_notification_service_disabled: サーバ設定の「通知サービス有効」がオフ。
 *   サーバは、オフのとき通知の公開鍵を空で返す。確かめられなかったときは何も知らせない
 * - is_notification_permission_denied: このブラウザが gkill の通知を拒否している。
 *   まだ聞かれていない（default）ときと、通知の仕組みが無い環境（Android アプリの画面など）では false
 */
export function useNotificationServiceState(gkill_api: GkillAPI): { is_notification_service_disabled: Ref<boolean>, is_notification_permission_denied: Ref<boolean> } {
    const is_notification_service_disabled = ref(false)
    // window. を省くと、gkill の通知のデータクラス（同じ名前の Notification）と紛らわしい
    const is_notification_permission_denied = ref(window.Notification?.permission === 'denied')

    async function load(): Promise<void> {
        const res = await gkill_api.get_gkill_notification_public_key(new GetGkillNotificationPublicKeyRequest())
        if (res.errors && res.errors.length !== 0) {
            return
        }
        is_notification_service_disabled.value = res.gkill_notification_public_key === ""
    }
    load().catch(err => console.error(err))

    return { is_notification_service_disabled, is_notification_permission_denied }
}
