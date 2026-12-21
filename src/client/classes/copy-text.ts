'use strict'

import { i18n } from '@/i18n'
import { GkillMessage } from '@/classes/api/gkill-message'

/**
 * 文字をクリップボードへ入れる。入れられたかどうかを返す。
 *
 * navigator.clipboard は https か localhost でしか使えない（http の LAN 内アドレスで開くと無い）ので、
 * 使えないときは昔からあるコピーの命令を試す。
 */
export async function write_clipboard_text(text: string): Promise<boolean> {
    try {
        await navigator.clipboard.writeText(text)
        return true
    } catch (_e) {
        return copy_by_selection(text)
    }
}

/** 見えない入力欄を選んでコピーの命令を出す。フォーカスは元の場所へ戻す */
function copy_by_selection(text: string): boolean {
    if (typeof document === 'undefined' || typeof document.execCommand !== 'function') {
        return false
    }
    const focused = document.activeElement
    const textarea = document.createElement('textarea')
    textarea.value = text
    // readonly にしないと、スマートフォンでキーボードが出る
    textarea.readOnly = true
    textarea.style.position = 'fixed'
    textarea.style.top = '0'
    textarea.style.opacity = '0'
    document.body.appendChild(textarea)
    try {
        textarea.select()
        return document.execCommand('copy')
    } catch (_e) {
        return false
    } finally {
        textarea.remove()
        if (focused instanceof HTMLElement) {
            focused.focus()
        }
    }
}

/**
 * 文字をコピーし、できたときだけ「コピーしました」の通知を返す。
 *
 * できなかったときは、選んで手動でコピーできる入力欄を出して、空の配列を返す。
 * navigator.clipboard.writeText を直接呼んで結果を待たないと、コピーできていないのに
 * 「コピーしました」と出る（convention-source-scan.test.ts が検査する）。
 */
export async function copy_text(text: string, message_code: string, message_key: string): Promise<Array<GkillMessage>> {
    // 空の欄を押しただけのとき。クリップボードの中身を消さず、通知も出さない
    if (text === '') {
        return []
    }
    if (!await write_clipboard_text(text)) {
        window.prompt(i18n.global.t('FAILED_COPY_MESSAGE'), text)
        return []
    }
    const message = new GkillMessage()
    message.message_code = message_code
    message.message = i18n.global.t(message_key)
    return [message]
}
