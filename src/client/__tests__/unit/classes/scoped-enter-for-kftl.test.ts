/**
 * 文字を入れる欄の外で Enter を押すとメモ帳が開く、の対象と対象外。
 *
 * Tab で選んだリンクの Enter までメモ帳に使うと、キーボードだけではリンクを開けない。
 */
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { createApp, defineComponent, h, ref, type App } from 'vue'
import { useScopedEnterForKFTL } from '@/classes/use-scoped-enter-for-kftl'

describe('useScopedEnterForKFTL', () => {
    const open_kftl = vi.fn()
    let app: App

    beforeEach(() => {
        open_kftl.mockClear()
        document.body.innerHTML = '<a id="link" href="https://example.com/"><span id="in_link">リンク</span></a><a id="no_href" tabindex="0">飛び先なし</a><button id="button">ボタン</button><input id="input"><div id="host"></div>'
        app = createApp(defineComponent({
            setup() {
                useScopedEnterForKFTL(ref(null), open_kftl)
                return () => h('div')
            },
        }))
        app.mount('#host')
    })
    afterEach(() => {
        app.unmount()
        document.body.innerHTML = ''
    })

    function press_enter(selector: string): KeyboardEvent {
        const element = document.querySelector<HTMLElement>(selector)!
        element.focus()
        const event = new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true })
        element.dispatchEvent(event)
        return event
    }

    test.each(['#link', '#in_link'])('リンク（%s）の上ではメモ帳を開かず、ブラウザに任せる', (selector) => {
        const event = press_enter(selector)
        expect(open_kftl).not.toHaveBeenCalled()
        expect(event.defaultPrevented, '止めるとリンクが開かない').toBe(false)
    })

    test.each(['body', '#button', '#no_href'])('リンク以外（%s）では今までどおりメモ帳を開く', (selector) => {
        const event = press_enter(selector)
        expect(open_kftl).toHaveBeenCalledTimes(1)
        expect(event.defaultPrevented).toBe(true)
    })

    test('文字を入れる欄ではメモ帳を開かない', () => {
        press_enter('#input')
        expect(open_kftl).not.toHaveBeenCalled()
    })
})
