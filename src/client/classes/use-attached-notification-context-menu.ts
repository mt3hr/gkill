import { useContextMenuPosition } from '@/classes/use-context-menu-position'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { copy_text } from '@/classes/copy-text'
import type { AttachedNotificationContextMenuProps } from '@/pages/views/attached-notification-context-menu-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'

export function useAttachedNotificationContextMenu(options: {
    props: AttachedNotificationContextMenuProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    const { is_show, menu_target, open_at } = useContextMenuPosition()

    async function show(e: PointerEvent): Promise<void> {
        open_at(e)
    }

    async function hide(): Promise<void> {
        is_show.value = false
    }

    async function show_edit_notification_dialog(): Promise<void> {
        emits('requested_open_rykv_dialog', 'edit_notification', props.kyou, props.notification)
    }

    async function show_notification_histories_dialog(): Promise<void> {
        emits('requested_open_rykv_dialog', 'notification_histories', props.kyou, props.notification)
    }

    // 本文が空ならクリップボードを書き換えずメッセージも出さない（Kyou の内容コピー copy_kyou_content と同じ規則）
    async function copy_content(): Promise<void> {
        const content = props.notification.content
        if (!content || content.length === 0) {
            return
        }
        const messages = await copy_text(content, GkillMessageCodes.copied_notification_content, 'COPIED_CONTENT_MESSAGE')
        if (messages.length !== 0) {
            emits('received_messages', messages)
        }
    }

    async function copy_id(): Promise<void> {
        const messages = await copy_text(props.notification.id, GkillMessageCodes.copied_notification_id, 'COPIED_ID_MESSAGE')
        if (messages.length !== 0) {
            emits('received_messages', messages)
        }
    }

    async function show_confirm_delete_notification_dialog(): Promise<void> {
        emits('requested_open_rykv_dialog', 'confirm_delete_notification', props.kyou, props.notification)
    }

    return {
        is_show,
        menu_target,
        show,
        hide,
        show_edit_notification_dialog,
        show_notification_histories_dialog,
        copy_content,
        copy_id,
        show_confirm_delete_notification_dialog,
    }
}
