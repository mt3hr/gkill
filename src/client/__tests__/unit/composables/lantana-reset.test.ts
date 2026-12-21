/**
 * 気分の追加・編集画面の「リセット」が、押した花を元に戻すことを確かめる。
 *
 * 押した結果は花の部品（LantanaFlowersView）の中にだけあり、画面側の mood は変わらない。
 * mood に同じ値を入れ直すだけでは花の部品へ何も伝わらず、見た目も保存される値も押したままだった。
 */
import { describe, expect, test, vi } from 'vitest'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/classes/api/gkill-api', () => ({
    GkillAPI: { get_gkill_api: vi.fn(() => ({ generate_uuid: () => 'mock-uuid' })) },
}))
vi.mock('@/classes/delete-gkill-cache', () => ({ default: vi.fn().mockResolvedValue(undefined) }))

import { createMockGkillAPI } from '../../helpers/mock-api'
import { makeKyouWithLantana } from '../../helpers/factory'
import { useAddLantanaView } from '@/classes/use-add-lantana-view'
import { useEditLantanaView } from '@/classes/use-edit-lantana-view'

describe('気分の「リセット」', () => {
    const base_props = () => ({ gkill_api: createMockGkillAPI(), application_config: {} })

    test('追加画面は花を最初の値に戻す', () => {
        const view = useAddLantanaView({ props: base_props() as never, emits: vi.fn() as never })
        const set_mood = vi.fn()
        view.edit_lantana_flowers.value = { set_mood } as never
        view.reset()
        expect(set_mood).toHaveBeenCalledWith(view.mood.value)
    })

    test('編集画面は花を保存されている値に戻す', () => {
        const kyou = makeKyouWithLantana(7) as Record<string, unknown>
        kyou.clone = () => ({ ...kyou, load_all: vi.fn().mockResolvedValue([]), load_typed_datas: vi.fn().mockResolvedValue([]) })
        const view = useEditLantanaView({ props: { ...base_props(), kyou } as never, emits: vi.fn() as never })
        const set_mood = vi.fn()
        view.edit_lantana_flowers.value = { set_mood } as never
        view.reset()
        expect(set_mood).toHaveBeenCalledWith(7)
    })
})
