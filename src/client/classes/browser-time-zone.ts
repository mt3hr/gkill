'use strict'

/**
 * ブラウザ（端末）の時間帯の名前（"Asia/Tokyo" など）。分からなければ ""。
 * メモ帳の要求に付けて送り、サーバはこの時間帯で書いた日時を読む（無ければサーバの時間帯）。
 */
export function browser_time_zone(): string {
    try {
        return Intl.DateTimeFormat().resolvedOptions().timeZone ?? ""
    } catch {
        return ""
    }
}
