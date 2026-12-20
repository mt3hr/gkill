import { readFileSync, readdirSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, test } from 'vitest'

// 記録の右クリックメニューは種類ごとに別の部品なので、1つだけ足し忘れても画面では気付きにくい
describe('記録の右クリックメニュー', () => {
    const dir = resolve(__dirname, '../../../pages/views')
    const menus = readdirSync(dir).filter(name => name.endsWith('-context-menu.vue'))
        .map(name => ({ name: name, source: readFileSync(resolve(dir, name), 'utf-8') }))
        // リポストできるのは記録だけ（タグ・設定の項目などのメニューには無い）
        .filter(menu => menu.source.includes('show_confirm_rekyou_dialog()'))

    test('全部の種類に「類似検索」がある', () => {
        expect(menus.length).toBeGreaterThanOrEqual(11)
        const missing = menus.filter(menu => !menu.source.includes("emits('requested_open_rykv_dialog', 'similar_kyous', kyou)")
            || !menu.source.includes('v-if="is_similar_search_usable(application_config)"')).map(menu => menu.name)
        expect(missing).toEqual([])
    })
})
