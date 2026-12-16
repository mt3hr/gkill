'use strict'

import type { GkillPropsBase } from "./gkill-props-base"
import type { SidebarProps } from "./sidebar-props"

export interface RykvQueryEditorSidebarProps extends GkillPropsBase, SidebarProps {
    app_title_bar_height: number
    app_content_height: number
    app_content_width: number
    // フォーカスしている列の検索で、意味検索用のデータが未作成で探せなかった記録の数
    semantic_pending_count: number
}
