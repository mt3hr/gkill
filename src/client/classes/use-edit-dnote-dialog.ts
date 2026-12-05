'use strict'

import { ref, type Ref } from 'vue'
import type { EditDnoteDialogProps } from '@/pages/dialogs/edit-dnote-dialog-props'
import type { EditDnoteDialogEmits } from '@/pages/dialogs/edit-dnote-dialog-emits'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'
import { useFloatingDialog } from '@/classes/use-floating-dialog'

export function useEditDnoteDialog(_options: {
    props: EditDnoteDialogProps
    emits: EditDnoteDialogEmits
}) {
    const is_show_dialog: Ref<boolean> = ref(false)
    useDialogHistoryStack(is_show_dialog)
    const ui = useFloatingDialog("edit-dnote-dialog", {
        centerMode: "always",
    })

    // 編集画面（ApplicationConfig）には集計する Kyou が無いので、集計（DnoteView の reload）は走らせない。
    // 定義の読み込みは DnoteView 自身が application_config から行う
    async function show(): Promise<void> {
        is_show_dialog.value = true
    }
    async function hide(): Promise<void> {
        close_dialog_via_history(is_show_dialog)
    }

    return {
        is_show_dialog,
        ui,
        show,
        hide,
    }
}
