import type { GkillAPI } from "../../classes/api/gkill-api"
import type { ApplicationConfig } from "../../classes/datas/config/application-config"

export default interface FindQueryEditorDialogProps {
    gkill_api: GkillAPI
    application_config: ApplicationConfig
    // キーワード欄で「意味」と「類似」を選べるか（keyword-query-props.ts）
    is_semantic_selectable?: boolean
    // 条件を組み合わせられるか。組み合わせた条件を使える所（ライフログビューの保存した検索条件）だけで true にする
    is_combination_available?: boolean
}