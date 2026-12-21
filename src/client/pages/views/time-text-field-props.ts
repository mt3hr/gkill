'use strict'

export interface TimeTextFieldProps {
    /** 時刻の文字列（"09:30" / "09:30:15"）。未入力は "" か null */
    modelValue: string | null
    /** true のあいだは、時刻ピッカーも開かず、キーボードでも書き換えられない */
    disabled?: boolean
}
