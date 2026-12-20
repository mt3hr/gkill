'use strict'

import { GkillAPIResponse } from '../gkill-api-response'

/** データを作る仕事の種類。document は文書などのファイルの中の文 */
export type SemanticWorkKind = 'text' | 'document' | 'image' | 'audio'

/** 1種類の仕事の進み具合 */
export interface SemanticWork {
    kind: SemanticWorkKind
    remaining_count: number
    /** ISO 8601 の文字列 */
    counted_at: string
    is_running: boolean
    /** 残り時間の見積もり。分からなければ 0 */
    remaining_seconds: number
}

/** 今の概念の分類 */
export interface SemanticClusterStatus {
    generation: string
    /** ISO 8601 の文字列 */
    built_at: string
    cluster_count: number
}

/** 意味検索の様子。件数は、最後に数えたときのもの（記録を数え直さない） */
export class GetSemanticStatusResponse extends GkillAPIResponse {

    is_enabled: boolean

    /** 入っているモデル。無ければ空 */
    model_version: string
    image_model_version: string

    prepared_texts: number
    prepared_images: number

    /** 調べたファイルの数（結果の種類 → 数） */
    files: Record<string, number>
    failed_files: Array<{ id: string, status: string }>

    works: Array<SemanticWork>
    /** まだ分類を作っていなければ null */
    clusters: SemanticClusterStatus | null
    cache_bytes: number

    constructor() {
        super()
        this.is_enabled = false
        this.model_version = ''
        this.image_model_version = ''
        this.prepared_texts = 0
        this.prepared_images = 0
        this.files = {}
        this.failed_files = []
        this.works = []
        this.clusters = null
        this.cache_bytes = 0
    }

}
