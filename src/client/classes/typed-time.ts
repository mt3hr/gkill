'use strict'

function pad2(value: number): string {
    return String(value).padStart(2, '0')
}

/**
 * 時刻欄にキーボードで打った文字を、欄が持つ時刻の文字列（"09:30" / 秒を打ったときだけ "09:30:15"）へ直す。
 *
 * 受け付ける形: `9` / `9:30` / `09:30:15` / `930` / `0930` / `093015`（全角の数字とコロンも可）。
 * 空なら ""（未入力）、時刻として読めなければ null を返す。秒が 0 なら秒を付けない
 * （時刻ピッカーが入れる形 "HH:mm" とそろえる）。
 */
export function parse_typed_time(text: string): string | null {
    const s = text.normalize('NFKC').trim()
    if (s === "") {
        return ""
    }
    let hour: number
    let minute: number
    let second: number
    const with_colon = /^(\d{1,2})(?::(\d{1,2}))?(?::(\d{1,2}))?$/.exec(s)
    const digits_only = /^\d{3,6}$/.exec(s)
    if (with_colon) {
        hour = Number(with_colon[1])
        minute = with_colon[2] === undefined ? 0 : Number(with_colon[2])
        second = with_colon[3] === undefined ? 0 : Number(with_colon[3])
    } else if (digits_only && s.length !== 5) {
        // 3〜4桁は「時分」（930 → 9:30）、6桁は「時分秒」
        const hm = s.length === 6 ? s.slice(0, 4) : s
        hour = Number(hm.slice(0, -2))
        minute = Number(hm.slice(-2))
        second = s.length === 6 ? Number(s.slice(4)) : 0
    } else {
        return null
    }
    if (hour > 23 || minute > 59 || second > 59) {
        return null
    }
    return `${pad2(hour)}:${pad2(minute)}` + (second === 0 ? "" : `:${pad2(second)}`)
}
