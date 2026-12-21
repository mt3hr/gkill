'use strict'

import { type Ref, ref } from 'vue'
import type { AddNewMiBoardStructElementDialogEmits } from '@/pages/dialogs/add-new-mi-board-struct-element-dialog-emits'
import type { AddNewMiBoardStructElementDialogProps } from '@/pages/dialogs/add-new-mi-board-struct-element-dialog-props'
import AddNewMiBoardStructElementView from '@/pages/views/add-new-mi-board-struct-element-view.vue'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'
import { useFloatingDialog } from "@/classes/use-floating-dialog"

export function useAddNewMiBoardStructElementDialog(options: {
    props: AddNewMiBoardStructElementDialogProps
    emits: AddNewMiBoardStructElementDialogEmits
}) {
    const { props: _props, emits: _emits } = options

    const add_new_mi_board_struct_element_view = ref<InstanceType<typeof AddNewMiBoardStructElementView> | null>(null);
    const is_show_dialog: Ref<boolean> = ref(false)
    useDialogHistoryStack(is_show_dialog)
    const ui = useFloatingDialog("add-new-mi-board-struct-element-dialog", {
        centerMode: "always",
        onEscape: () => hide(),
    })
    async function show(): Promise<void> {
        add_new_mi_board_struct_element_view.value?.reset_board_name()
        is_show_dialog.value = true
    }
    async function hide(): Promise<void> {
        close_dialog_via_history(is_show_dialog)
        add_new_mi_board_struct_element_view.value?.reset_board_name()
    }

    return {
        is_show_dialog,
        ui,
        show,
        hide,
    }
}
