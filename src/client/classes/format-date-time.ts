import { i18n } from "@/i18n"

export function format_day_of_week(time: Date): string {
    return [i18n.global.t("SUNDAY_TITLE"), i18n.global.t("MONDAY_TITLE"), i18n.global.t("TUESDAY_TITLE"), i18n.global.t("WEDNESDAY_TITLE"), i18n.global.t("THURSDAY_TITLE"), i18n.global.t("FRIDAY_TITLE"), i18n.global.t("SATURDAY_TITLE")][time.getDay()]
}

export function format_time(time: Date) {
    const year: string | number = time.getFullYear()
    let month: string | number = time.getMonth() + 1
    let date: string | number = time.getDate()
    let hour: string | number = time.getHours()
    let minute: string | number = time.getMinutes()
    let second: string | number = time.getSeconds()
    const day_of_week = format_day_of_week(time)
    month = ('0' + month).slice(-2)
    date = ('0' + date).slice(-2)
    hour = ('0' + hour).slice(-2)
    minute = ('0' + minute).slice(-2)
    second = ('0' + second).slice(-2)
    return year + '/' + month + '/' + date + '(' + day_of_week + ')' + ' ' + hour + ':' + minute + ':' + second
}

/** 一覧の行など、幅の狭い場所用の短い日時（"12/22(火) 20:00"）。今年でなければ年も付ける。秒は出さない */
export function format_short_time(time: Date): string {
    const pad2 = (n: number): string => ('0' + n).slice(-2)
    const year = time.getFullYear() === new Date(Date.now()).getFullYear() ? '' : time.getFullYear() + '/'
    return `${year}${pad2(time.getMonth() + 1)}/${pad2(time.getDate())}(${format_day_of_week(time)}) ${pad2(time.getHours())}:${pad2(time.getMinutes())}`
}

/**
 * 一覧の行に出す、日時をまとめた1行（"開始 12/22(火) 20:00　終了 12/22(火) 21:00"）。値の無い日時は飛ばす。
 * parts は [見出しの文言のキー, 日時] で、書いた順に並べる
 */
export function format_time_line(parts: Array<[string, Date | null | undefined]>): string {
    return parts
        .flatMap(([label_key, time]) => time ? [`${i18n.global.t(label_key)} ${format_short_time(time)}`] : [])
        .join('　')
}

export function format_number(n: number): string {
    const locale = (i18n.global.locale as unknown as { value: string }).value || i18n.global.locale || 'ja'
    return new Intl.NumberFormat(locale).format(n)
}

/**
 * 0時からの経過ミリ秒を時刻として "HH:mm" に整形する。
 * 経過時間ではなく時刻を出すためのものなので format_duration とは使い分けること。
 */
export function format_time_of_day(milli_second_of_day: number | null): string {
    if (milli_second_of_day === null || !Number.isFinite(milli_second_of_day)) {
        return ""
    }
    const total_minutes = Math.round(milli_second_of_day / 60_000)
    // 59分30秒以降を丸めると24:00になるので0時へ戻す
    const minutes_in_day = ((total_minutes % 1_440) + 1_440) % 1_440
    const hours = Math.floor(minutes_in_day / 60)
    const minutes = minutes_in_day % 60
    return ('0' + hours).slice(-2) + ':' + ('0' + minutes).slice(-2)
}

/**
 * format_duration が「N日 N時間 N分」と「（N.NN時間）」の間に入れる区切り。
 * 以前はここに HTML の <br> をそのまま埋めていたが、表示側は {{ }} 補間なので
 * タグを取り除き忘れた画面ではタグが文字として見えていた（Dnoteの集計リスト・相関グラフ）。
 * 本物の改行にしてあるので、取り除き忘れても white-space がデフォルトのままなら空白1個にまとめられる。
 * 改行として見せたい場所だけが white-space: pre-line で opt-in する。
 */
export const DURATION_LINE_SEPARATOR = "\n"

/** 集計値の文字列を1行にまとめる。グラフのツールチップなど、改行が意味を持たない場所で使う */
export function to_single_line(text: string): string {
    return text.replaceAll(DURATION_LINE_SEPARATOR, " ")
}

export function format_duration(duration_milli_second: number | null): string {
    if (!duration_milli_second || duration_milli_second === 0) {
        return ""
    }
    const total_seconds = Math.floor(duration_milli_second / 1000)
    const days = Math.floor(total_seconds / 86_400)
    const hours = Math.floor((total_seconds % 86_400) / 3_600)
    const minutes = Math.floor((total_seconds % 3_600) / 60)
    const seconds = total_seconds % 60
    const trimed_hours = Math.floor((total_seconds) / 3_600 * 100) / 100

    let diff_str = ""
    if (days !== 0) {
        if (diff_str !== "") {
            diff_str += " "
        }
        diff_str += days + i18n.global.t("DAY_SUFFIX")
    }
    if (hours !== 0) {
        if (diff_str !== "") {
            diff_str += " "
        }
        diff_str += hours + i18n.global.t("HOUR_SUFFIX")
    }
    if (minutes !== 0) {
        if (diff_str !== "") {
            diff_str += " "
        }
        diff_str += minutes + i18n.global.t("MINUTE_SUFFIX")
    }
    if (diff_str === "") {
        diff_str += seconds + i18n.global.t("SECOND_SUFFIX")
    }
    if (diff_str !== "") {
        diff_str += DURATION_LINE_SEPARATOR + "（" + trimed_hours + i18n.global.t("HOUR_SUFFIX") + "）"
    }
    return diff_str
}
