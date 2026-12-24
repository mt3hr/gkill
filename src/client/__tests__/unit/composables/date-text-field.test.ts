/**
 * 日付欄の共通部品（date-text-field.vue）と、打った文字の読み方（typed-date.ts）、
 * スマートフォンでピッカーだけを開く仕組み（use-picker-text-field.ts。時刻欄と共通）。
 */
import { beforeEach, describe, expect, test, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
const is_pc = ref(true)
vi.mock('@/classes/use-device-kind', () => ({ useDeviceKind: () => ({ is_pc }) }))

import { format_date_text, parse_typed_date } from '@/classes/typed-date'
import DateTextField from '@/pages/views/date-text-field.vue'
import TimeTextField from '@/pages/views/time-text-field.vue'

const now = new Date(2026, 5, 1)

describe('parse_typed_date', () => {
    test.each([
        ['2026-01-31', '2026-01-31'],
        ['2026/1/31', '2026-01-31'],
        ['2026.1.31', '2026-01-31'],
        ['20260131', '2026-01-31'],
        ['1/31', '2026-01-31'],
        ['1-31', '2026-01-31'],
        ['0131', '2026-01-31'],
        ['２０２６／１／３１', '2026-01-31'],
        [' 2026-01-31 ', '2026-01-31'],
        ['2028-02-29', '2028-02-29'],
    ])('%s → %s', (input, expected) => {
        const parsed = parse_typed_date(input, now)
        expect(format_date_text(parsed)).toBe(expected)
        expect(parsed?.getHours(), 'その日の 0:00').toBe(0)
    })

    test.each(['', '  ', '2026-02-30', '2027-02-29', '2026-13-01', '31/1', '131', '31', '0026-01-31', '26-1-31', 'abc'])('"%s" は読めない', (input) => {
        expect(parse_typed_date(input, now)).toBe(null)
    })
})

// v-menu・v-text-field・ピッカーは動きだけを持つ部品に差し替える
const picker = (value: string) => ({
    emits: ['update:modelValue'],
    template: `<div><button class="pick" @click="$emit('update:modelValue', ${value})" /><slot name="actions" /></div>`,
})
const stubs = {
    'v-menu': {
        props: ['modelValue'],
        template: '<div :class="{ menu_opened: modelValue }"><slot name="activator" :props="{ onClick: () => $emit(\'update:modelValue\', true) }" /><slot /></div>',
    },
    'v-text-field': {
        inheritAttrs: false,
        props: ['modelValue', 'errorMessages', 'inputmode'],
        emits: ['update:modelValue', 'focus', 'blur', 'click:clear'],
        methods: {
            focus() { (this as unknown as { $refs: { input: HTMLInputElement } }).$refs.input.focus() },
            blur() { (this as unknown as { $refs: { input: HTMLInputElement } }).$refs.input.blur() },
        },
        template: '<div><input ref="input" class="field" :inputmode="inputmode" :value="modelValue" @click="$attrs.onClick" @keydown="$attrs.onKeydown" @input="$emit(\'update:modelValue\', $event.target.value)" @focus="$emit(\'focus\', $event)" @blur="$emit(\'blur\')" /><span class="error">{{ errorMessages }}</span><button class="clear" @click="$emit(\'click:clear\')" /></div>',
    },
    'v-date-picker': picker('new Date(2026, 6, 20)'),
    'v-time-picker': picker("'18:45'"),
    'v-btn': { template: '<button><slot /></button>' },
}

function mount_field(model_value: Date | null, clearable = false) {
    return mount(DateTextField, { props: { modelValue: model_value, clearable }, global: { stubs }, attachTo: document.body })
}

function emitted_dates(wrapper: ReturnType<typeof mount_field>): Array<string> {
    return (wrapper.emitted('update:modelValue') ?? []).map(args => format_date_text((args as Array<Date | null>)[0]))
}

beforeEach(() => {
    is_pc.value = true
    document.body.innerHTML = ''
})

describe('DateTextField', () => {
    test('打った日付は、欄を離れたときに渡す', async () => {
        const wrapper = mount_field(new Date(2026, 0, 1))
        const input = wrapper.find('input.field')
        await input.setValue('2026/1/31')
        expect(emitted_dates(wrapper)).toEqual([])
        await input.trigger('blur')
        expect(emitted_dates(wrapper)).toEqual(['2026-01-31'])
        expect((input.element as HTMLInputElement).value).toBe('2026-01-31')
    })

    test('読めない文字は値を変えず、欄の下に理由を出す', async () => {
        const wrapper = mount_field(new Date(2026, 0, 1))
        await wrapper.find('input.field').setValue('2026-02-30')
        await wrapper.find('input.field').trigger('blur')
        expect(emitted_dates(wrapper)).toEqual([])
        expect(wrapper.find('.error').text()).toBe('DATE_TEXT_IS_INVALID_MESSAGE')
    })

    test('Enter でも確定する。読めない文字なら理由を出す', async () => {
        const wrapper = mount_field(new Date(2026, 0, 1))
        const input = wrapper.find('input.field')
        await input.setValue('2026/1/31')
        await input.trigger('keydown', { key: 'Enter' })
        expect(emitted_dates(wrapper)).toEqual(['2026-01-31'])

        await input.setValue('2026-02-30')
        await input.trigger('keydown', { key: 'Enter' })
        expect(emitted_dates(wrapper)).toEqual(['2026-01-31'])
        expect(wrapper.find('.error').text()).toBe('DATE_TEXT_IS_INVALID_MESSAGE')
    })

    test('読めない文字を打ったあと、ピッカーで今と同じ日を選んだら、欄の文字と理由を元に戻す', async () => {
        const wrapper = mount_field(new Date(2026, 6, 20))
        await wrapper.find('input.field').setValue('2026-02-30')
        await wrapper.find('input.field').trigger('blur')
        await wrapper.find('button.pick').trigger('click')
        expect((wrapper.find('input.field').element as HTMLInputElement).value).toBe('2026-07-20')
        expect(wrapper.find('.error').text()).toBe('')
    })

    test('同じ日なら知らせない（元の値が持っている時刻を消さない）', async () => {
        const wrapper = mount_field(new Date(2026, 0, 1, 12, 30))
        await wrapper.find('input.field').setValue('20260101')
        await wrapper.find('input.field').trigger('blur')
        expect(emitted_dates(wrapper)).toEqual([])
        expect((wrapper.find('input.field').element as HTMLInputElement).value).toBe('2026-01-01')
    })

    test('必須の欄は、文字を全部消しても値を変えない（null を渡すと保存できなくなる）', async () => {
        const wrapper = mount_field(new Date(2026, 0, 1))
        await wrapper.find('input.field').setValue('')
        await wrapper.find('input.field').trigger('blur')
        expect(emitted_dates(wrapper)).toEqual([])
        expect(wrapper.find('.error').text()).toBe('DATE_TEXT_IS_INVALID_MESSAGE')
    })

    test('× を付けた欄は、× でも文字を全部消しても null を渡す', async () => {
        const cleared = mount_field(new Date(2026, 0, 1), true)
        await cleared.find('button.clear').trigger('click')
        expect(cleared.emitted('update:modelValue')).toEqual([[null]])

        const erased = mount_field(new Date(2026, 0, 1), true)
        await erased.find('input.field').setValue('')
        await erased.find('input.field').trigger('blur')
        expect(erased.emitted('update:modelValue')).toEqual([[null]])
        expect(erased.find('.error').text()).toBe('')
    })

    test('ピッカーで選んだ日付を渡し、ピッカーを閉じる', async () => {
        const wrapper = mount_field(null, true)
        await wrapper.find('input.field').trigger('click')
        expect(wrapper.find('.menu_opened').exists()).toBe(true)
        await wrapper.find('button.pick').trigger('click')
        expect(emitted_dates(wrapper)).toEqual(['2026-07-20'])
        expect(wrapper.find('.menu_opened').exists()).toBe(false)
    })

    test('外から値が変わったら欄の文字も変わる（「現在日時」など）', async () => {
        const wrapper = mount_field(null, true)
        await wrapper.setProps({ modelValue: new Date(2026, 2, 4, 5, 6) })
        expect((wrapper.find('input.field').element as HTMLInputElement).value).toBe('2026-03-04')
    })
})

describe.each([
    { name: '日付欄', mount_picker: () => mount(DateTextField, { props: { modelValue: new Date(2026, 0, 1) }, global: { stubs }, attachTo: document.body }) },
    { name: '時刻欄', mount_picker: () => mount(TimeTextField, { props: { modelValue: '10:00' }, global: { stubs }, attachTo: document.body }) },
])('$name のキーボード', ({ mount_picker }) => {
    test('PC では inputmode を付けず、「キーボードで入力」も出さない', () => {
        const wrapper = mount_picker()
        expect(wrapper.find('input.field').attributes('inputmode')).toBeUndefined()
        expect(wrapper.find('.picker_keyboard_button').exists()).toBe(false)
    })

    test('Enter でピッカーを閉じる', async () => {
        const wrapper = mount_picker()
        await wrapper.find('input.field').trigger('click')
        expect(wrapper.find('.menu_opened').exists()).toBe(true)
        await wrapper.find('input.field').trigger('keydown', { key: 'Enter' })
        expect(wrapper.find('.menu_opened').exists()).toBe(false)
    })

    test('スマートフォンでは画面のキーボードを出さず、ボタンを押したときだけ打てる', async () => {
        is_pc.value = false
        const wrapper = mount_picker()
        const input = wrapper.find('input.field')
        expect(input.attributes('inputmode')).toBe('none')

        await input.trigger('click')
        expect(wrapper.find('.menu_opened').exists()).toBe(true)
        await wrapper.find('.picker_keyboard_button').trigger('click')
        await flushPromises()
        expect(input.attributes('inputmode')).toBeUndefined()
        expect(wrapper.find('.menu_opened').exists(), 'ピッカーが閉じない').toBe(false)
        expect(document.activeElement, '欄にフォーカスが戻らない').toBe(input.element)

        // 欄を離れたら、次に触れたときはまたピッカーだけにする
        await input.trigger('blur')
        expect(input.attributes('inputmode')).toBe('none')
    })

    /** 選択中の文字。全部選んでいれば、そのまま打つと置き換わる */
    function selected_text(input: HTMLInputElement): string {
        return input.value.slice(input.selectionStart ?? 0, input.selectionEnd ?? 0)
    }

    /** 選択は、ブラウザがクリックの処理（カーソルを置く）を終えたあとの描画で行う */
    async function click_and_wait(wrapper: ReturnType<typeof mount_picker>): Promise<HTMLInputElement> {
        const input = wrapper.find('input.field')
        const element = input.element as HTMLInputElement
        element.focus()
        element.setSelectionRange(3, 3) // 押した場所にカーソルが入る
        await input.trigger('click')
        await new Promise(resolve => requestAnimationFrame(resolve))
        return element
    }

    test('欄に入ると全体が選択され、そのまま打てば置き換わる', async () => {
        const wrapper = mount_picker()
        const input = await click_and_wait(wrapper)
        expect(selected_text(input)).toBe(input.value)
    })

    test('入っている欄をもう一度押したときは選択し直さない（1文字だけ直せる）', async () => {
        const wrapper = mount_picker()
        await click_and_wait(wrapper)
        const input = await click_and_wait(wrapper)
        expect(selected_text(input)).toBe('')
        expect(input.selectionStart).toBe(3)
    })

    test('スマートフォンでは「キーボードで入力」を押したときに選択する', async () => {
        is_pc.value = false
        const wrapper = mount_picker()
        const input = await click_and_wait(wrapper)
        expect(selected_text(input), 'ピッカーだけを開いたのに選択している').toBe('')

        await wrapper.find('.picker_keyboard_button').trigger('click')
        await flushPromises()
        expect(selected_text(input)).toBe(input.value)

        const input_again = await click_and_wait(wrapper)
        expect(selected_text(input_again), 'キーボードを出したあとに押し直すと、また全体を選択する').toBe('')
    })
})
