/**
 * 戻る操作をダイアログの中で使う仕組み（onBack）と、手前のダイアログを閉じる close_dialogs_above の検証。
 * history は実物（jsdom）を使う。
 */
import { afterEach, describe, expect, test, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { close_dialog_via_history, close_dialogs_above, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'

const wrappers = new Array<VueWrapper>()
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()) })

async function settle(): Promise<void> {
    for (let i = 0; i < 5; i++) {
        await nextTick()
        await new Promise(resolve => setTimeout(resolve, 10))
    }
}

function open_dialog(on_back?: () => boolean): Ref<boolean> {
    const is_show = ref(false)
    wrappers.push(mount(defineComponent({
        setup() {
            useDialogHistoryStack(is_show, { onBack: on_back })
            return () => null
        },
    })))
    is_show.value = true
    return is_show
}

async function go_back(): Promise<void> {
    history.back()
    await settle()
}

describe('onBack', () => {
    test('中で戻れるあいだは閉じず、戻り終えたら閉じる', async () => {
        let remaining = 2
        const on_back = vi.fn(() => remaining-- > 0)
        const dialog = open_dialog(on_back)
        await settle()
        await go_back()
        expect(dialog.value).toBe(true)
        await go_back()
        expect(dialog.value).toBe(true)
        await go_back()
        expect(dialog.value).toBe(false)
        expect(on_back).toHaveBeenCalledTimes(3)
    })

    test('× で閉じるときは、中で戻れてもそのまま閉じる', async () => {
        const on_back = vi.fn(() => true)
        const dialog = open_dialog(on_back)
        await settle()
        await close_dialog_via_history(dialog)
        expect(dialog.value).toBe(false)
        expect(on_back).not.toHaveBeenCalled()
        await settle()
    })

    test('手前に別のダイアログがあれば、先にそれを閉じる', async () => {
        const on_back = vi.fn(() => true)
        const list = open_dialog(on_back)
        await settle()
        const child = open_dialog()
        await settle()
        await go_back()
        expect(child.value).toBe(false)
        expect(list.value).toBe(true)
        expect(on_back).not.toHaveBeenCalled()
        await close_dialog_via_history(list)
        await settle()
    })
})

describe('close_dialogs_above', () => {
    test('手前のダイアログだけを全部閉じる。その後の戻るは、1回で1つぶん', async () => {
        let remaining = 1
        const back = open_dialog()
        await settle()
        const list = open_dialog(() => remaining-- > 0)
        await settle()
        const child = open_dialog()
        await settle()
        const grandchild = open_dialog()
        await settle()
        await close_dialogs_above(list)
        await settle()
        expect([back.value, list.value, child.value, grandchild.value]).toEqual([true, true, false, false])
        await go_back()
        expect(list.value).toBe(true)
        await go_back()
        expect([back.value, list.value]).toEqual([true, false])
        await close_dialog_via_history(back)
        await settle()
    })
})
