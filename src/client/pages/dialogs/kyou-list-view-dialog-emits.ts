'use strict'

import type { KyouListViewEmits } from '../views/kyou-list-view-emits'

export interface KyouListViewDialogEmits extends KyouListViewEmits {
    (e: 'closed'): void
}
