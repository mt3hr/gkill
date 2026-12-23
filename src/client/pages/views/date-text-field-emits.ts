'use strict'

export interface DateTextFieldEmits<T extends Date | null> {
    /** 打った日付が読めたとき・ピッカーで選んだとき・空にしたとき（空は null。clearable の欄だけ） */
    (e: 'update:modelValue', value: T): void
}
