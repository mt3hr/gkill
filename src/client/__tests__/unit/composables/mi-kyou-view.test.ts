/**
 * useMiKyouView composable tests.
 * チェックボックスで完了を切り替えるときの、表示の戻し方とクリックの扱いを検証する。
 * リポストタスクの同じ動きは mi-re-kyou-view.test.ts が見る。
 */
import { describe, test, expect, vi } from 'vitest'
import { nextTick, shallowReactive } from 'vue'
// 循環 import があるため、本番同様に gkill-api を先に評価させる（mi-re-kyou-view.test.ts と同じ）
import '@/classes/api/gkill-api'
import { prevent_click_default } from '@/classes/click-default-action'
import { useMiKyouView } from '@/classes/use-mi-kyou-view'
import type { MiKyouViewProps } from '@/pages/views/mi-kyou-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { makeKyou, makeMi } from '../../helpers/factory'

vi.mock('@/classes/delete-gkill-cache', () => ({ default: vi.fn().mockResolvedValue(undefined) }))

/** 本番の Mi と同じく、コピーしたものもまたコピーできる */
function make_cloneable_mi(overrides: Record<string, unknown>): Record<string, unknown> {
    const mi: Record<string, unknown> = makeMi(overrides)
    mi.clone = function (this: Record<string, unknown>) { return { ...this } }
    return mi
}

function createKyou(options: { is_checked: boolean, saved_is_checked: boolean, has_mi: boolean }) {
    const make = (is_checked: boolean) => make_cloneable_mi({ is_checked, update_time: new Date('2024-01-01T00:00:00Z') })
    return {
        ...makeKyou({ data_type: 'mi_create' }),
        typed_mi: make(options.is_checked),
        clone: () => ({
            ...makeKyou({ data_type: 'mi_create' }),
            typed_mi: options.has_mi ? make(options.saved_is_checked) : null,
            load_typed_datas: vi.fn().mockResolvedValue([]),
        }),
    }
}

function setup(options: {
    update_mi?: ReturnType<typeof vi.fn>,
    is_checked?: boolean,
    saved_is_checked?: boolean,
    has_mi?: boolean,
    is_readonly_mi_check?: boolean,
} = {}) {
    const is_checked = options.is_checked ?? false
    const update_mi = options.update_mi ?? vi.fn().mockResolvedValue({ errors: [], messages: [] })
    const emits = vi.fn()
    const props = shallowReactive({
        kyou: createKyou({ is_checked, saved_is_checked: options.saved_is_checked ?? is_checked, has_mi: options.has_mi ?? true }),
        gkill_api: { update_mi },
        application_config: { device: 'test-device', user_id: 'testuser' },
        is_readonly_mi_check: options.is_readonly_mi_check ?? false,
    }) as unknown as MiKyouViewProps
    return { props, update_mi, emits, ...useMiKyouView({ props, emits: emits as unknown as KyouViewEmits }) }
}

function new_click(): MouseEvent {
    return new MouseEvent('click', { bubbles: true, cancelable: true })
}

describe('useMiKyouView チェックの切り替え', () => {
    test.each([{ is_checked: false }, { is_checked: true }])('保存できたら新しい状態のまま（$is_checked から）', async ({ is_checked }) => {
        const { clicked_mi_check, is_checked_mi, is_requested_submit, update_mi, emits } = setup({ is_checked })
        await clicked_mi_check(new_click())
        expect(update_mi).toHaveBeenCalledTimes(1)
        expect(update_mi.mock.calls[0][0].mi.is_checked).toBe(!is_checked)
        expect(is_checked_mi.value).toBe(!is_checked)
        expect(is_requested_submit.value).toBe(false)
        expect(emits).toHaveBeenCalledWith('requested_reload_kyou', expect.anything())
    })

    test('保存がエラーを返したら元の状態へ戻す', async () => {
        const errors = [{ error_message: 'ng' }]
        const { clicked_mi_check, is_checked_mi, is_requested_submit, emits } = setup({
            update_mi: vi.fn().mockResolvedValue({ errors, messages: [] }),
        })
        const clicked = clicked_mi_check(new_click())
        expect(is_checked_mi.value, '押した直後は応答を待たずに切り替わる').toBe(true)
        await clicked
        expect(is_checked_mi.value).toBe(false)
        expect(is_requested_submit.value).toBe(false)
        expect(emits).toHaveBeenCalledWith('received_errors', errors)
        expect(emits).not.toHaveBeenCalledWith('requested_reload_kyou', expect.anything())
    })

    test('保存が例外になったときも元の状態へ戻し、もう一度押せる', async () => {
        const { clicked_mi_check, is_checked_mi, is_requested_submit } = setup({
            update_mi: vi.fn().mockRejectedValueOnce(new Error('network error')).mockResolvedValue({ errors: [], messages: [] }),
        })
        await expect(clicked_mi_check(new_click())).rejects.toThrow('network error')
        expect(is_checked_mi.value).toBe(false)
        expect(is_requested_submit.value).toBe(false)

        await clicked_mi_check(new_click())
        expect(is_checked_mi.value).toBe(true)
    })

    test('タスクのデータが読めなかったら元の状態へ戻す', async () => {
        const { clicked_mi_check, is_checked_mi, update_mi } = setup({ has_mi: false })
        await clicked_mi_check(new_click())
        expect(update_mi).not.toHaveBeenCalled()
        expect(is_checked_mi.value).toBe(false)
    })

    test('保存済みの値と同じになった（更新がない）ときは戻さない', async () => {
        const { clicked_mi_check, is_checked_mi, update_mi, emits } = setup({ is_checked: false, saved_is_checked: true })
        await clicked_mi_check(new_click())
        expect(update_mi).not.toHaveBeenCalled()
        expect(emits).toHaveBeenCalledWith('received_errors', expect.anything())
        expect(is_checked_mi.value).toBe(true)
    })

    test('一覧の取り直しが届く前に続けて押しても、押したとおりに保存し、更新日時は1秒以上ずつ後になる', async () => {
        const { clicked_mi_check, is_checked_mi, update_mi } = setup()
        for (const checked of [true, false, true]) {
            await clicked_mi_check(new_click())
            expect(is_checked_mi.value).toBe(checked)
        }
        const saved = update_mi.mock.calls.map(([req]) => req.mi)
        expect(saved.map((mi) => mi.is_checked)).toEqual([true, false, true])
        const seconds = saved.map((mi) => Math.floor(mi.update_time.getTime() / 1000))
        expect(seconds[1]).toBeGreaterThan(seconds[0])
        expect(seconds[2]).toBeGreaterThan(seconds[1])
    })

    test('保存中に前の保存の取り直しが届いても、切り替えた表示を戻さない', async () => {
        let respond: (value: unknown) => void = () => { }
        const { clicked_mi_check, is_checked_mi, props } = setup({
            update_mi: vi.fn().mockReturnValue(new Promise((resolve) => { respond = resolve })),
        })
        const clicked = clicked_mi_check(new_click())
        Object.assign(props, { kyou: createKyou({ is_checked: false, saved_is_checked: false, has_mi: true }) })
        await nextTick()
        await new Promise((resolve) => setTimeout(resolve, 0))
        expect(is_checked_mi.value).toBe(true)
        respond({ errors: [], messages: [] })
        await clicked
        expect(is_checked_mi.value).toBe(true)
    })
})

describe('useMiKyouView チェックボックスのクリック', () => {
    test.each([
        { name: '切り替えるとき', is_readonly_mi_check: false },
        { name: '読み取り専用のとき', is_readonly_mi_check: true },
    ])('$nameも、記録の親にブラウザの動作を止めさせない', async ({ is_readonly_mi_check }) => {
        const { clicked_mi_check, update_mi } = setup({ is_readonly_mi_check })
        const e = new_click()
        const clicked = clicked_mi_check(e)
        // 親のリスナーは、保存を待たずに同じクリックの中で呼ばれる
        prevent_click_default(e)
        expect(e.defaultPrevented).toBe(false)
        await clicked
        expect(update_mi).toHaveBeenCalledTimes(is_readonly_mi_check ? 0 : 1)
    })

    test('保存中に押しても、保存は増えず、親にも止めさせない', async () => {
        const { clicked_mi_check, update_mi } = setup()
        const first = clicked_mi_check(new_click())
        const e = new_click()
        const second = clicked_mi_check(e)
        prevent_click_default(e)
        await Promise.all([first, second])
        expect(e.defaultPrevented).toBe(false)
        expect(update_mi).toHaveBeenCalledTimes(1)
    })
})
