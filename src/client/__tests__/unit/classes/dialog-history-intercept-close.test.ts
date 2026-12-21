/**
 * 閉じる前の確認（interceptClose）。戻る・Escape は、最前面のダイアログが確認を出したら閉じない。
 * 奥に積まれたダイアログの確認は、手前のダイアログの戻る・Escape を止めない。history は実物（jsdom）を使う。
 */
import { afterEach, describe, expect, test, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'

const wrappers = new Array<VueWrapper>()
afterEach(() => { wrappers.splice(0).forEach(wrapper => wrapper.unmount()) })

async function settle(): Promise<void> {
    for (let i = 0; i < 5; i++) {
        await nextTick()
        await new Promise(resolve => setTimeout(resolve, 10))
    }
}

function open_dialog(intercept_close?: () => boolean): Ref<boolean> {
    const is_show = ref(false)
    wrappers.push(mount(defineComponent({
        setup() {
            useDialogHistoryStack(is_show, { interceptClose: intercept_close })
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

async function press_escape(): Promise<void> {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await settle()
}

describe('interceptClose', () => {
    test('確認を出したら、戻るでも Escape でも閉じない。出さなければ閉じる', async () => {
        let has_changes = true
        const intercept = vi.fn(() => has_changes)
        const dialog = open_dialog(intercept)
        await settle()
        await go_back()
        expect(dialog.value).toBe(true)
        await press_escape()
        expect(dialog.value).toBe(true)
        expect(intercept).toHaveBeenCalledTimes(2)
        has_changes = false
        await press_escape()
        expect(dialog.value).toBe(false)
    })

    test('× など自分から閉じるとき（close_dialog_via_history）は確認を通らない', async () => {
        const intercept = vi.fn(() => true)
        const dialog = open_dialog(intercept)
        await settle()
        await close_dialog_via_history(dialog)
        expect(dialog.value).toBe(false)
        expect(intercept).not.toHaveBeenCalled()
        await settle()
    })

    test('奥のダイアログの確認は、手前のダイアログの戻る・Escape を止めない', async () => {
        const intercept = vi.fn(() => true)
        const editor = open_dialog(intercept)
        await settle()
        const child = open_dialog()
        await settle()
        await go_back()
        expect(child.value).toBe(false)
        const child2 = open_dialog()
        await settle()
        await press_escape()
        expect(child2.value).toBe(false)
        expect(editor.value).toBe(true)
        expect(intercept).not.toHaveBeenCalled()
        await close_dialog_via_history(editor)
        await settle()
    })
})
