/**
 * 記録の中のクリックで、ブラウザの動作を残すかどうかの判定のテスト。
 * 実際のブラウザで input の checked が食い違わないことは task-checkbox-state.spec.ts が見る
 * （jsdom の click() では、不具合があっても食い違いが起きない）。
 */
import { describe, expect, it } from 'vitest'
import { keep_click_default, prevent_click_default } from '@/classes/click-default-action'

function new_click(): MouseEvent {
    return new MouseEvent('click', { bubbles: true, cancelable: true })
}

describe('click-default-action', () => {
    it('何もしなければ、親がブラウザの動作を止める', () => {
        const e = new_click()
        prevent_click_default(e)
        expect(e.defaultPrevented).toBe(true)
    })

    it('子が残すと決めたクリックは、親が何重でも止めない', () => {
        const e = new_click()
        keep_click_default(e)
        prevent_click_default(e)
        prevent_click_default(e)
        expect(e.defaultPrevented).toBe(false)
    })

    it('残すのはそのクリックだけで、次のクリックには影響しない', () => {
        keep_click_default(new_click())
        const next = new_click()
        prevent_click_default(next)
        expect(next.defaultPrevented).toBe(true)
    })
})
