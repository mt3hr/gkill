'use strict'

import { onUnmounted, ref } from 'vue'

/**
 * 右クリック（長押し）のメニューが開いている間だけ true になる印。記録の行に枠を付けるのに使う（kyou-view.vue）。
 *
 * メニューは記録の種類ごとに12あり、どれが開いたかを外から見ないので、メニューの開閉は追わない。
 * 次にどこかを押すか Escape を押したら外す（メニューの項目を押す・外を押す・Escape のどれでもメニューは閉じる）。
 * メニューを開いたまま一覧をホイールで動かしても、枠は残る（メニューも開いたまま）。
 */
export function useContextMenuTarget() {
    const is_context_menu_target = ref(false)
    let clear: (() => void) | null = null

    function mark_context_menu_target(): void {
        clear?.()
        is_context_menu_target.value = true
        const onPointerDown = (): void => clear_mark()
        const onKeyDown = (e: KeyboardEvent): void => { if (e.key === 'Escape') clear_mark() }
        function clear_mark(): void {
            is_context_menu_target.value = false
            document.removeEventListener('pointerdown', onPointerDown, true)
            document.removeEventListener('keydown', onKeyDown, true)
            clear = null
        }
        document.addEventListener('pointerdown', onPointerDown, true)
        document.addEventListener('keydown', onKeyDown, true)
        clear = clear_mark
    }

    onUnmounted(() => clear?.())

    return { is_context_menu_target, mark_context_menu_target }
}
