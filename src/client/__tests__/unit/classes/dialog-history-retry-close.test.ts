/**
 * 閉じるための「戻る」が iframe の中の履歴に使われ、popstate が届かなかったときに、閉じ直せることの検証。
 * history は実物（jsdom）を使い、iframe に使われる分だけ history.go を1回何もしない関数に差し替える。
 */
import { afterEach, describe, expect, test, vi } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, nextTick, ref, type Ref } from 'vue'
import { close_dialog_via_history, useDialogHistoryStack } from '@/classes/use-dialog-history-stack'

const wrappers = new Array<VueWrapper>()
afterEach(() => {
    vi.restoreAllMocks()
    wrappers.splice(0).forEach(wrapper => wrapper.unmount())
})

async function settle(): Promise<void> {
    for (let i = 0; i < 5; i++) {
        await nextTick()
        await new Promise(resolve => setTimeout(resolve, 10))
    }
}

async function open_dialog(intercept_close?: () => boolean): Promise<Ref<boolean>> {
    const is_show = ref(false)
    wrappers.push(mount(defineComponent({
        setup() {
            useDialogHistoryStack(is_show, { interceptClose: intercept_close })
            return () => null
        },
    })))
    is_show.value = true
    await settle()
    return is_show
}

/** 最初の go(-1) だけ、iframe の中を戻すのに使われたことにする */
function lose_first_go() {
    return vi.spyOn(history, 'go').mockImplementationOnce(() => { })
}

function advance_clock(ms: number): void {
    const now = performance.now()
    vi.spyOn(performance, 'now').mockImplementation(() => now + ms)
}

function press_escape(): void {
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
}

describe('閉じるための「戻る」が届かなかったとき', () => {
    test('時間を置いて × を押し直すと閉じ、奥のダイアログは残る', async () => {
        const help = await open_dialog()
        const settings = await open_dialog()
        const go = lose_first_go()

        void close_dialog_via_history(settings)
        await settle()
        expect(settings.value).toBe(true)

        advance_clock(1000)
        await close_dialog_via_history(settings)
        await settle()
        expect([help.value, settings.value]).toEqual([true, false])
        expect(go).toHaveBeenCalledTimes(2)

        // 待ちの数が余っていれば、次の「戻る」を取り違えるか、新しいダイアログが履歴に載らない
        const next = await open_dialog()
        history.back()
        await settle()
        expect([help.value, next.value]).toEqual([true, false])
        await close_dialog_via_history(help)
        await settle()
    })

    test('すぐに押し直した分は数えない（連打で2つ戻らない）', async () => {
        const back = await open_dialog()
        const front = await open_dialog()
        const go = vi.spyOn(history, 'go')
        void close_dialog_via_history(front)
        void close_dialog_via_history(front)
        await settle()
        expect(go).toHaveBeenCalledTimes(1)
        expect([back.value, front.value]).toEqual([true, false])
        await close_dialog_via_history(back)
        await settle()
    })

    test('時間を置いた Escape は、奥のダイアログではなく、閉じかけのダイアログを閉じる', async () => {
        const back_intercept = vi.fn(() => true)
        const back = await open_dialog(back_intercept)
        const front = await open_dialog()
        lose_first_go()
        press_escape()
        await settle()
        expect(front.value).toBe(true)

        advance_clock(1000)
        press_escape()
        await settle()
        expect([back.value, front.value]).toEqual([true, false])
        expect(back_intercept).not.toHaveBeenCalled()
        await close_dialog_via_history(back)
        await settle()
    })
})
