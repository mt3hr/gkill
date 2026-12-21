/**
 * メモ帳の行ラベルの高さに使う「折り返して何行になるか」（kftl-statement-line.ts の count_wrapped_lines）。
 * jsdom はレイアウトしないので、見えない要素の高さを文字数から決めるモックで、測り方の配線を確かめる。
 * 実際の折り返しは E2E の画面で確かめる。
 */
import { afterEach, describe, expect, test, vi } from 'vitest'
import { count_wrapped_lines } from '@/classes/kftl/kftl-statement-line'

const LINE_HEIGHT = 24
const CHARS_PER_LINE = 10

function make_textarea(client_width: number): HTMLTextAreaElement {
    const textarea = document.createElement('textarea')
    Object.defineProperty(textarea, 'clientWidth', { value: client_width })
    document.body.appendChild(textarea)
    return textarea
}

afterEach(() => {
    vi.restoreAllMocks()
    document.body.innerHTML = ''
})

describe('count_wrapped_lines', () => {
    test('見えない要素の高さを1行の高さで割る', () => {
        vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
            const length = this.textContent?.length ?? 0
            return { height: Math.max(1, Math.ceil(length / CHARS_PER_LINE)) * LINE_HEIGHT } as DOMRect
        })
        const textarea = make_textarea(300)
        expect(count_wrapped_lines(textarea, '短い')).toBe(1)
        expect(count_wrapped_lines(textarea, 'a'.repeat(25))).toBe(3)
        expect(count_wrapped_lines(textarea, '')).toBe(1)
        // 見えない要素は1つだけ置いて使い回す
        expect(document.querySelectorAll('#kftl-wrapped-line-mirror').length).toBe(1)
    })

    test('幅や高さが測れないときは null（呼び出し元が見積もる）', () => {
        expect(count_wrapped_lines(make_textarea(0), 'abc')).toBe(null)
        vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(() => ({ height: 0 } as DOMRect))
        expect(count_wrapped_lines(make_textarea(300), 'abc')).toBe(null)
    })
})
