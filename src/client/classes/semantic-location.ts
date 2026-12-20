import { i18n } from '@/i18n'

/** 意味検索で、検索文にいちばん近かったファイルの中の場所（サーバの req_res.SemanticLocation） */
export interface SemanticLocation {
    /** page:3・entry:a.txt/line:12・time:12.5 など */
    locator: string
    /** そこに書いてある文の始めのほう。画像・動画・録音には無い */
    text?: string
}

const MESSAGE_KEYS: Record<string, string> = {
    page: 'SEMANTIC_LOCATION_PAGE_MESSAGE',
    line: 'SEMANTIC_LOCATION_LINE_MESSAGE',
    paragraph: 'SEMANTIC_LOCATION_PARAGRAPH_MESSAGE',
    slide: 'SEMANTIC_LOCATION_SLIDE_MESSAGE',
    notes: 'SEMANTIC_LOCATION_SLIDE_NOTES_MESSAGE',
}

function format_seconds(seconds: string): string {
    const total = Math.floor(Number(seconds))
    return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`
}

/** 場所を画面に出す文にする。圧縮ファイルの中なら、先に中のファイル名を付ける */
export function format_semantic_locator(locator: string): string {
    const found = /^(?:(.*)\/)?(page|line|paragraph|sheet|slide|notes|time):([^]*)$/.exec(locator)
    // sheet:表1!A1:F40 のように、値の中に「/」や「:」が入ることがあるので、種類の名前は後ろから探す（(.*) が長いほうを取る）
    const inner_files = (found === null ? locator : (found[1] ?? '')).replace(/(^|\/)entry:/g, '$1')
    if (found === null) {
        return inner_files
    }
    const [, , kind, value] = found
    let place = value
    if (kind === 'time') {
        place = value.split('-').map(format_seconds).join('–')
    } else if (kind in MESSAGE_KEYS) {
        place = i18n.global.t(MESSAGE_KEYS[kind], { number: value })
    }
    return inner_files === '' ? place : `${inner_files} ${place}`
}
