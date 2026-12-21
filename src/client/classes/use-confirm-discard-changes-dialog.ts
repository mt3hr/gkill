'use strict'

import { type Ref, ref } from 'vue'
import type { ConfirmDiscardChangesDialogEmits } from '@/pages/dialogs/confirm-discard-changes-dialog-emits'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'
import { useFloatingDialog } from '@/classes/use-floating-dialog'

export function useConfirmDiscardChangesDialog(options: {
    emits: ConfirmDiscardChangesDialogEmits
}) {
    const { emits } = options

    const is_show_dialog: Ref<boolean> = ref(false)
    useDialogHistoryStack(is_show_dialog)
    const ui = useFloatingDialog("confirm-discard-changes-dialog", {
        centerMode: "always",
        onEscape: () => cancel(),
    })
    async function show(): Promise<void> {
        is_show_dialog.value = true
    }
    async function hide(): Promise<void> {
        await close_dialog_via_history(is_show_dialog)
    }
    // この確認を閉じ終えてから元のダイアログを閉じさせる（履歴を1つずつ戻す）
    async function discard(): Promise<void> {
        await hide()
        emits('requested_discard')
    }
    function cancel(): void {
        hide()
        emits('requested_cancel')
    }

    return {
        is_show_dialog,
        ui,
        show,
        hide,
        discard,
        cancel,
    }
}
