/**
 * プラグインが提供しているリポジトリ名の一覧（usePluginRepNames）のテスト。
 *
 * 右クリックメニューが「編集」「削除」を出すかどうかの判定に使う。メニューは一覧の行の数だけ作られるので、
 * 作るたびに取りに行くと、同じ通信が行の数だけ飛ぶ。
 */
import { beforeEach, describe, expect, test, vi } from 'vitest'

const get_plugin_list = vi.fn()

vi.mock('@/classes/api/gkill-api', () => ({
    GkillAPI: { get_gkill_api: () => ({ get_plugin_list }) },
}))

import { reset_plugin_rep_names_for_test, usePluginRepNames } from '@/classes/use-plugin-rep-names'

async function settle(): Promise<void> {
    await new Promise((resolve) => setTimeout(resolve, 0))
}

beforeEach(() => {
    get_plugin_list.mockReset()
    reset_plugin_rep_names_for_test()
})

describe('usePluginRepNames', () => {
    test('取得は1回だけで、先に使い始めたほうにも後から使うほうにも同じ結果が届く', async () => {
        get_plugin_list.mockResolvedValue({ plugins: [{ rep_name: 'PluginRepA' }, { rep_name: '' }], errors: null })
        const first = usePluginRepNames()
        const second = usePluginRepNames()
        expect(first.is_plugin_rep('PluginRepA'), '取得が終わるまでは false').toBe(false)
        await settle()
        const third = usePluginRepNames()
        await settle()

        expect(get_plugin_list).toHaveBeenCalledTimes(1)
        for (const { is_plugin_rep } of [first, second, third]) {
            expect(is_plugin_rep('PluginRepA')).toBe(true)
            expect(is_plugin_rep('Kmemo_TestPC_20240101')).toBe(false)
        }
    })

    test('リポジトリ名の無いプラグインがあっても、名前の無い記録をプラグインの記録とみなさない', async () => {
        get_plugin_list.mockResolvedValue({ plugins: [{ rep_name: '' }], errors: [] })
        const { is_plugin_rep, plugin_rep_names } = usePluginRepNames()
        await settle()

        expect(plugin_rep_names.value.size).toBe(0)
        for (const rep_name of ['', null, undefined]) {
            expect(is_plugin_rep(rep_name)).toBe(false)
        }
    })

    test.each([
        ['通信に失敗した', () => Promise.reject(new Error('通信の失敗（テスト用）'))],
        ['サーバがエラーを返した', () => Promise.resolve({ plugins: null, errors: [{ error_code: 'ERR000000', error_message: 'テスト用のエラー' }] })],
    ])('%sら、次に使うときに取り直す', async (_name, fail) => {
        get_plugin_list.mockImplementationOnce(fail)
        get_plugin_list.mockResolvedValue({ plugins: [{ rep_name: 'PluginRepA' }], errors: [] })
        const first = usePluginRepNames()
        await settle()
        expect(first.is_plugin_rep('PluginRepA')).toBe(false)

        usePluginRepNames()
        await settle()
        expect(get_plugin_list).toHaveBeenCalledTimes(2)
        expect(first.is_plugin_rep('PluginRepA')).toBe(true)
    })
})
