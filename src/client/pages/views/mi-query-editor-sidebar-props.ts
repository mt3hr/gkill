'use strict'

import type { MiSidebarProps } from "./mi-sidebar-props"

export interface MiQueryEditorSidebarProps extends MiSidebarProps {
    app_title_bar_height: number
    app_content_height: number
    app_content_width: number
    // フォーカスしている列の検索で、意味検索用のデータが未作成で探せなかった記録の数
    semantic_pending_count: number
}
