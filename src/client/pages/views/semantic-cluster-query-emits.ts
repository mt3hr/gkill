'use strict'

import type { GkillError } from '@/classes/api/gkill-error'

export interface SemanticClusterQueryEmits {
    (e: 'request_update_semantic_clusters'): void
    (e: 'request_clear_semantic_cluster_query'): void
    (e: 'received_errors', errors: Array<GkillError>): void
}
