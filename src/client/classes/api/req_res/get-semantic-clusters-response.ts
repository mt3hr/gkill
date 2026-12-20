'use strict'

import { GkillAPIResponse } from '../gkill-api-response'

/** 1つの概念。id は分類を作り直しても変わらない（中身が大きく変わったものには別の id が付く） */
export interface SemanticCluster {
    id: string
    /** 付けられる名前が無ければ空 */
    name: string
    /** 条件に合う記録の数。中の概念の記録も、重複を除いて数える */
    record_count: number
    children?: Array<SemanticCluster>
}

/** disabled と model_unavailable は意味検索が使えない、no_cluster_member は条件に合う記録がどの概念にも無い */
export type SemanticClustersStatus =
    'ok' | 'disabled' | 'model_unavailable' | 'clusters_not_built' | 'cluster_not_found' | 'no_cluster_member'

export class GetSemanticClustersResponse extends GkillAPIResponse {

    status: SemanticClustersStatus
    /** いつの分類か。作り直すと変わる */
    generation?: string
    clusters: Array<SemanticCluster>
    /** どの概念からも遠い記録のまとまり */
    unassigned?: SemanticCluster

    constructor() {
        super()
        this.status = 'ok'
        this.clusters = []
    }

}
