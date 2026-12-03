'use strict'

import type { GkillAPI } from "@/classes/api/gkill-api"
import type { ApplicationConfig } from "@/classes/datas/config/application-config"
import type { SidebarProps } from "./sidebar-props"

export interface RepQueryProps extends SidebarProps {
    application_config: ApplicationConfig
    gkill_api: GkillAPI
    /**
     * 見出しの「記録保存場所」のチェックを外せるようにする（rykv のサイドバー）。
     * 外すと記録保存場所で絞らない（`reps: null`）。検索条件エディタは渡さず、今までどおり外せない
     */
    is_use_toggleable?: boolean
}
