'use strict'

import { computed, toRaw, type ComputedRef } from 'vue'
import { i18n } from '@/i18n'
import type { Kyou } from '@/classes/datas/kyou'

/** 記録の件数。終わった打刻は開始と終了の2行で出るので、行の数とは違うことがある */
export function count_unique_kyous(kyous: ReadonlyArray<Kyou>): number {
    const ids = new Set<string>()
    for (const kyou of kyous) {
        ids.add(kyou.id)
    }
    return ids.size
}

/** 一覧の件数の表示。行の数と記録の件数が違うときだけ、両方を出す */
export function format_kyou_count(row_count: number, item_count: number): string {
    if (row_count === item_count) {
        return `${row_count}${i18n.global.t('N_COUNT_ITEMS_TITLE')}`
    }
    return i18n.global.t('N_ROWS_N_ITEMS_TITLE', [row_count, item_count])
}

/**
 * 一覧の件数の表示を返す。行の足し引き（配列はそのままで長さが変わる）でも数え直す。
 * 数十万件を数えることがあるので、リアクティブでない元の配列を読む。
 */
export function useKyouCountText(kyous: () => Array<Kyou> | null | undefined): ComputedRef<string> {
    return computed(() => {
        const row_count = kyous()?.length ?? 0
        return format_kyou_count(row_count, count_unique_kyous(toRaw(kyous() ?? [])))
    })
}
