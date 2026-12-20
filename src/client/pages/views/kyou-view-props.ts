'use strict'

import type { Kyou } from "@/classes/datas/kyou"
import type { KyouViewPropsBase } from "./kyou-view-props-base"
import type { SemanticLocation } from '@/classes/semantic-location'
import type { InfoIdentifier } from "@/classes/datas/info-identifier"

export interface KyouViewProps extends KyouViewPropsBase {
    kyou: Kyou
    is_image_view: boolean
    show_content_only: boolean
    show_related_time: boolean
    show_update_time: boolean
    // 一覧を作成日時・更新日時で並べているとき、その日時をアイコン付きで出す
    sort_time_type?: 'create_time' | 'update_time' | null
    // 意味検索で見つかったファイルの中の場所。あれば見出しの下に出す
    semantic_location?: SemanticLocation
    show_checkbox: boolean
    show_mi_create_time: boolean
    show_mi_limit_time: boolean
    show_mi_estimate_start_time: boolean
    show_mi_estimate_end_time: boolean
    show_timeis_playing_end_button: boolean
    show_timeis_elapsed_time: boolean
    show_attached_timeis: boolean
    show_attached_tags: boolean
    show_attached_texts: boolean
    show_attached_notifications: boolean
    show_rep_name: boolean
    is_readonly_mi_check: boolean
    highlight_targets: Array<InfoIdentifier>
    height: number | string
    width: number | string
    enable_context_menu: boolean
    enable_dialog: boolean
    force_show_latest_kyou_info: boolean
    is_image_request_to_thumb_size: boolean
    // IDFKyouViewへ中継する。trueなら enable_dialog=false でもMarkDownリンクのダイアログを開く
    enable_md_link_dialog?: boolean
}
