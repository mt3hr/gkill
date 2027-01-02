'use strict'

// カレンダー（件数・カレンダー）と地図（経路・訪問・記録）の、日付の見出しの書式。
// 画面ごとに作ると、並べて開いたときに区切り文字や年の付け方が食い違うのでここにまとめる。
// 文字の大きさと行の高さは gkill-global.css の date_heading_button / date_heading_row

const pad2 = (n: number): string => ('0' + n.toString()).slice(-2)

/** 見出しの行と、表示の切替の行の高さ（px）。gkill-global.css の date_heading_row と同じ値にする */
export const DATE_HEADING_ROW_HEIGHT = 44

/** 「2026/08」 */
export function format_month_heading(date: Date): string {
    return `${date.getFullYear()}/${pad2(date.getMonth() + 1)}`
}

/** 「2026/08/03」。omits_year なら「08/03」 */
export function format_date_heading(date: Date, omits_year: boolean = false): string {
    const month_day = `${pad2(date.getMonth() + 1)}/${pad2(date.getDate())}`
    return omits_year ? month_day : `${date.getFullYear()}/${month_day}`
}

/**
 * 「2026/08/03 - 08/09」。1日だけなら「2026/08/03」、年をまたぐなら終わりにも年を付ける。
 * omits_year は幅の狭い画面用で、どちらの年も付けない。
 */
export function format_date_range_heading(start: Date, end: Date, omits_year: boolean = false): string {
    const is_same_year = start.getFullYear() === end.getFullYear()
    const start_heading = format_date_heading(start, omits_year)
    if (is_same_year && start.getMonth() === end.getMonth() && start.getDate() === end.getDate()) {
        return start_heading
    }
    return `${start_heading} - ${format_date_heading(end, omits_year || is_same_year)}`
}
