/**
 * 時刻欄の共通部品（time-text-field.vue）と、打った文字の読み方（typed-time.ts）。
 * 時刻はピッカーで選ぶだけでなく、キーボードでも打てる。
 */
import { describe, expect, test, vi } from 'vitest'
import { mount } from '@vue/test-utils'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

import { parse_typed_time } from '@/classes/typed-time'
import TimeTextField from '@/pages/views/time-text-field.vue'

describe('parse_typed_time', () => {
    test.each([
        ['9', '09:00'],
        ['9:30', '09:30'],
        ['09:30', '09:30'],
        ['930', '09:30'],
        ['0930', '09:30'],
        ['2359', '23:59'],
        ['09:30:15', '09:30:15'],
        ['093015', '09:30:15'],
        ['10:00:00', '10:00'],
        ['９：３０', '09:30'],
        [' 7:05 ', '07:05'],
    ])('%s → %s', (input, expected) => {
        expect(parse_typed_time(input)).toBe(expected)
    })

    test('空は ""（未入力）', () => {
        expect(parse_typed_time('')).toBe('')
        expect(parse_typed_time('  ')).toBe('')
    })

    test.each(['24:00', '9:60', '12345', '9時', 'abc', '1234567', '9:30:60'])('%s は読めない', (input) => {
        expect(parse_typed_time(input)).toBe(null)
    })
})

// v-menu・v-text-field・v-time-picker は動きだけを持つ部品に差し替える
const stubs = {
    'v-menu': { template: '<div><slot name="activator" :props="{}" /><slot /></div>' },
    'v-text-field': {
        props: ['modelValue', 'errorMessages', 'hideDetails'],
        emits: ['update:modelValue', 'blur', 'click:clear'],
        template: '<div><input class="field" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" @blur="$emit(\'blur\')" /><span class="error">{{ errorMessages }}</span><span class="hide_details">{{ String(hideDetails) }}</span><button class="clear" @click="$emit(\'click:clear\')" /></div>',
    },
    'v-time-picker': {
        emits: ['update:modelValue', 'update:minute'],
        template: '<div><button class="pick" @click="$emit(\'update:modelValue\', \'18:45\')" /><button class="pick_minute" @click="$emit(\'update:minute\', 45)" /></div>',
    },
}

function mount_field(model_value: string | null, attrs: Record<string, unknown> = {}) {
    return mount(TimeTextField, { props: { modelValue: model_value }, attrs: attrs, global: { stubs } })
}

describe('TimeTextField', () => {
    test('打った時刻は、欄を離れたときに時刻として渡す', async () => {
        const wrapper = mount_field('')
        await wrapper.find('input.field').setValue('930')
        expect(wrapper.emitted('update:modelValue')).toBeUndefined()
        await wrapper.find('input.field').trigger('blur')
        expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['09:30'])
    })

    test('読めない文字は値を変えず、欄の下に理由を出す', async () => {
        const wrapper = mount_field('10:00')
        await wrapper.find('input.field').setValue('25:00')
        await wrapper.find('input.field').trigger('blur')
        expect(wrapper.emitted('update:modelValue')).toBeUndefined()
        expect(wrapper.find('.error').text()).toBe('TIME_TEXT_IS_INVALID_MESSAGE')
    })

    // v-time-picker は開いただけで、秒を除いた時刻を渡してくる。それで値を書き換えると秒が消え、
    // 打刻の追加ダイアログが「変更あり」になって Esc で閉じなくなる
    test('ピッカーが今と同じ時・分を渡してきても、秒を消さない', async () => {
        const wrapper = mount_field('18:45:30')
        await wrapper.find('button.pick').trigger('click')
        expect(wrapper.emitted('update:modelValue')).toBeUndefined()
        expect((wrapper.find('input.field').element as HTMLInputElement).value).toBe('18:45:30')
    })

    test('同じ時刻なら知らせない（"10:00:00" の欄を離れただけで書き換えない）', async () => {
        const wrapper = mount_field('10:00:00')
        await wrapper.find('input.field').trigger('blur')
        expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    })

    test('× で空にすると "" を渡す（null を入れない。保存側は === "" で未入力を判定する）', async () => {
        const wrapper = mount_field('10:00')
        await wrapper.find('button.clear').trigger('click')
        expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual([''])
    })

    test('Enter でも確定する。読めない文字なら理由を出す', async () => {
        const wrapper = mount_field('10:00')
        const input = wrapper.find('input.field')
        await input.setValue('930')
        await input.trigger('keydown', { key: 'Enter' })
        expect(wrapper.emitted('update:modelValue')).toEqual([['09:30']])

        await input.setValue('9時')
        await input.trigger('keydown', { key: 'Enter' })
        expect(wrapper.emitted('update:modelValue')).toEqual([['09:30']])
        expect(wrapper.find('.error').text()).toBe('TIME_TEXT_IS_INVALID_MESSAGE')
    })

    // 値が変わらないので親からは何も届かない。欄の側で戻さないと、読めない文字と理由が残る
    test('読めない文字を打ったあと、ピッカーで今と同じ時刻を選んだら、欄の文字と理由を元に戻す', async () => {
        const wrapper = mount_field('18:45:30')
        await wrapper.find('input.field').setValue('25:00')
        await wrapper.find('input.field').trigger('blur')
        expect(wrapper.find('.error').text()).toBe('TIME_TEXT_IS_INVALID_MESSAGE')

        await wrapper.find('button.pick').trigger('click')
        await wrapper.find('button.pick_minute').trigger('click')

        expect((wrapper.find('input.field').element as HTMLInputElement).value).toBe('18:45:30')
        expect(wrapper.find('.error').text()).toBe('')
        expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    })

    // hide-details を付けたままだと、v-text-field は理由の行ごと出さない
    test.each([
        ['hide-details だけ', { 'hide-details': '' }, 'true'],
        ['hide-details="auto"', { 'hide-details': 'auto' }, 'auto'],
        ['hide-details なし', {}, 'undefined'],
    ])('%s の欄でも、読めないときは理由を出す', async (_name, attrs, normal) => {
        const wrapper = mount_field('10:00', attrs)
        expect(wrapper.find('.hide_details').text()).toBe(normal)

        await wrapper.find('input.field').setValue('25:00')
        await wrapper.find('input.field').trigger('blur')
        expect(wrapper.find('.hide_details').text()).toBe('false')

        await wrapper.find('input.field').setValue('11:00')
        await wrapper.find('input.field').trigger('blur')
        expect(wrapper.find('.hide_details').text(), '直したら元の指定に戻す').toBe(normal)
    })

    test('ピッカーで選んだ時刻も渡す', async () => {
        const wrapper = mount_field('')
        await wrapper.find('button.pick').trigger('click')
        expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['18:45'])
    })

    test('外から値が変わったら欄の文字も変わる（「現在日時」など）', async () => {
        const wrapper = mount_field('')
        await wrapper.setProps({ modelValue: '07:15:00' })
        expect((wrapper.find('input.field').element as HTMLInputElement).value).toBe('07:15:00')
    })
})
