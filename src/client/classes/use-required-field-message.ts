import { ref } from 'vue'
import { i18n } from '@/i18n'

/**
 * 追加画面の必須の欄の下に出すエラー。保存を押すまでは何も出さない。
 *
 * Vuetify の `rules` は使わない。欄を離れただけで検査が動くので、書いている途中の画面が赤くなる。
 * 表示は今の値から毎回決めるので、保存を押したあとに入力すれば、そのまま消える。
 */
export function useRequiredFieldMessage() {
    const is_save_requested = ref(false)

    /** 保存を押したときに呼ぶ */
    function begin_showing(): void {
        is_save_requested.value = true
    }

    /** リセットしたとき・空の行を足したときに呼ぶ。もう一度保存を押すまで何も出さない */
    function stop_showing(): void {
        is_save_requested.value = false
    }

    /** v-text-field / v-textarea の error-messages に渡す。message_key が空文字なら出さない */
    function field_errors(message_key: string): Array<string> {
        return is_save_requested.value && message_key !== "" ? [i18n.global.t(message_key)] : []
    }

    /** 値が空なら「必須です」を返す。空の判定は各画面の保存の入力チェックと同じ */
    function required_errors(value: string): Array<string> {
        return field_errors(value === "" ? "REQUIRED_FIELD_MESSAGE" : "")
    }

    return { begin_showing, stop_showing, field_errors, required_errors }
}
