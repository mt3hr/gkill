'use strict'

import moment from 'moment'

/** 日付欄に出す文字（"2026-01-31"）。未入力は "" */
export function format_date_text(date: Date | null): string {
    return date ? moment(date).format('YYYY-MM-DD') : ""
}

/**
 * 日付欄にキーボードで打った文字を、その日の 0:00 の Date へ直す。
 *
 * 受け付ける形: `2026-01-31` / `2026/1/31` / `2026.1.31` / `20260131`、
 * 年を省いた `1/31` / `1-31` / `0131`（今年として読む）。全角の数字と記号も可。
 * 順は「年・月・日」だけ（欄に出る形とそろえる）。空の文字と、実在しない日（2/30 など）は null を返す。
 */
export function parse_typed_date(text: string, now: Date = new Date()): Date | null {
    const s = text.normalize('NFKC').trim()
    const matched = /^(?:(\d{4})([-/.]))?(\d{1,2})[-/.](\d{1,2})$/.exec(s)
        ?? /^(\d{4})?()(\d{2})(\d{2})$/.exec(s)
    if (!matched) {
        return null
    }
    const year = matched[1] === undefined ? now.getFullYear() : Number(matched[1])
    const month = Number(matched[3])
    const day = Number(matched[4])
    // 西暦 1000 年より前は打ち間違いとして読まない（期間の日付欄と同じ。use-calendar-query.ts）
    if (year < 1000) {
        return null
    }
    const date = new Date(year, month - 1, day)
    // Date は 2/30 を 3/2 に直してしまうので、打ったとおりの日になったかを確かめる
    if (date.getMonth() !== month - 1 || date.getDate() !== day) {
        return null
    }
    return date
}
