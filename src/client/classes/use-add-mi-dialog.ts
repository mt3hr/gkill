'use strict'

import { type Ref, ref } from 'vue'
import type { AddMiDialogProps } from '@/pages/dialogs/add-mi-dialog-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import type { Kyou } from '@/classes/datas/kyou'
import { build_kyou_dialog_relay } from '@/classes/kyou-view-relay'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'
import { useFloatingDialog } from "@/classes/use-floating-dialog"
import { useDiscardChangesGuard } from '@/classes/use-discard-changes-guard'

export function useAddMiDialog(options: {
    props: AddMiDialogProps
    emits: KyouViewEmits
}) {
    const { props: _props, emits } = options

    // クリックはフォーカス移動も伴う
    const crudRelayHandlers = build_kyou_dialog_relay(emits, {
        'clicked_kyou': (kyou: Kyou) => { emits('focused_kyou', kyou); emits('clicked_kyou', kyou) },
    })
    const is_show_dialog: Ref<boolean> = ref(false)
    useDialogHistoryStack(is_show_dialog, { interceptClose: () => discard_guard.intercept_close() })
    const ui = useFloatingDialog("add-mi-dialog", {
        centerMode: "always",
        onEscape: () => discard_guard.request_close(),
    })
    // 入力した内容があるまま × / Escape / 戻るで閉じようとしたら確認する（保存して閉じるときは確認しない）
    const discard_guard = useDiscardChangesGuard({ is_show_dialog, container_ref: ui.containerRef, close: hide })
    const initial_board_name: Ref<string> = ref('')
    /** board_name は最初に選んでおくボード名。省略するとデフォルトのボード */
    async function show(board_name = ''): Promise<void> {
        initial_board_name.value = board_name
        is_show_dialog.value = true
    }
    async function hide(): Promise<void> {
        close_dialog_via_history(is_show_dialog)
    }

    return {
        crudRelayHandlers,
        initial_board_name,
        is_show_dialog,
        ui,
        show,
        hide,
        discard_guard,
    }
}
