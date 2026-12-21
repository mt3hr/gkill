'use strict'

export interface ConfirmDiscardChangesDialogEmits {
    /** 「保存せずに閉じる」を押した。呼び出し元が元のダイアログを閉じる */
    (e: 'requested_discard'): void
    /** 「編集を続ける」 / × / Escape。元のダイアログはそのまま残す */
    (e: 'requested_cancel'): void
}
