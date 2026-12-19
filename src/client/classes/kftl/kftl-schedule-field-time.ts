'use strict'

import { i18n } from '@/i18n'
import { parse_kftl_date_time } from './kftl-date-time'
import { KFTL_ASCII_TIMEIS_TIME_PREFIX, matches_prefix } from './kftl-prefixes'

/**
 * Mi / MiReKyou の予定日時欄（見積開始・見積終了・期限）の1行を読む。
 *
 * 行頭の「？」「?」は**例外を投げる**。行の解釈が例外を投げると、その行は
 * `get_invalid_line_indexs` に検出されてピンクになり、保存も止まる。
 *
 * 以前は関連時刻と同じプレフィックスとしてエラーを出さずに取り除いていたが、取り除いたあとにパースへ
 * 失敗しても null を返して未設定として無視する作りなので、「？18:00」の打ち間違いも
 * 「？？」（繰り返しブロック）の書き損じも、エラーも警告も出ないまま日付だけが
 * 入らないまま失われていた。取り除く前にエラーにする。Mi は related_time を持たないので、
 * この欄に関連時刻のプレフィックスを書けること自体に意味が無い。
 *
 * 空行は未設定（null）。それ以外の読めない行も今までどおり未設定として扱う
 * （日時として読めない行を一律に行エラーにすると、これまで使えていた多くの書き方が使えなくなるため、
 * そこは変えない）。
 *
 * Mirrors: parseScheduleFieldTime (src/server/gkill/api/kftl/kftl_related_time_statement_line.go)
 */
export function parse_schedule_field_time(line_text: string): Date | null {
    if (matches_prefix(line_text, "KFTL_TIMEIS_TIME_PREFIX", KFTL_ASCII_TIMEIS_TIME_PREFIX)) {
        throw new Error(i18n.global.t("KFTL_SCHEDULE_TIME_PREFIX_NOT_ALLOWED_MESSAGE_TITLE"))
    }
    if (line_text.trim() === "") {
        return null
    }
    return parse_kftl_date_time(line_text)
}
