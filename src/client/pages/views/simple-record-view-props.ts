'use strict'

import type { GkillPropsBase } from "./gkill-props-base"

// 記録ビューはポート(rudbeckia)に載せない（ADR-0423）ので、is_hosted_in_dialog も
// kyou_change_channel も持たない。載せるなら dashboard-view-props.ts と同じ2つが要る
export interface SimpleRecordViewProps extends GkillPropsBase {
    app_title_bar_height: number
    app_content_height: number
    app_content_width: number
    // ApplicationConfigの取得に失敗した。読み込み中オーバーレイを
    // スピナーからエラー表示＋再試行へ差し替えるために使う
    application_config_load_failed: boolean
}
