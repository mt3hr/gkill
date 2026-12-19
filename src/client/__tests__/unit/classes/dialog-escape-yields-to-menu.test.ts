/**
 * ダイアログの上で開いたメニューに Escape を譲る。
 *
 * gkill のダイアログは Teleport の div で、Vuetify の overlay ではない。
 * `use-dialog-history-stack.ts` は window の capture で Escape を受けて最前面のダイアログを閉じ、
 * stopPropagation する。Vuetify のメニュー(日付・時刻ピッカー、v-select の候補、コンテキストメニュー)は
 * window の bubble で Escape を受けて自分を閉じるので、譲らないとメニューへ届かない。
 * 時刻ピッカーで Escape を押すと、ピッカーではなく追加ダイアログのほうが閉じて入力が消えていた。
 * フローティングダイアログ(`use-floating-dialog.ts`)も自分の要素で Escape を受けて閉じる。メニューはダイアログの
 * 要素の中に描かれるので、こちらにも同じ判定が要る(片方だけでは、実際の画面ではダイアログが閉じたままだった)。
 */
import { describe, test, expect, afterEach } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'

import { has_open_vuetify_menu } from '@/classes/use-dialog-history-stack'

function append_overlay(class_names: Array<string>): HTMLElement {
    const element = document.createElement('div')
    element.classList.add('v-overlay', ...class_names)
    document.body.appendChild(element)
    return element
}

describe('has_open_vuetify_menu', () => {
    afterEach(() => {
        document.body.innerHTML = ''
    })

    test('開いているメニューがあれば真', () => {
        append_overlay(['v-menu', 'v-overlay--active'])
        expect(has_open_vuetify_menu()).toBe(true)
    })

    test('閉じたメニュー(退場後に DOM に残るもの)は数えない', () => {
        append_overlay(['v-menu'])
        expect(has_open_vuetify_menu()).toBe(false)
    })

    test('tooltip は手前にあってもダイアログの Escape を止めない', () => {
        append_overlay(['v-tooltip', 'v-overlay--active'])
        expect(has_open_vuetify_menu()).toBe(false)
    })

    test('メニューが無ければ false', () => {
        expect(has_open_vuetify_menu()).toBe(false)
    })
})

describe('Escape のリスナの順序', () => {
    test('メニューの判定は、ダイアログを閉じる前・stopPropagation の前にある', () => {
        const source = readFileSync(resolve(__dirname, '../../../classes/use-dialog-history-stack.ts'), 'utf-8')
        const listener_start = source.indexOf('function ensure_esc_listener_installed')
        expect(listener_start).toBeGreaterThan(-1)
        const listener = source.slice(listener_start)
        const menu_check = listener.indexOf('if (has_open_vuetify_menu()) return')
        const stop = listener.indexOf('e.stopPropagation()')
        const close = listener.indexOf('close_top_dialog()')
        expect(menu_check).toBeGreaterThan(-1)
        expect(stop).toBeGreaterThan(menu_check)
        expect(close).toBeGreaterThan(menu_check)
    })

    test('フローティングダイアログ自身の Escape も、メニューの判定が stopPropagation と onEscape の前にある', () => {
        const source = readFileSync(resolve(__dirname, '../../../classes/use-floating-dialog.ts'), 'utf-8')
        const handler_start = source.indexOf('function attach_escape_handler')
        expect(handler_start).toBeGreaterThan(-1)
        const handler = source.slice(handler_start, source.indexOf('function detach_escape_handler'))
        const menu_check = handler.indexOf('if (has_open_vuetify_menu()) return')
        const stop = handler.indexOf('e.stopPropagation()')
        const escape = handler.indexOf('opts?.onEscape?.()')
        expect(menu_check).toBeGreaterThan(-1)
        expect(stop).toBeGreaterThan(menu_check)
        expect(escape).toBeGreaterThan(menu_check)
    })
})
