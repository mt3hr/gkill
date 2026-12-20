'use strict'

import type { GkillAPI } from "../../classes/api/gkill-api"
import type { ApplicationConfig } from "../../classes/datas/config/application-config"

export interface MiFindQueryEditorDialogProps {
    gkill_api: GkillAPI
    application_config: ApplicationConfig
    // キーワード欄で「意味」と「類似」を選べるか（keyword-query-props.ts）
    is_semantic_selectable?: boolean
}
