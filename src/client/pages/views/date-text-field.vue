<template>
    <!-- 日付の入力欄。欄をクリックすると日付ピッカーが開き、キーボードでも打てる（2026-01-31・1/31 など。typed-date.ts）。
         打った文字は、欄を離れたときか Enter で日付として読む。読めなければ欄の下に理由を出し、値は変えない。
         label・min-width などは、そのまま中の v-text-field へ渡す。時刻欄（time-text-field.vue）と対になっている -->
    <v-menu v-model="is_show_menu" :disabled="disabled" :close-on-content-click="false"
        transition="scale-transition" offset-y min-width="auto">
        <template #activator="{ props: menu_props }">
            <v-text-field v-bind="{ ...menu_props, ...$attrs }" ref="text_field" class="date_text_field" :model-value="text"
                :readonly="disabled" :clearable="clearable" :inputmode="inputmode" :error-messages="error_message"
                @update:model-value="onInput" @focus="select_on_focus" @blur="onBlur"
                @click="select_on_first_click" @keydown.enter="onEnter" @click:clear="onClear" />
        </template>
        <v-date-picker :model-value="modelValue" @update:model-value="onPick">
            <template v-if="is_show_keyboard_button" #actions>
                <v-btn class="picker_keyboard_button" variant="text" prepend-icon="mdi-keyboard-outline"
                    @click="open_keyboard">{{ i18n.global.t('INPUT_WITH_KEYBOARD_TITLE') }}</v-btn>
            </template>
        </v-date-picker>
    </v-menu>
</template>

<script lang="ts" setup generic="T extends Date | null">
import { ref, watch } from 'vue'
import { i18n } from '@/i18n'
import { format_date_text, parse_typed_date } from '@/classes/typed-date'
import { usePickerTextField } from '@/classes/use-picker-text-field'
import type { DateTextFieldProps } from './date-text-field-props'
import type { DateTextFieldEmits } from './date-text-field-emits'

defineOptions({ inheritAttrs: false })

const props = defineProps<DateTextFieldProps<T>>()
const emits = defineEmits<DateTextFieldEmits<T>>()

const {
    text_field,
    is_show_menu,
    inputmode,
    is_show_keyboard_button,
    open_keyboard,
    release_keyboard,
    select_on_focus,
    select_on_first_click,
} = usePickerTextField()

const text = ref(format_date_text(props.modelValue))
const error_message = ref("")

// 「現在日時」「リセット」やピッカーで値が変わったら、欄の文字もそれに合わせる
watch(() => props.modelValue, (value) => show_date(value))

function show_date(value: Date | null): void {
    text.value = format_date_text(value)
    error_message.value = ""
}

function onInput(value: string | null): void {
    text.value = value ?? ""
}

/** 打った文字を日付として読む。読めたら値を変え、読めなければ欄の下に理由を出す */
function commit(): void {
    const is_empty = text.value.trim() === ""
    const parsed = parse_typed_date(text.value)
    if (parsed === null && !(is_empty && (props.clearable || props.modelValue === null))) {
        error_message.value = i18n.global.t('DATE_TEXT_IS_INVALID_MESSAGE')
        return
    }
    // 同じ日なら知らせない（欄を離れただけで、元の値が持っている時刻を消さない）
    const is_changed = format_date_text(parsed) !== format_date_text(props.modelValue)
    show_date(parsed)
    if (is_changed) {
        emits('update:modelValue', parsed as T)
    }
}

// 打ち終わったのでピッカーを閉じる。開いたままだと、欄の下に出る理由で欄の位置が動き、ピッカーが欄に重なる
function onEnter(): void {
    commit()
    is_show_menu.value = false
}

function onBlur(): void {
    release_keyboard()
    commit()
}

// v-date-picker が渡す値の型は unknown
function onPick(value: unknown): void {
    if (!(value instanceof Date)) {
        return
    }
    show_date(value)
    emits('update:modelValue', value as T)
    is_show_menu.value = false
}

// × のクリックが欄（メニューを開く場所）まで伝わると、空にした直後にピッカーが開くので止める
function onClear(e?: Event): void {
    e?.stopPropagation()
    show_date(null)
    emits('update:modelValue', null as T)
}
</script>
