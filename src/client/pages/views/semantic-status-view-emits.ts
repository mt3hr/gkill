'use strict'

import type { GkillError } from '@/classes/api/gkill-error'

export interface SemanticStatusViewEmits {
    (e: 'received_errors', errors: Array<GkillError>): void
}
