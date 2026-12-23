'use strict'

import { computed, nextTick, ref } from 'vue'
import { useDeviceKind } from './use-device-kind'

/**
 * 日付欄・時刻欄（date-text-field.vue / time-text-field.vue）に共通の、ピッカーとキーボードの出し分け。
 *
 * スマートフォンとタブレットでは、欄に触れるとピッカーだけを開き、画面のキーボードは出さない
 * （出すとピッカーが隠れる）。打ちたいときは、ピッカーの中の「キーボードで入力」を押す。
 * 欄を離れると、また「ピッカーだけ」に戻る。
 *
 * readonly ではなく inputmode="none" で止める。readonly だと、外付けのキーボードでも打てなくなる。
 *
 * 打てる状態で欄に入ったら、文字を全部選択する。欄にはたいてい値が入っているので、
 * 選択しないと、そのまま打った文字が元の値の後ろに足されて読めなくなる。
 */
export function usePickerTextField() {
    const { is_pc } = useDeviceKind()

    // ── Template refs ──
    const text_field = ref<{ focus: () => void, blur: () => void } | null>(null)

    // ── State ──
    const is_show_menu = ref(false)
    const is_keyboard_requested = ref(false)
    /** 欄に入ってから、まだ一度も押していない。入っている欄を押し直したときは選択せず、1文字だけ直せるようにする */
    let is_first_click = false

    const inputmode = computed(() => is_pc.value || is_keyboard_requested.value ? undefined : 'none')
    const is_show_keyboard_button = computed(() => !is_pc.value)

    /** ピッカーを閉じて、欄にキーボードで打てるようにする */
    async function open_keyboard(): Promise<void> {
        // 欄にフォーカスが残ったまま inputmode を変えても、キーボードは出ない（ボタンを押しても
        // フォーカスが移らないブラウザがある）。いったん外してから当て直す
        text_field.value?.blur()
        is_show_menu.value = false
        is_keyboard_requested.value = true
        await nextTick()
        text_field.value?.focus()
        // 「キーボードで入力」がここまでの最初の1回にあたる。次に欄を押したら、押した場所にカーソルを置く
        is_first_click = false
    }

    /** 欄に入ったときに呼ぶ */
    function select_on_focus(e: FocusEvent): void {
        is_first_click = true
        select_all(e.target)
    }

    /** 欄を押したときに呼ぶ */
    function select_on_first_click(e: MouseEvent): void {
        const target = e.target
        if (!is_first_click || !(target instanceof HTMLInputElement)) {
            return
        }
        is_first_click = false
        const selected_length = (target.selectionEnd ?? 0) - (target.selectionStart ?? 0)
        if (selected_length !== 0 && selected_length !== target.value.length) {
            // 欄の一部をなぞって選んだ
            return
        }
        // ブラウザは、このイベントのあとに押した場所へカーソルを置く。それが終わってから選択する
        requestAnimationFrame(() => select_all(target))
    }

    function select_all(target: EventTarget | null): void {
        const can_type = is_pc.value || is_keyboard_requested.value
        if (can_type && target instanceof HTMLInputElement && document.activeElement === target) {
            target.select()
        }
    }

    /** 欄を離れたときに呼ぶ */
    function release_keyboard(): void {
        is_keyboard_requested.value = false
    }

    return {
        // Template refs
        text_field,

        // State
        is_show_menu,
        inputmode,
        is_show_keyboard_button,

        // Business logic
        open_keyboard,
        release_keyboard,
        select_on_focus,
        select_on_first_click,
    }
}
