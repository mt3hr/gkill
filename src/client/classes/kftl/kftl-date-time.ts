'use strict'

import moment from 'moment'

// KFTL の関連時刻・打刻時刻の書式。Go 側 kftl_related_time_statement_line.go の
// dateFormats と対。moment に書式を明示して strict パースすると、欠けた年月日は
// 「今日」で補完される（時刻のみ→当日、月日のみ→現在年）ので Go の修正後挙動と一致する。
// これをやらないとmoment(text) をそのまま使うと new Date での解釈に切り替わり、
//   - 時刻のみ「15:04」→ Invalid Date（拒否）
//   - 月日のみ「1/2 15:04」→ Chromium はデフォルト年2001でエラーも出ずに過去日付
// というブラウザによって違う誤りが起きる。
const KFTL_DATE_TIME_FORMATS = [
    'YYYY-MM-DD HH:mm:ss',
    'YYYY-MM-DDTHH:mm:ss',
    'YYYY/MM/DD HH:mm:ss',
    'YYYY/MM/DDTHH:mm:ss',
    'YYYY-MM-DD HH:mm',
    'YYYY/MM/DD HH:mm',
    'YYYY-MM-DD',
    'YYYY/MM/DD',
    'MM/DD HH:mm',
    'M/D HH:mm',
    'HH:mm:ss',
    'H:mm:ss',
    'HH:mm',
    'H:mm',
]

// is_date_missing_in_year は、うるう年でない年の「2/29 10:00」や「2027/02/29 10:00」のように、
// その年に無い日付かどうか。年を省いた月日は今年で確かめる。
// 先に確かめないと、strict パースで読めなかった後の moment(text) が 3/1 として読む（年を省くと 2001年の 3/1）。
function is_date_missing_in_year(text: string): boolean {
    const match = /^(?:(\d{4})[-/])?(\d{1,2})[-/](\d{1,2})(?!\d)/.exec(text)
    if (!match) {
        return false
    }
    const year = match[1] ? Number(match[1]) : new Date().getFullYear()
    const month_index = Number(match[2]) - 1
    const day = Number(match[3])
    const date = new Date(Date.UTC(year, month_index, day))
    return date.getUTCMonth() !== month_index || date.getUTCDate() !== day
}

// parse_kftl_date_time は KFTL の時刻文字列を Date に変換する。解釈できなければ null。
// まず書式を明示した strict パースを試し（欠けた年月日は当日/現在年で補完）、
// 全書式に一致しないときだけ従来の moment(text) をそのまま使って
// 受け付ける書き方を減らさない（ISOミリ秒付き等の後方互換）。
// ここの結果は行ラベルに使うだけ。保存できるかどうかを決めるのはサーバだけ。
export function parse_kftl_date_time(text: string): Date | null {
    text = text.trim()
    if (is_date_missing_in_year(text)) {
        return null
    }
    const strict = moment(text, KFTL_DATE_TIME_FORMATS, true)
    if (strict.isValid()) {
        return strict.toDate()
    }
    const loose = moment(text)
    if (loose.isValid()) {
        return loose.toDate()
    }
    return null
}
