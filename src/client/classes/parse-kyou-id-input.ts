'use strict'

/**
 * 欄に入れた文字から記録の ID を取り出す。記録のページの URL（/kyou?kyou_id=…）を貼ったときは、その中の ID にする。
 * 文字として読むだけで、URL へは通信しない。
 */
export function parse_kyou_id_input(input: string): string {
    const text = input.trim()
    try {
        return new URL(text, 'http://localhost').searchParams.get('kyou_id')?.trim() || text
    } catch {
        return text
    }
}
