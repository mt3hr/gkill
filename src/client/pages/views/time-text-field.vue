<template>
    <!-- 時刻の入力欄。欄をクリックすると時刻ピッカーが開き、キーボードでも打てる（9:30・930 など。typed-time.ts）。
         打った文字は、欄を離れたときか Enter で時刻として読む。読めなければ欄の下に理由を出し、値は変えない。
         label・min-width・clearable・hide-details などは、そのまま中の v-text-field へ渡す -->
    <v-menu v-model="is_show_menu" :disabled="disabled" :close-on-content-click="false"
        transition="scale-transition" offset-y min-width="auto">
        <template #activator="{ props: menu_props }">
            <v-text-field v-bind="{ ...menu_props, ...$attrs }" class="time_text_field" :model-value="text" :readonly="disabled"
                :error-messages="error_message" :hide-details="error_message ? false : hide_details_attr()"
                @update:model-value="onInput" @blur="commit" @keydown.enter="commit" @click:clear="onClear" />
        </template>
        <v-time-picker :model-value="modelValue || null" format="24hr" @update:model-value="onPick"
            @update:minute="is_show_menu = false" />
    </v-menu>
</template>

<script lang="ts" setup>
import { ref, useAttrs, watch } from 'vue'
import { i18n } from '@/i18n'
import { parse_typed_time } from '@/classes/typed-time'
import type { TimeTextFieldProps } from './time-text-field-props'
import type { TimeTextFieldEmits } from './time-text-field-emits'

defineOptions({ inheritAttrs: false })

const props = defineProps<TimeTextFieldProps>()
const emits = defineEmits<TimeTextFieldEmits>()
const attrs = useAttrs()

const is_show_menu = ref(false)
const text = ref(props.modelValue ?? "")
const error_message = ref("")

// 「現在日時」「リセット」やピッカーで値が変わったら、欄の文字もそれに合わせる
watch(() => props.modelValue, (value) => {
    text.value = value ?? ""
    error_message.value = ""
})

/** 呼び出し側の hide-details（$attrs は unknown なので、v-text-field が受け取れる値だけにする） */
function hide_details_attr(): boolean | 'auto' | undefined {
    const value = attrs['hide-details'] ?? attrs['hideDetails']
    if (value === 'auto') return 'auto'
    if (value === '' || value === true || value === 'true') return true
    if (value === false || value === 'false') return false
    return undefined
}

function onInput(value: string | null): void {
    text.value = value ?? ""
}

/** 打った文字を時刻として読む。読めたら値を変え、読めなければ欄の下に理由を出す */
function commit(): void {
    const parsed = parse_typed_time(text.value)
    if (parsed === null) {
        error_message.value = i18n.global.t('TIME_TEXT_IS_INVALID_MESSAGE')
        return
    }
    error_message.value = ""
    // 同じ時刻なら知らせない（"10:00:00" の欄を離れただけで "10:00" へ書き換えない）
    if (parsed === parse_typed_time(props.modelValue ?? "")) {
        text.value = props.modelValue ?? ""
        return
    }
    text.value = parsed
    emits('update:modelValue', parsed)
}

function onPick(value: string | null): void {
    if (value === null) {
        return
    }
    error_message.value = ""
    emits('update:modelValue', value)
}

// 空は "" にする。保存側は === "" で「未入力」を判定するので、null を入れてはいけない（ADR-0419）。
// × のクリックが欄（メニューを開く場所）まで伝わると、空にした直後にピッカーが開くので止める
function onClear(e?: Event): void {
    e?.stopPropagation()
    text.value = ""
    error_message.value = ""
    emits('update:modelValue', "")
}
</script>
