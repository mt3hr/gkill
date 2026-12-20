'use strict'

import { hasInjectionContext, inject, provide, type InjectionKey } from 'vue'

const similar_kyous_column_key: InjectionKey<boolean> = Symbol('similar_kyous_column')

/**
 * ライフログビューが呼ぶ。中の画面やダイアログで選んだ「類似検索」を、ダイアログで開かせずに、
 * `requested_open_rykv_dialog` でライフログビューまで上げさせる（右端に列を足して開く）。
 */
export function provide_similar_kyous_column(): void {
    provide(similar_kyous_column_key, true)
}

/** ライフログビューの中か。setup の中で呼ぶ。false なら、その場のダイアログで開く */
export function is_in_similar_kyous_column_view(): boolean {
    return hasInjectionContext() && inject(similar_kyous_column_key, false)
}
