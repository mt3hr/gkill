'use strict'

export interface DateTextFieldProps<T extends Date | null> {
    /** 日付。空にできる欄（clearable を付ける欄）だけ、未入力の null を持てる型にする */
    modelValue: T
    /** true のあいだは、日付ピッカーも開かず、キーボードでも書き換えられない */
    disabled?: boolean
    /** × を出し、空にできるようにする。付けない欄（必須の日付）は、文字を全部消しても値を変えない */
    clearable?: boolean
}
