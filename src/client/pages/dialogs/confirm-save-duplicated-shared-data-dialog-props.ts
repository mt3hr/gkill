'use strict'

import type { ShareLedgerEntry } from '@/classes/share-target-dedup'

export interface ConfirmSaveDuplicatedSharedDataDialogProps {
    /** 既に保存済みだった共有の受信履歴の1件。受信履歴が読めなかったときは null */
    entry: ShareLedgerEntry | null
    /**
     * true なら「既に保存済みの内容がまた届いた」確認、false なら「まだ保存していない共有を保存するか」の確認。
     * 共有の入口へのページ遷移は保存しないので、届いた共有は必ずどちらかで確認する（ADR-0724）
     */
    is_duplicated: boolean
}
