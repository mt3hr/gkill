/**
 * 追加・編集のダイアログを、入力した内容があるまま閉じようとしたときの確認（use-discard-changes-guard.ts）。
 * 何も触らずに閉じるとき・保存して閉じるときは確認しない。
 */
import { describe, expect, test, vi } from 'vitest'
import { nextTick, ref } from 'vue'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { useDiscardChangesGuard } from '@/classes/use-discard-changes-guard'
import { take_form_snapshot } from '@/classes/form-snapshot'

function make_dialog() {
    const container = document.createElement('div')
    container.innerHTML = `
        <div class="gkill-floating-dialog__header"><input type="checkbox" class="transparent"></div>
        <div class="gkill-floating-dialog__body">
            <input type="text" class="title" value="もとの題名">
            <textarea class="memo">本文</textarea>
            <input type="checkbox" class="check">
            <span class="v-chip">TagA</span>
        </div>`
    document.body.appendChild(container)
    const is_show_dialog = ref(true)
    const container_ref = ref<HTMLElement | null>(null)
    const close = vi.fn(async () => { /* 閉じる */ })
    const guard = useDiscardChangesGuard({ is_show_dialog, container_ref, close })
    const show = vi.fn()
    guard.confirm_dialog.value = { show }
    return { container, is_show_dialog, container_ref, close, guard, show }
}

async function open(d: ReturnType<typeof make_dialog>) {
    d.container_ref.value = d.container
    await nextTick()
}

describe('useDiscardChangesGuard', () => {
    test('何も触らずに閉じるときは確認しない', async () => {
        const d = make_dialog()
        await open(d)
        // 開いた直後の読み込みで値が入っても、利用者が触る前なので変更ではない
        ;(d.container.querySelector('.title') as HTMLInputElement).value = '読み込んだ題名'
        await d.guard.request_close()
        expect(d.show).not.toHaveBeenCalled()
        expect(d.close).toHaveBeenCalledTimes(1)
    })

    test('打って値を変えたら、閉じる前に確認を出して閉じない', async () => {
        const d = make_dialog()
        await open(d)
        const title = d.container.querySelector('.title') as HTMLInputElement
        title.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', bubbles: true }))
        title.value = 'もとの題名a'
        expect(d.guard.intercept_close()).toBe(true)
        expect(d.show).toHaveBeenCalledTimes(1)
        await d.guard.request_close()
        expect(d.close).not.toHaveBeenCalled()
    })

    test('触っても値が同じに戻っていれば確認しない', async () => {
        const d = make_dialog()
        await open(d)
        const memo = d.container.querySelector('.memo') as HTMLTextAreaElement
        memo.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }))
        memo.value = '本文を変えた'
        memo.value = '本文'
        expect(d.guard.intercept_close()).toBe(false)
    })

    test('チェックとタグのチップも変更として見る。ヘッダーの「透明」は見ない', async () => {
        const d = make_dialog()
        await open(d)
        const header_check = d.container.querySelector('.transparent') as HTMLInputElement
        header_check.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }))
        header_check.checked = true
        expect(d.guard.has_changes()).toBe(false)
        const chip = document.createElement('span')
        chip.className = 'v-chip'
        chip.textContent = 'TagB'
        d.container.querySelector('.gkill-floating-dialog__body')?.appendChild(chip)
        expect(d.guard.has_changes()).toBe(true)
    })

    test('「保存せずに閉じる」は確認せずに閉じる。開き直したら前の値は使わない', async () => {
        const d = make_dialog()
        await open(d)
        const title = d.container.querySelector('.title') as HTMLInputElement
        title.dispatchEvent(new KeyboardEvent('keydown', { key: 'a', bubbles: true }))
        title.value = '変えた'
        await d.guard.discard_and_close()
        expect(d.close).toHaveBeenCalledTimes(1)
        expect(d.guard.has_changes()).toBe(false)

        title.dispatchEvent(new KeyboardEvent('keydown', { key: 'b', bubbles: true }))
        d.is_show_dialog.value = false
        await nextTick()
        expect(d.guard.has_changes()).toBe(false)
    })
})

describe('take_form_snapshot', () => {
    test('入力欄・チェック・チップの値を拾い、hidden と file は見ない', () => {
        const root = document.createElement('div')
        root.innerHTML = `<input value="a"><input type="hidden" value="h"><input type="file">
            <input type="checkbox" checked><textarea>t</textarea><span class="v-chip"> TagA </span>`
        expect(JSON.parse(take_form_snapshot(root))).toEqual(['a', '1', 't', 'chip:TagA'])
    })
})

// 追加・編集のダイアログは全部この確認を通す（足し忘れると、そのダイアログだけ確認なしで閉じる）
describe('追加・編集のダイアログの配線', () => {
    const names = ('add-kc add-lantana add-mi add-mi-re-kyou add-nlog add-notification add-tag add-text add-time-is add-ur-log '
        + 'edit-idf-kyou edit-kc edit-kmemo edit-lantana edit-mi edit-mi-re-kyou edit-nlog edit-notification edit-re-kyou '
        + 'edit-tag edit-text edit-time-is edit-ur-log').split(' ')
    test.each(names)('%s', (name) => {
        const composable = readFileSync(resolve(__dirname, `../../../classes/use-${name}-dialog.ts`), 'utf-8')
        const view = readFileSync(resolve(__dirname, `../../../pages/dialogs/${name}-dialog.vue`), 'utf-8')
        expect(composable).toContain('interceptClose: () => discard_guard.intercept_close()')
        expect(composable).toContain('onEscape: () => discard_guard.request_close()')
        expect(view).toContain('@click.prevent="discard_guard.request_close()"')
        expect(view).toContain('<ConfirmDiscardChangesDialog :ref="discard_guard.confirm_dialog"')
        expect(view).not.toContain('@click.prevent="hide"')
    })
})
