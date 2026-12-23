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
 */
export function usePickerTextField() {
    const { is_pc } = useDeviceKind()

    // ── Template refs ──
    const text_field = ref<{ focus: () => void, blur: () => void } | null>(null)

    // ── State ──
    const is_show_menu = ref(false)
    const is_keyboard_requested = ref(false)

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
    }
}
