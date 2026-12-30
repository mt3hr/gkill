'use strict'

// 検索条件の組み合わせ方。and / or は「全て」と「いずれか」、semantic は意味検索、similar は似た記録（どちらもキーワード欄だけ）
export type SearchLogic = 'and' | 'or' | 'semantic' | 'similar'

export interface SearchLogicToggleProps {
    model_value: SearchLogic
    // 「意味」「類似」も選択肢に出すか。省略すると And / Or の2択
    is_show_semantic?: boolean
    is_show_similar?: boolean
    // 出力した HTML のように、見せるだけで変えられないとき
    is_disabled?: boolean
}
