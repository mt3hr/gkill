'use strict'

import { type Ref, ref, nextTick } from 'vue'
import type { SimpleApplicationConfigDialogProps } from '@/pages/dialogs/simple-application-config-dialog-props'
import type { SimpleApplicationConfigDialogEmits } from '@/pages/dialogs/simple-application-config-dialog-emits'
import SimpleApplicationConfigView from '@/pages/views/simple-application-config-view.vue'
import HelpDialog from '@/pages/dialogs/help-dialog.vue'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'
import { useFloatingDialog } from "@/classes/use-floating-dialog"

/** シンプル表示の設定ダイアログ。開き方・閉じ方は詳細の設定ダイアログ（use-application-config-dialog.ts）と同じ */
export function useSimpleApplicationConfigDialog(options: {
    props: SimpleApplicationConfigDialogProps
    emits: SimpleApplicationConfigDialogEmits
}) {
    const { props: _props, emits: _emits } = options

    const simple_application_config_view = ref<InstanceType<typeof SimpleApplicationConfigView> | null>(null)
    const help_dialog = ref<InstanceType<typeof HelpDialog> | null>(null)
    const is_show_dialog: Ref<boolean> = ref(false)
    useDialogHistoryStack(is_show_dialog)
    const ui = useFloatingDialog("simple-application-config-dialog", {
        centerMode: "always",
        onEscape: () => hide(),
    })
    async function show(): Promise<void> {
        is_show_dialog.value = true
        await nextTick()
        simple_application_config_view.value?.reload_cloned_application_config()
    }
    async function hide(): Promise<void> {
        // ×・Escape・キャンセルのどれで閉じても、「適用」していない変更は破棄する（ダークテーマは即時プレビューなので戻す）
        simple_application_config_view.value?.cancel_pending_changes()
        close_dialog_via_history(is_show_dialog)
    }

    return {
        simple_application_config_view,
        help_dialog,
        is_show_dialog,
        ui,
        show,
        hide,
    }
}
