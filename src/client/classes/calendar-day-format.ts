'use strict'

/**
 * 月表示のカレンダー（v-calendar）の日付の書式。数字だけにする。
 * Vuetify のデフォルトは言語に合わせて「13日」のように単位を付け、狭いマスでは2行に割れる。
 */
export function calendar_day_format(timestamp: { day: number }): string {
    return String(timestamp.day)
}
