'use strict'

import type { SidebarProps } from "./sidebar-props"

export interface TagQueryProps extends SidebarProps {
    /**
     * 見出しの「タグ」のチェックを外せるようにする（rykv / mi / 記録ビューのサイドバー）。
     * 外すとタグで絞らない（`tags: null`）。検索条件エディタ（保存条件・集計など）は渡さず、今までどおり外せない
     */
    is_use_toggleable?: boolean
}
