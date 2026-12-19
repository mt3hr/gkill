/**
 * 集計ビューの定義（タブ）のデフォルト値と名前。
 *
 * - 設定が空の利用者に「デフォルト」のタブが2つ並んでいた。以前のデフォルト値 [[], []]（項目の配列・リストの配列）が
 *   「定義の配列」と読まれ、空の定義が2つになっていたため。保存済みのこの値も1つの空の定義として読む
 * - 途中の定義を消してから足すと、残っている定義と同じ名前になっていた
 */
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'

vi.mock('@/classes/dnote/kyou-loader', () => ({
    default: vi.fn(async (_abort: unknown, kyous: unknown[]) => kyous),
}))

import { useDnoteView } from '@/classes/use-dnote-view'
import type { DnoteViewProps } from '@/pages/views/dnote-view-props'
import type { DnoteEmits } from '@/pages/views/dnote-emits'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'

async function make_view(dnote_json_data: unknown) {
    const view = useDnoteView({
        props: {
            gkill_api: {},
            application_config: { dnote_json_data: dnote_json_data },
            query: new FindKyouQuery(),
            checked_kyous: [],
            app_content_height: 0,
            app_content_width: 0,
            editable: true,
        } as unknown as DnoteViewProps,
        emits: vi.fn() as unknown as DnoteEmits,
    })
    await nextTick()
    return view
}

describe('集計ビューの定義', () => {
    it.each([
        ['空の配列', []],
        ['以前のデフォルト値', [[], []]],
        ['未設定', null],
    ])('%s は、空の定義1つになる', async (_name, dnote_json_data) => {
        const view = await make_view(dnote_json_data)
        expect(view.dnote_definitions.value).toHaveLength(1)
        expect(view.is_empty_definition(view.dnote_definitions.value[0])).toBe(true)
    })

    it('GkillAPI は、定義が空の利用者に以前の形のデフォルト値を入れない', () => {
        const source = readFileSync(resolve(__dirname, '../../../classes/api/gkill-api.ts'), 'utf-8')
        expect(source).toMatch(/dnote_json_data = \[\]/)
        expect(source).not.toMatch(/dnote_json_data = \[\[\]/)
    })

    it('途中の定義を消してから足しても、残っている定義と同じ名前にならない', async () => {
        const view = await make_view([])
        view.add_definition()
        view.add_definition()
        view.current_definition_index.value = 1
        view.delete_current_definition()
        view.add_definition()
        const names = view.dnote_definitions.value.map(def => def.name)
        expect(new Set(names).size, names.join(' / ')).toBe(names.length)
    })

    it('項目が1つでもあれば空ではない', async () => {
        const view = await make_view([])
        const def = view.dnote_definitions.value[0]
        def.trends.push({} as never)
        expect(view.is_empty_definition(def)).toBe(false)
    })
})
