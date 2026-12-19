'use strict'

// 検索条件の組み合わせ方。and / or は「全て」と「いずれか」、semantic は意味検索（キーワード欄だけ）
export type SearchLogic = 'and' | 'or' | 'semantic'

export interface SearchLogicToggleProps {
    model_value: SearchLogic
    // 「意味」も選択肢に出すか。省略すると And / Or の2択
    is_show_semantic?: boolean
}
