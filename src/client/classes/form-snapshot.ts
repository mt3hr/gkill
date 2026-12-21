'use strict'

/**
 * 画面の入力欄の今の値を1つの文字列にまとめる（閉じる前の確認で「変わったか」を比べるため）。
 *
 * 部品ごとに値を持ち回らずに、表示されている値そのもので比べる。日付・時刻・ボードの選択は
 * ピッカーやメニューで選んでも、選んだ値が入力欄に出るので、ここで拾える。
 * 選んだタグは入力欄ではなくチップに出るので、チップの文字も含める。
 */
export function take_form_snapshot(root: ParentNode): string {
    const parts: Array<string> = []
    root.querySelectorAll('input, textarea, select').forEach((element) => {
        if (element instanceof HTMLInputElement) {
            if (element.type === 'checkbox' || element.type === 'radio') {
                parts.push(element.checked ? '1' : '0')
            } else if (element.type !== 'hidden' && element.type !== 'file') {
                parts.push(element.value)
            }
        } else if (element instanceof HTMLTextAreaElement || element instanceof HTMLSelectElement) {
            parts.push(element.value)
        }
    })
    root.querySelectorAll('.v-chip').forEach((chip) => {
        parts.push(`chip:${chip.textContent?.trim() ?? ''}`)
    })
    return JSON.stringify(parts)
}
