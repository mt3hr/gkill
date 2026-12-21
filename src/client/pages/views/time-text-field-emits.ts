'use strict'

export interface TimeTextFieldEmits {
    /** 打った時刻が読めたとき・ピッカーで選んだとき・× で空にしたとき（空は ""。null は入れない） */
    (e: 'update:modelValue', value: string): void
}
