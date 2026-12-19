'use strict'

import type { ShareLedgerEntry } from '@/classes/share-target-dedup'

export interface ConfirmSaveDuplicatedSharedDataDialogProps {
    /** 既に保存済みだった共有の受信履歴の1件。受信履歴が読めなかったときは null */
    entry: ShareLedgerEntry | null
}
