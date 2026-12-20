'use strict'

import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { Kyou } from '@/classes/datas/kyou'
import type { SemanticLocation } from '@/classes/semantic-location'
import type { GkillPropsBase } from './gkill-props-base'

export interface KyouListViewProps extends GkillPropsBase {
    is_focused_list: boolean
    query: FindKyouQuery
    matched_kyous: Array<Kyou>
    // 意味検索で見つかったファイルの中の場所（記録の ID → 場所）。行に添えて、開く前に何ページかが分かるようにする
    semantic_locations?: Record<string, SemanticLocation>
    list_height: number
    kyou_height: number
    width: number
    show_footer: boolean
    show_checkbox: boolean
    closable: boolean
    is_readonly_mi_check: boolean
    enable_context_menu: boolean
    enable_dialog: boolean
    show_content_only: boolean
    show_timeis_playing_end_button: boolean
    is_show_doc_image_toggle_button: boolean
    is_show_arrow_button: boolean
    // 並び順を切り替えるアイコン。並べ替えと保存は親が行うので、requested_change_sort_type を受ける画面だけが渡す
    is_show_sort_button?: boolean
    force_show_latest_kyou_info: boolean
    show_rep_name: boolean
    draggable?: boolean
}
