'use strict'

import { useApplicationConfigView } from '@/classes/use-application-config-view'
import type { SimpleApplicationConfigViewProps } from '@/pages/views/simple-application-config-view-props'
import type { SimpleApplicationConfigViewEmits } from '@/pages/views/simple-application-config-view-emits'

/**
 * シンプル表示の設定画面（SimpleApplicationConfigView）。ADR-0423。
 *
 * 出すのは「再読み込み」「詳細表示に切り替える」「ダークテーマ」「タグ構造」「記録分類構造」「テンプレート構造」だけ。
 * **中身は詳細の設定画面のコンポーザブル（`use-application-config-view.ts`）をそのまま使う。**
 * 保存は設定を丸ごと送るので、出していない項目も開いた時点の値のまま送り返す必要がある。
 * 送る項目の組み立てを2か所に書くと、片方に項目を足し忘れたときに、この画面で保存するたびに
 * その項目がゼロ値へ巻き戻る（例外もエラーも出ない）。だから組み立ては向こうの1か所だけにしている。
 * 出さない子ダイアログの template ref は null のまま（開く導線が無いので呼ばれない）。
 */
export function useSimpleApplicationConfigView(options: {
    props: SimpleApplicationConfigViewProps,
    emits: SimpleApplicationConfigViewEmits,
}) {
    const view = useApplicationConfigView(options)

    // 詳細表示（rykv など）へ切り替える。デフォルトの画面を書き換えて保存し、その画面へ移る
    async function onClickedSwitchToDetailView(): Promise<void> {
        await view.switch_display_mode_and_apply('detail')
    }

    return {
        // Template refs
        edit_rep_type_struct_dialog: view.edit_rep_type_struct_dialog,
        edit_tag_struct_dialog: view.edit_tag_struct_dialog,
        edit_kftl_template_dialog: view.edit_kftl_template_dialog,

        // State
        is_loading: view.is_loading,
        has_pending_child_edits: view.has_pending_child_edits,
        cloned_application_config: view.cloned_application_config,
        use_dark_theme: view.use_dark_theme,

        // Business logic
        reload_cloned_application_config: view.reload_cloned_application_config,
        cancel_pending_changes: view.cancel_pending_changes,
        update_application_config: view.update_application_config,
        reload_repositories: view.reload_repositories,

        // Dialog show methods
        show_edit_tag_dialog: view.show_edit_tag_dialog,
        show_edit_rep_type_dialog: view.show_edit_rep_type_dialog,
        show_edit_kftl_template_dialog: view.show_edit_kftl_template_dialog,

        // Event handlers
        onClickedSwitchToDetailView,
        onRequestedApplyKftlTemplateStruct: view.onRequestedApplyKftlTemplateStruct,
        onRequestedApplyRepTypeStruct: view.onRequestedApplyRepTypeStruct,
        onRequestedApplyTagStruct: view.onRequestedApplyTagStruct,

        // Event relay objects
        errorMessageRelayHandlers: view.errorMessageRelayHandlers,
    }
}
