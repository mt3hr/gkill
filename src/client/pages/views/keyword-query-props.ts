'use strict'

import type { SidebarProps } from "./sidebar-props"

export interface KeywordQueryProps extends SidebarProps {
    // 「意味」と「類似」を選べる場所か。記録を並べて見る検索条件でだけ true にする。
    // ダッシュボードの集計や関連情報のように、件数や「いちばん近い時刻の1件」を見る条件では意味をなさない
    is_semantic_selectable?: boolean
    // 直前の検索で、意味検索用のデータが未作成で探せなかった記録の数
    semantic_pending_count?: number
}
