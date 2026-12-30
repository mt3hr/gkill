'use strict'

import { GkillAPIResponse } from '../gkill-api-response'

/** データを作る仕事の種類。plugin はプラグインの記録の本文、document は文書などのファイルの中の文 */
export type SemanticWorkKind = 'text' | 'plugin' | 'document' | 'image' | 'audio'

/** データを今作っているか。stopping は、止めるよう頼んだが、まだ終わっていない */
export type SemanticRunState = 'idle' | 'running' | 'stopping'

/** 1種類の仕事の進み具合 */
export interface SemanticWork {
    kind: SemanticWorkKind
    remaining_count: number
    /** 作り終えたものも含めた全部の数。0 なら、まだ数えていない */
    total_count: number
    /** 今ちょうど数え直しているところか。数え終わるまで、ほかの値は前に数えたときのもの */
    is_counting: boolean
    /** ISO 8601 の文字列 */
    counted_at: string
    is_running: boolean
    /** 残り時間の見積もり。分からなければ 0 */
    remaining_seconds: number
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
    cache_bytes: number

    /** ログイン中の利用者の分を今作っているか。始め方（画面・毎日のタスク・手動）は問わない */
    run_state: SemanticRunState
    /** 今、画面から作り始められるか */
    can_start: boolean
    /** 画面から始めた前回の作成が、途中で失敗したか */
    is_last_run_failed: boolean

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
        this.cache_bytes = 0
        this.run_state = 'idle'
        this.can_start = false
        this.is_last_run_failed = false
    }

}
