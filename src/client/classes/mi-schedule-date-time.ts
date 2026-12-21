'use strict'

/** タスクの予定日時の欄。日付だけを入れたときの時刻が違う */
export type MiScheduleField = 'start' | 'end' | 'limit'

/**
 * タスクの予定日時で、日付だけが入っているときに使う時刻を補う。
 *
 * 開始はその日の 0:00、終了と期限はその日の 23:59。「金曜まで」のつもりで日付だけを入れた期限が、
 * 金曜の始まりで切れないようにする。メモ帳の予定日時欄（サーバの parseScheduleFieldTime）も同じ時刻にそろえている。
 * 日付が無い・時刻が入っているときは、時刻をそのまま返す（時刻だけの入力は呼び出し側がエラーにする）。
 */
export function fill_mi_schedule_time(date_string: string, time_string: string, field: MiScheduleField): string {
    if (date_string === "" || time_string !== "") {
        return time_string
    }
    return field === 'start' ? "00:00:00" : "23:59:00"
}
