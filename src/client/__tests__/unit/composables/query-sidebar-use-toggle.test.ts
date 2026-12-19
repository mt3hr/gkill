/**
 * rykv / mi のサイドバーで、見出しの「記録保存場所」「タグ」のチェックを外したときの検索条件。
 *
 * 固定する条件:
 * - 見出しを外すと、その節では絞らない（`reps: null` / `tags: null`）。ツリーで選んでいるものは条件に入れない
 * - 付け直したら、ツリーの選択でまた絞る
 * - 付け直したときにツリーで何も選んでいなければ（外した状態で開いた列など）、0件にせずデフォルトへ戻す（節の「クリア」と同じ）
 *
 * 子ビューはテンプレート ref にモックを入れて、generate_query が呼ぶ getter だけを用意する。
 */
import { describe, expect, test, vi } from 'vitest'

// req_res は GkillAPIRequest を継承する。GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の
// 循環importがあるため、本番同様に gkill-api を先に評価させないと class extends が undefined になる
import '@/classes/api/gkill-api'

import { reactive } from 'vue'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { useRykvQueryEditorSideBar } from '@/classes/use-rykv-query-editor-side-bar'
import { useMiQueryEditorSidebar } from '@/classes/use-mi-query-editor-sidebar'
import type { RykvQueryEditorSidebarProps } from '@/pages/views/rykv-query-editor-sidebar-props'
import type { RykvQueryEditorSidebarEmits } from '@/pages/views/rykv-query-editor-sidebar-emits'
import type { MiQueryEditorSidebarProps } from '@/pages/views/mi-query-editor-sidebar-props'
import type { MiQueryEditorSidebarEmits } from '@/pages/views/mi-query-editor-sidebar-emits'

function make_props() {
    return reactive({
        application_config: new ApplicationConfig(),
        gkill_api: { generate_uuid: () => 'generated-uuid' },
        find_kyou_query: new FindKyouQuery(),
        inited: false,
        app_title_bar_height: 50,
        app_content_height: 800,
        app_content_width: 1200,
    })
}

function collect_emits() {
    const emitted: Array<{ event: string, payload: unknown }> = []
    const emits = (event: string, ...args: Array<unknown>) => {
        emitted.push({ event: event, payload: args[0] })
    }
    return { emitted, emits }
}

function updated_queries(emitted: Array<{ event: string, payload: unknown }>): Array<FindKyouQuery> {
    return emitted.filter(e => e.event === 'updated_query').map(e => e.payload as FindKyouQuery)
}

function fake_tag_query(state: { use_tag: boolean, tags: Array<string> }) {
    return {
        get_use_tag: () => state.use_tag,
        get_tags: () => state.tags.concat(),
        get_is_and_search: () => false,
        update_check: vi.fn(),
    }
}

function fake_rep_query(state: { use_rep: boolean, reps: Array<string> }) {
    return {
        get_use_rep: () => state.use_rep,
        get_checked_reps: () => state.reps.concat(),
        get_checked_devices: () => ['DeviceA'],
        get_checked_rep_types: () => ['kmemo'],
        update_check_devices: vi.fn(),
        update_check_rep_types: vi.fn(),
        update_check_reps: vi.fn(),
    }
}

function create_rykv_view() {
    const { emitted, emits } = collect_emits()
    const props = make_props() as unknown as RykvQueryEditorSidebarProps
    const view = useRykvQueryEditorSideBar({ props, emits: emits as unknown as RykvQueryEditorSidebarEmits })
    const tag_state = { use_tag: true, tags: ['TagA'] }
    const rep_state = { use_rep: true, reps: ['Kmemo_TestPC_20240101'] }
    const tag_query = fake_tag_query(tag_state)
    const rep_query = fake_rep_query(rep_state)
    view.tag_query.value = tag_query as unknown as typeof view.tag_query.value
    view.rep_query.value = rep_query as unknown as typeof view.rep_query.value
    return { view, emitted, tag_state, rep_state, tag_query, rep_query }
}

function create_mi_view() {
    const { emitted, emits } = collect_emits()
    const props = make_props() as unknown as MiQueryEditorSidebarProps
    const view = useMiQueryEditorSidebar({ props, emits: emits as unknown as MiQueryEditorSidebarEmits })
    const tag_state = { use_tag: true, tags: ['TagA'] }
    const tag_query = fake_tag_query(tag_state)
    view.tag_query.value = tag_query as unknown as typeof view.tag_query.value
    return { view, emitted, tag_state, tag_query }
}

describe('rykv のサイドバー: 見出しの「記録保存場所」「タグ」を外す', () => {
    test('外すと reps / tags は null（絞らない）。プロファイル・記録分類のチェックは表示用に残す', () => {
        const { view, tag_state, rep_state } = create_rykv_view()
        tag_state.use_tag = false
        rep_state.use_rep = false
        const query = view.generate_query('column-1')
        expect(query.tags).toBeNull()
        expect(query.reps).toBeNull()
        expect(query.devices_in_sidebar).toEqual(['DeviceA'])
        expect(query.rep_types_in_sidebar).toEqual(['kmemo'])
    })

    test('付けていればツリーの選択で絞る', () => {
        const { view } = create_rykv_view()
        const query = view.generate_query('column-1')
        expect(query.tags).toEqual(['TagA'])
        expect(query.reps).toEqual(['Kmemo_TestPC_20240101'])
    })

    test('見出しの付け外しで条件を上げ直す', () => {
        const { view, emitted, tag_state, rep_state } = create_rykv_view()
        tag_state.use_tag = false
        view.onTagQueryRequestUpdateUseTag(false)
        rep_state.use_rep = false
        view.onRepQueryRequestUpdateUseRep(false)
        const queries = updated_queries(emitted)
        expect(queries).toHaveLength(2)
        expect(queries[0].tags).toBeNull()
        expect(queries[1].reps).toBeNull()
    })

    test('付け直したときに何も選んでいなければ、0件にせずデフォルトへ戻す（節の「クリア」と同じ）', () => {
        const { view, emitted, tag_state, rep_state, tag_query, rep_query } = create_rykv_view()
        tag_state.tags = []
        view.onTagQueryRequestUpdateUseTag(true)
        expect(tag_query.update_check, 'デフォルトのチェックをツリーへ書き戻す').toHaveBeenCalledTimes(1)

        rep_state.reps = []
        view.onRepQueryRequestUpdateUseRep(true)
        expect(rep_query.update_check_reps).toHaveBeenCalledTimes(1)

        const queries = updated_queries(emitted)
        expect(queries).toHaveLength(2)
        expect(queries[0].tags, 'デフォルトの条件のタグ（非 null）').not.toBeNull()
        expect(queries[1].reps, 'デフォルトの条件の記録保存場所（非 null）').not.toBeNull()
    })
})

describe('mi のサイドバー: 見出しの「タグ」を外す', () => {
    test('外すと tags は null（絞らない）。付けていればツリーの選択で絞る', () => {
        const { view, tag_state } = create_mi_view()
        expect(view.generate_query('column-1').tags).toEqual(['TagA'])
        tag_state.use_tag = false
        expect(view.generate_query('column-1').tags).toBeNull()
    })

    test('付け直したときに何も選んでいなければデフォルトへ戻す', () => {
        const { view, emitted, tag_state, tag_query } = create_mi_view()
        tag_state.tags = []
        view.onTagQueryRequestUpdateUseTag(true)
        expect(tag_query.update_check).toHaveBeenCalledTimes(1)
        expect(updated_queries(emitted)).toHaveLength(1)
    })
})
