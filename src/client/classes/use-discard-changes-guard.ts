'use strict'

import { ref, watch, type Ref } from 'vue'
import type { ComponentRef } from '@/classes/component-ref'
import { take_form_snapshot } from '@/classes/form-snapshot'

/**
 * 追加・編集のダイアログを、入力した内容があるまま × / Escape / 戻るで閉じようとしたら確認する。
 *
 * 「変わったか」は、利用者が最初にダイアログの中を押したかキーを打った時点の入力欄の値と、
 * 閉じようとした時点の値を比べて決める（take_form_snapshot）。開いた直後の読み込みで値が入っても、
 * 利用者が触る前なので変更にはならない。何も触らずに閉じるときは確認しない。
 * 保存して閉じる（requested_close_dialog → hide()）ときは確認しない。
 *
 * 使い方: ダイアログのコンポーザブルで作り、useDialogHistoryStack の interceptClose（戻る・Escape）、
 * useFloatingDialog の onEscape、ヘッダーの × に request_close() をつなぐ。
 * 確認は ConfirmDiscardChangesDialog（:ref="discard_guard.confirm_dialog"）が出す。
 */
export function useDiscardChangesGuard(options: {
    is_show_dialog: Ref<boolean>
    container_ref: Ref<HTMLElement | null>
    close: () => Promise<void>
}) {
    const confirm_dialog = ref<ComponentRef | null>(null)
    // 利用者が触る前の入力欄の値。null なら、まだ何も触っていない
    let baseline: string | null = null

    function form_root(): Element | null {
        return options.container_ref.value?.querySelector('.gkill-floating-dialog__body') ?? null
    }

    // 押した・打った操作が値を変える前に、今の値を覚える（capture で先に受ける）
    function remember_before_first_interaction(): void {
        if (baseline !== null) return
        const root = form_root()
        if (root) baseline = take_form_snapshot(root)
    }

    watch(options.container_ref, (element, old_element) => {
        old_element?.removeEventListener('pointerdown', remember_before_first_interaction, true)
        old_element?.removeEventListener('keydown', remember_before_first_interaction, true)
        element?.addEventListener('pointerdown', remember_before_first_interaction, true)
        element?.addEventListener('keydown', remember_before_first_interaction, true)
    })
    // 開き直したら、前に開いていたときの値は使わない
    watch(options.is_show_dialog, () => {
        baseline = null
    })

    function has_changes(): boolean {
        if (baseline === null) return false
        const root = form_root()
        if (!root) return false
        return take_form_snapshot(root) !== baseline
    }

    /** 変更があれば確認を出して true（閉じない）。変更が無ければ false（そのまま閉じてよい） */
    function intercept_close(): boolean {
        if (!has_changes()) return false
        confirm_dialog.value?.show()
        return true
    }

    /** × と Escape から呼ぶ。変更があれば確認を出し、無ければ閉じる */
    async function request_close(): Promise<void> {
        if (intercept_close()) return
        await options.close()
    }

    /** 確認で「保存せずに閉じる」を選んだとき */
    async function discard_and_close(): Promise<void> {
        baseline = null
        await options.close()
    }

    return {
        confirm_dialog,
        has_changes,
        intercept_close,
        request_close,
        discard_and_close,
    }
}
