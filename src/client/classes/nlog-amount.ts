import { GkillErrorCodes } from '@/classes/api/message/gkill_error'

/**
 * 支出の金額欄を読んだ結果。読めたら送る数値、読めなければ出すエラーのコードと i18n キー。
 */
export type NlogAmountParseResult =
    | { ok: true, amount: number }
    | { ok: false, error_code: GkillErrorCodes, message_key: string }

/**
 * 支出の金額欄の値を、送る金額（整数）へ直す。追加画面と編集画面の両方がこれを通す。
 *
 * 金額は整数だけが仕様（DB の AMOUNT・MCP のスキーマ・メモ帳の支出がすべて整数）。
 * サーバの書き込みも金額を整数でしか読まないので、`1.5` のような小数をそのまま送ると
 * 書き込みで失敗する。送る前にここで止めて、何が悪いかを画面に出す。
 *
 * - 空・数値として読めない → 未入力（`nlog_amount_is_blank`）
 * - 小数・安全に表せない大きさ → 整数でない（`nlog_amount_is_not_integer`）
 * - 負の整数は通す（返金・払い戻しを負の金額で書く使い方がある）
 *
 * v-text-field（type="number"）は文字列を返すので、数値と文字列の両方を受ける。
 * 編集画面は文字列のまま送っていたので、送る値は必ずここで返す数値を使うこと。
 */
export function parse_nlog_amount(input: number | string | null | undefined): NlogAmountParseResult {
    if (input === null || input === undefined || input.toString().trim() === "") {
        return { ok: false, error_code: GkillErrorCodes.nlog_amount_is_blank, message_key: "NLOG_AMOUNT_IS_BLANK_MESSAGE" }
    }
    const amount = Number(input)
    if (Number.isNaN(amount)) {
        return { ok: false, error_code: GkillErrorCodes.nlog_amount_is_blank, message_key: "NLOG_AMOUNT_IS_BLANK_MESSAGE" }
    }
    // サーバは 64 ビット整数で読むが、JS の数値が正しく運べる整数は安全な整数の範囲まで
    if (!Number.isSafeInteger(amount)) {
        return { ok: false, error_code: GkillErrorCodes.nlog_amount_is_not_integer, message_key: "NLOG_AMOUNT_IS_NOT_INTEGER_MESSAGE" }
    }
    return { ok: true, amount }
}
