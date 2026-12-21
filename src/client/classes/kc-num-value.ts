/**
 * 数値記録の数値欄の値を、送る数値へ直す。追加画面と編集画面の両方がこれを通す。
 *
 * v-text-field（type="number"）は書き換えると文字列を返す。文字列のまま送ると `064.2` のような
 * JSON の数値として正しくない形になり、サーバが本文を読めずに保存できない。
 * 空欄も `''` で来るので、`null` との比較だけでは見つからない。
 *
 * @returns 送る数値。空・数値として読めない・大きすぎて表せないときは null（呼び出し元が入力エラーを出す）
 */
export function parse_kc_num_value(input: number | string | null | undefined): number | null {
    if (input === null || input === undefined || input.toString().trim() === "") {
        return null
    }
    const num_value = Number(input)
    return Number.isFinite(num_value) ? num_value : null
}
