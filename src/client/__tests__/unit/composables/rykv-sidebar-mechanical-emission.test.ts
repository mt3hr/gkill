/**
 * サイドバーの機械的な updated_query 発火の遮断の検証（rykv側・mi側）。
 *
 * 列クリック等で find_kyou_query を差し替えると、子ビューのprops同期の直後に発生する余分なイベントが
 * emits_current_query へ機械的に届く（1tickより遅れて来るのでタイミングでは抑止できない）。
 * これがそのまま updated_query になると、ホットリロードデフォルトONの環境では
 * 「検索中の列をクリック→実行中の検索がabortされ最初からやり直し」となり、
 * 重いデータではほとんど反応しなくなる（実測で確定）。
 *
 * 固定する条件:
 * - 再生成結果が同期済みクエリと同値なら emits_current_query は emit しない（値比較ガード）
 * - generate_query は同期済みクエリと同じ結果を返す（とくに include_*_mi をtrue固定で
 *   ずらさない。ずれると、値の比較によるガードも search() 側の deep_equals の比較も働かなくなる）
 * - 旧形式JSON（use_*フラグ入り）を parse_find_kyou_query で読んだ列でも同じ結果になり、
 *   use_* キーがインスタンスへ復活しない（復活すると deep_equals のキー数の比較がずっと一致しなくなる）
 * - ユーザーの実編集（ウィジェット値の変化）は従来どおり emit される
 *
 * 子ビューはテンプレートrefがnullのままなので、generate_query の子由来ブロックはスキップされる。
 * 実編集の再現はrefへモックを入れて行う。
 */
import { describe, expect, test, vi } from 'vitest'

// req_res は GkillAPIRequest を継承する。GkillAPIRequest→GkillAPI→ApplicationConfig→req_res の
// 循環importがあるため、本番同様に gkill-api を先に評価させないと class extends が undefined になる
import '@/classes/api/gkill-api'

import { nextTick, reactive } from 'vue'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { build_similar_kyous_column_query } from '@/classes/similar-kyous-query'
import { KyouSortType, normalize_result_options } from '@/classes/api/find_query/kyou-sort-type'
import { deep_equals } from '@/classes/deep-equals'
import { useKeywordQuery } from '@/classes/use-keyword-query'
import { useRykvQueryEditorSideBar } from '@/classes/use-rykv-query-editor-side-bar'
import { useMiQueryEditorSidebar } from '@/classes/use-mi-query-editor-sidebar'
import type { RykvQueryEditorSidebarProps } from '@/pages/views/rykv-query-editor-sidebar-props'
import type { RykvQueryEditorSidebarEmits } from '@/pages/views/rykv-query-editor-sidebar-emits'
import type { MiQueryEditorSidebarProps } from '@/pages/views/mi-query-editor-sidebar-props'
import type { MiQueryEditorSidebarEmits } from '@/pages/views/mi-query-editor-sidebar-emits'

function collect_emits(): { emitted: Array<{ event: string, payload: unknown }>, emits: (event: string, ...args: Array<unknown>) => void } {
    const emitted: Array<{ event: string, payload: unknown }> = []
    const emits = (event: string, ...args: Array<unknown>) => {
        emitted.push({ event: event, payload: args[0] })
    }
    return { emitted, emits }
}

function createRykvView() {
    const { emitted, emits } = collect_emits()
    const props = reactive({
        application_config: new ApplicationConfig(),
        gkill_api: { generate_uuid: () => 'generated-uuid' },
        find_kyou_query: new FindKyouQuery(),
        inited: false,
        app_title_bar_height: 50,
        app_content_height: 800,
        app_content_width: 1200,
    }) as unknown as RykvQueryEditorSidebarProps & { find_kyou_query: FindKyouQuery }
    const view = useRykvQueryEditorSideBar({ props, emits: emits as unknown as RykvQueryEditorSidebarEmits })
    return { view, props, emitted }
}

function createMiView() {
    const { emitted, emits } = collect_emits()
    const props = reactive({
        application_config: new ApplicationConfig(),
        gkill_api: { generate_uuid: () => 'generated-uuid' },
        find_kyou_query: new FindKyouQuery(),
        inited: false,
        app_title_bar_height: 50,
        app_content_height: 800,
        app_content_width: 1200,
    }) as unknown as MiQueryEditorSidebarProps & { find_kyou_query: FindKyouQuery }
    const view = useMiQueryEditorSidebar({ props, emits: emits as unknown as MiQueryEditorSidebarEmits })
    return { view, props, emitted }
}

function updated_query_events(emitted: Array<{ event: string, payload: unknown }>): Array<{ event: string, payload: unknown }> {
    return emitted.filter((emit) => emit.event === 'updated_query')
}

describe('rykvサイドバーの機械的updated_query遮断', () => {
    test('並び順と意味検索の絞り方は、サイドバーに欄が無くても引き継ぐ', async () => {
        const { view, props, emitted } = createRykvView()
        const column_query = view.generate_query('column-1')
        column_query.sort_type = KyouSortType.create_time_desc
        column_query.is_sort_type_selected = true
        props.find_kyou_query = column_query
        await nextTick()

        expect(deep_equals(view.generate_query('column-1'), column_query), '並び順が引き継がれていない').toBe(true)
        view.emits_current_query()
        expect(updated_query_events(emitted), '並び順を変えただけで検索し直している').toHaveLength(0)
    })

    test('デフォルト列クエリを同期した直後の emits_current_query は emit しない', async () => {
        const { view, props, emitted } = createRykvView()
        const column_query = new FindKyouQuery()
        column_query.query_id = 'column-1'
        props.find_kyou_query = column_query
        await nextTick()

        view.emits_current_query()

        expect(updated_query_events(emitted), '機械的な発火が検索(updated_query)になってはいけない').toHaveLength(0)
    })

    test('generate_query は自身の出力を同期しても同じ結果を返す', async () => {
        const { view, props, emitted } = createRykvView()
        const generated = view.generate_query('column-fixpoint')
        props.find_kyou_query = generated
        await nextTick()

        expect(deep_equals(view.generate_query('column-fixpoint'), generated), '再生成が同期済みクエリからドリフトしている').toBe(true)

        view.emits_current_query()
        expect(updated_query_events(emitted)).toHaveLength(0)
    })

    test('include_*_mi はtrue固定せず列クエリから引き継ぐ（条件がずれないこと）', async () => {
        const { view, props } = createRykvView()
        const column_query = new FindKyouQuery()
        column_query.query_id = 'column-1'
        // FindKyouQueryコンストラクタのデフォルト値: create=true, 他4つ=false
        expect(column_query.include_create_mi).toBe(true)
        expect(column_query.include_check_mi).toBe(false)
        props.find_kyou_query = column_query
        await nextTick()

        const regenerated = view.generate_query('column-1')
        expect(regenerated.include_create_mi).toBe(true)
        expect(regenerated.include_check_mi).toBe(false)
        expect(regenerated.include_limit_mi).toBe(false)
        expect(regenerated.include_start_mi).toBe(false)
        expect(regenerated.include_end_mi).toBe(false)
        expect(deep_equals(regenerated, column_query), '無編集の再生成は列クエリと同値でなければならない').toBe(true)
    })

    test('旧形式JSON(use_*入り)を読み込んだ列でも同じ結果になり、use_*キーは復活しない', async () => {
        const { view, props, emitted } = createRykvView()

        // 列のchildless再生成と同値になる旧形式JSONを作る:
        // 新形式の生成結果をJSON化し、旧世代ビルドが書いていた use_* フラグ群と
        // update_time を混ぜる（値は新形式へ正規化すると元の null/[] に一致する組み合わせ）
        const base = JSON.parse(JSON.stringify(view.generate_query('legacy-col'))) as Record<string, unknown>
        const legacy_json = {
            ...base,
            use_words: false,
            use_timeis: false,
            use_timeis_tags: false,
            use_tags: true,
            use_reps: true,
            use_rep_types: false,
            use_map: false,
            use_calendar: false,
            use_playing: false,
            use_period_of_time: false,
            use_mi_board_name: false,
            use_mi_sort_type: false,
            use_mi_check_state: false,
            use_include_id: false,
            use_update_time: false,
            update_time: '2020-01-01T00:00:00.000Z',
        }
        const parsed = FindKyouQuery.parse_find_kyou_query(legacy_json)

        // 旧キーがインスタンスへ混入しない（混入すると deep_equals のキー数比較が永久に破れる）
        const parsed_keys = Object.keys(parsed)
        expect(parsed_keys.filter((key) => key.startsWith('use_'))).toEqual([])
        expect(parsed_keys).not.toContain('update_time')

        props.find_kyou_query = parsed
        await nextTick()

        // 同期済みクエリに対して generate_query は同じ結果を返す（use_* が復活すればここで一致しなくなる）
        const regenerated = view.generate_query('legacy-col')
        expect(Object.keys(regenerated).filter((key) => key.startsWith('use_'))).toEqual([])
        expect(deep_equals(regenerated, parsed), '旧形式由来の列で再生成がドリフトしている').toBe(true)

        view.emits_current_query()
        expect(updated_query_events(emitted), '旧形式由来の列で deep_equals ガードが破れている').toHaveLength(0)
    })

    test('ユーザーの実編集は従来どおり emit される', async () => {
        const { view, props, emitted } = createRykvView()
        const column_query = new FindKyouQuery()
        column_query.query_id = 'column-1'
        props.find_kyou_query = column_query
        await nextTick()

        // キーワード欄をONにして入力した状態のfake
        view.keyword_query.value = {
            get_use_words: () => true,
            get_use_word_and_search: () => false,
            get_keywords: () => '写真',
            get_semantic_text: () => null,
            get_similar_kyou_id: () => null,
        } as unknown as typeof view.keyword_query.value

        view.emits_current_query()

        const updated = updated_query_events(emitted)
        expect(updated, '実編集の emit まで捨ててはいけない').toHaveLength(1)
        const payload = updated[0].payload as FindKyouQuery
        expect(payload.words, '有効時は未パースプレースホルダの[]').toEqual([])
        expect(payload.not_words).toEqual([])
        expect(payload.keywords).toBe('写真')
        expect(payload.query_id, 'query_id は列のものを維持する').toBe('column-1')
    })
})

describe('miサイドバーの機械的updated_query遮断', () => {
    test('並び順と意味検索の絞り方は、サイドバーに欄が無くても引き継ぐ', async () => {
        const { view, props, emitted } = createMiView()
        const column_query = view.generate_query('column-1')
        column_query.sort_type = KyouSortType.create_time_desc
        column_query.is_sort_type_selected = true
        props.find_kyou_query = column_query
        await nextTick()

        expect(deep_equals(view.generate_query('column-1'), column_query), '並び順が引き継がれていない').toBe(true)
        view.emits_current_query()
        expect(updated_query_events(emitted), '並び順を変えただけで検索し直している').toHaveLength(0)
    })

    test('generate_query の出力を同期した直後の emits_current_query は emit しない（固定点）', async () => {
        const { view, props, emitted } = createMiView()
        const generated = view.generate_query('mi-column-1')
        props.find_kyou_query = generated
        await nextTick()

        expect(deep_equals(view.generate_query('mi-column-1'), generated), '再生成が同期済みクエリからドリフトしている').toBe(true)

        view.emits_current_query()
        expect(updated_query_events(emitted), '機械的な発火が検索(updated_query)になってはいけない').toHaveLength(0)
    })

    test('ユーザーの実編集は従来どおり emit される', async () => {
        const { view, props, emitted } = createMiView()
        const generated = view.generate_query('mi-column-1')
        props.find_kyou_query = generated
        await nextTick()

        view.keyword_query.value = {
            get_use_words: () => true,
            get_use_word_and_search: () => true,
            get_keywords: () => '牛乳',
            get_semantic_text: () => null,
            get_similar_kyou_id: () => null,
        } as unknown as typeof view.keyword_query.value

        view.emits_current_query()

        const updated = updated_query_events(emitted)
        expect(updated, '実編集の emit まで捨ててはいけない').toHaveLength(1)
        const payload = updated[0].payload as FindKyouQuery
        expect(payload.words, '有効時は未パースプレースホルダの[]').toEqual([])
        expect(payload.words_and).toBe(true)
        expect(payload.keywords).toBe('牛乳')
        expect(payload.query_id).toBe('mi-column-1')
    })
})

// キーワード欄は本物（useKeywordQuery）をつなぐ。欄と条件のどちらかだけが「意味」になると、
// 触っていないのに検索し直すか、選んだのに送られないかのどちらかになる
describe.each([
    ['rykv', createRykvView],
    ['mi', createMiView],
] as Array<[string, () => ReturnType<typeof createRykvView>]>)('%sサイドバーの意味検索', (_name, create) => {
    function config_with_model(): ApplicationConfig {
        const application_config = new ApplicationConfig()
        application_config.is_semantic_search_available = true
        return application_config
    }

    async function create_connected_view(application_config: ApplicationConfig = config_with_model()) {
        const { view, props, emitted } = create()
        const base = view.generate_query('column-1')
        base.semantic_text = '旅行に行きたかった頃'
        base.keywords = '旅行に行きたかった頃'
        normalize_result_options(base)
        const keyword_props = reactive({ find_kyou_query: base, application_config, inited: true })
        const keyword_view = useKeywordQuery({ props: keyword_props as never, emits: vi.fn() as never })
        view.keyword_query.value = keyword_view as unknown as typeof view.keyword_query.value
        props.find_kyou_query = base
        keyword_props.find_kyou_query = base.clone()
        await nextTick()
        await nextTick()
        return { view, props, emitted, keyword_props, keyword_view }
    }

    test('「意味」の列の条件を同期した直後は emit しない', async () => {
        const { view, emitted } = await create_connected_view()
        view.emits_current_query()
        expect(updated_query_events(emitted)).toHaveLength(0)
    })

    // 出力した画面の設定は「モデルが無い」で埋め込まれる。読み替えると埋め込んだ条件と食い違い、埋め込んだ記録が条件で絞り直されて欠ける
    test('HTML 出力では、モデルが無くても「意味」の列の条件を読み替えない', async () => {
        const application_config = new ApplicationConfig()
        application_config.for_export_kyou = true
        const { view, emitted } = await create_connected_view(application_config)
        view.emits_current_query()
        expect(updated_query_events(emitted)).toHaveLength(0)
    })

    test('And に切り替えると words に、「意味」へ戻すと semantic_text になる', async () => {
        const { view, emitted, keyword_view } = await create_connected_view()

        keyword_view.onChangedSearchLogic('and')
        view.emits_current_query()
        const to_words = updated_query_events(emitted)[0].payload as FindKyouQuery
        expect(to_words.words).toEqual([])
        expect(to_words.not_words).toEqual([])
        expect(to_words.words_and).toBe(true)
        expect(to_words.semantic_text).toBeNull()
        expect(to_words.keywords, '入れた文は残る').toBe('旅行に行きたかった頃')

        keyword_view.onChangedSearchLogic('semantic')
        keyword_view.cloned_find_query.value.keywords = '別の文'
        view.emits_current_query()
        const to_semantic = updated_query_events(emitted)[1].payload as FindKyouQuery
        expect(to_semantic.semantic_text).toBe('別の文')
        expect(to_semantic.words, 'ワード検索と同時に掛けない').toBeNull()
        expect(to_semantic.not_words).toBeNull()
    })

    test('「類似」に切り替えると similar_kyou_id だけになり、読み直しても検索し直さない。クリアで外れる', async () => {
        const { view, props, emitted, keyword_view } = await create_connected_view()
        keyword_view.onChangedSearchLogic('similar')
        keyword_view.similar_kyou_id.value = 'kyou-a'
        view.emits_current_query()
        const to_similar = updated_query_events(emitted)[0].payload as FindKyouQuery
        expect(to_similar).toMatchObject({ similar_kyou_id: 'kyou-a', semantic_text: null, words: null, not_words: null })

        props.find_kyou_query = to_similar
        await nextTick()
        view.emits_current_query()
        expect(updated_query_events(emitted)).toHaveLength(1)

        view.emits_cleard_keyword_query()
        const cleared = updated_query_events(emitted)[1].payload as FindKyouQuery
        expect(cleared).toMatchObject({ similar_kyou_id: null, semantic_text: null, words: null, keywords: '' })
    })

    test('「類似検索」で開いた列は、サイドバーが作り直しても同じ条件になる（触っていないのに検索し直さない）', async () => {
        const { view, props, emitted, keyword_props } = await create_connected_view()
        const default_query = view.get_default_query()
        if (default_query.for_mi) {
            return // タスクの画面では、列ではなくダイアログで開く
        }
        view.rep_query.value = {
            get_use_rep: () => props.find_kyou_query.reps !== null, get_checked_reps: () => [],
            get_checked_devices: () => props.find_kyou_query.devices_in_sidebar, get_checked_rep_types: () => props.find_kyou_query.rep_types_in_sidebar,
        } as never
        view.tag_query.value = { get_use_tag: () => props.find_kyou_query.tags !== null, get_tags: () => [], get_is_and_search: () => false } as never
        const query = build_similar_kyous_column_query('kyou-a', default_query, props.application_config)
        query.query_id = 'col-similar'
        props.find_kyou_query = query
        keyword_props.find_kyou_query = query.clone()
        await nextTick()
        await nextTick()
        expect(view.generate_query(query.query_id)).toEqual(query)
        view.emits_current_query()
        expect(updated_query_events(emitted)).toHaveLength(0)
    })

    test('「意味」に切り替えると近い順になり、戻すと関連日時の新しい順に戻る。選んだ並び順は変えない', async () => {
        const { view, props, emitted, keyword_props, keyword_view } = await create_connected_view()
        const switch_to = async (logic: 'semantic' | 'or') => {
            keyword_view.onChangedSearchLogic(logic)
            view.emits_current_query()
            const query = updated_query_events(emitted).at(-1)!.payload as FindKyouQuery
            props.find_kyou_query = query
            keyword_props.find_kyou_query = query.clone()
            await nextTick()
            return query
        }
        await switch_to('or')
        expect((await switch_to('semantic')).sort_type).toBe(KyouSortType.semantic_score)
        const words = await switch_to('or')
        expect(words.sort_type).toBe(KyouSortType.related_time_desc)

        const selected = words.clone()
        selected.sort_type = KyouSortType.update_time_desc
        selected.is_sort_type_selected = true
        props.find_kyou_query = selected
        await nextTick()
        expect((await switch_to('semantic')).sort_type).toBe(KyouSortType.update_time_desc)
        expect((await switch_to('or')).sort_type).toBe(KyouSortType.update_time_desc)
    })

    test('クリアで意味検索も外れる', async () => {
        const { view, emitted } = await create_connected_view()
        view.emits_cleard_keyword_query()
        const cleared = updated_query_events(emitted)[0].payload as FindKyouQuery
        expect(cleared.semantic_text).toBeNull()
        expect(cleared.words).toBeNull()
        expect(cleared.keywords).toBe('')
    })
})
