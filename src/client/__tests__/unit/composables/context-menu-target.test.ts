/**
 * 右クリック（長押し）のメニューが開いている記録の印（use-context-menu-target.ts）。
 */
import { afterEach, describe, expect, test } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { useContextMenuTarget } from '@/classes/use-context-menu-target'

const wrappers = new Array<VueWrapper>()
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()) })

function use_target() {
    let result: ReturnType<typeof useContextMenuTarget> | null = null
    wrappers.push(mount(defineComponent({
        setup() {
            result = useContextMenuTarget()
            return () => null
        },
    })))
    return result as unknown as ReturnType<typeof useContextMenuTarget>
}

describe('useContextMenuTarget', () => {
    test('メニューを開いたら印が付き、次にどこかを押したら外れる', () => {
        const target = use_target()
        target.mark_context_menu_target()
        expect(target.is_context_menu_target.value).toBe(true)
        document.body.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }))
        expect(target.is_context_menu_target.value).toBe(false)
    })

    test('Escape で外れる。ほかのキーでは外れない', () => {
        const target = use_target()
        target.mark_context_menu_target()
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown' }))
        expect(target.is_context_menu_target.value).toBe(true)
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
        expect(target.is_context_menu_target.value).toBe(false)
    })

    test('別の記録のメニューを開くと、前の記録の印は外れる', () => {
        const first = use_target()
        const second = use_target()
        first.mark_context_menu_target()
        // 別の記録を右クリックすると、その押下で前の印が外れてから新しい印が付く
        document.body.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }))
        second.mark_context_menu_target()
        expect([first.is_context_menu_target.value, second.is_context_menu_target.value]).toEqual([false, true])
    })
})

// 本文の部品（メモ・支出など）は右クリックを自分で受けてメニューを開き、リポストは外へ伝えない。
// 日時の行だけで受けると、本文を右クリックしたときに枠が付かない（実際にそうなっていた）
describe('記録の行の配線', () => {
    test('記録全体を包む要素が、伝わる前の段階で右クリックを受ける', () => {
        const vue = readFileSync(resolve(__dirname, '../../../pages/views/kyou-view.vue'), 'utf-8')
        const root_tag = vue.slice(vue.indexOf('<div'), vue.indexOf('>', vue.indexOf('class="kyou_view_root"')))
        expect(root_tag).toContain('@contextmenu.capture="onRootContextMenu"')
        expect(root_tag).toContain("is_context_menu_target ? 'kyou_context_menu_target'")
    })

    // 枠を記録そのものの outline で描くと、本文の v-card が手前に描かれて隠し、日時の行だけが囲まれて見える
    test('枠は、本文より手前に重ねた要素で描く', () => {
        const css = readFileSync(resolve(__dirname, '../../../styles/gkill-global.css'), 'utf-8')
        const selector = '.kyou_view_root.kyou_context_menu_target::after {'
        expect(css).toContain(selector)
        const rule = css.slice(css.indexOf(selector), css.indexOf('}', css.indexOf(selector)))
        expect(rule).toMatch(/position: absolute;[\s\S]*inset: 0;[\s\S]*z-index: [1-9]/)
        expect(rule).toContain('pointer-events: none')
    })
})
