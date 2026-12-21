'use strict'

import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue'

/**
 * 一覧の行に収まる行数を数え、はみ出す長い本文の最後に続きの記号（…）を出すための値を返す。
 *
 * 一覧の行（.kyou_in_list）は高さが固定で、はみ出した分は切れて見えなくなる。何も出さないと、
 * 本文がそこで終わっているように見える。タグの行が後から出て本文が下がることもあるので、
 * 記録のカード（.kyou_view_root）の大きさが変わるたびに数え直す。
 * 行の外（詳細・ダイアログ）では null のままで、全文を出す。
 *
 * 戻り値は CSS の -webkit-line-clamp に渡す。
 */
export function useClampTextToRow(text_element: Ref<HTMLElement | null>): Ref<number | null> {
    const max_lines: Ref<number | null> = ref(null)
    let observer: ResizeObserver | null = null

    function update(row: Element): void {
        const element = text_element.value
        if (!element) {
            return
        }
        const line_height = Number.parseFloat(getComputedStyle(element).lineHeight)
        const available = row.getBoundingClientRect().bottom - element.getBoundingClientRect().top
        if (!Number.isFinite(line_height) || line_height <= 0) {
            return
        }
        // 1行も入らないときも、0 は「制限なし」の意味になるので 1 にする
        max_lines.value = Math.max(1, Math.floor(available / line_height))
    }

    onMounted(() => {
        const row = text_element.value?.closest('.kyou_in_list')
        if (!row || typeof ResizeObserver === 'undefined') {
            return
        }
        update(row)
        observer = new ResizeObserver(() => update(row))
        // リポストは元の記録を中に描くので、外側のカードも見る
        for (let card = text_element.value?.closest('.kyou_view_root'); card && row.contains(card); card = card.parentElement?.closest('.kyou_view_root')) {
            observer.observe(card)
        }
    })

    onBeforeUnmount(() => {
        observer?.disconnect()
        observer = null
    })

    return max_lines
}
