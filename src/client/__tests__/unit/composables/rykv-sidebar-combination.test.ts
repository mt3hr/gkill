/**
 * rykv のサイドバーで、条件を組み合わせたときの編集。
 *
 * 各節（キーワード・タグなど）には選んだ条件だけを渡し、generate_query は列の条件の全体を返す。
 * 全体のうち選んでいない条件が1つでも変わると、列を押しただけで検索し直すか、触っていない条件が書き換わる。
 */
import { describe, expect, test, vi } from 'vitest'

import '@/classes/api/gkill-api'

import { nextTick, reactive } from 'vue'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { SavedFindQueryConfig } from '@/classes/datas/config/saved-find-query-config'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { add_condition, has_combination, list_conditions } from '@/classes/api/find_query/find-query-tree'
import { describe_condition } from '@/classes/find-query-summary'
import { build_share_scope_lines } from '@/classes/share-scope-lines'
import { useKeywordQuery } from '@/classes/use-keyword-query'
import { useQueryCombination } from '@/classes/use-query-combination'
import { useRykvQueryEditorSideBar } from '@/classes/use-rykv-query-editor-side-bar'

/** サイドバーに、本物のキーワード欄と条件の一覧をつなぐ */
async function create_view(application_config = new ApplicationConfig()) {
    let count = 0
    const gkill_api = { generate_uuid: () => `id-${++count}` }
    const updated = new Array<FindKyouQuery>()
    const props = reactive({
        application_config, gkill_api, find_kyou_query: new FindKyouQuery(), inited: false,
        app_title_bar_height: 50, app_content_height: 800, app_content_width: 1200, semantic_pending_count: 0,
    })
    const view = useRykvQueryEditorSideBar({
        props: props as never,
        emits: ((event: string, query: FindKyouQuery) => { if (event === 'updated_query') updated.push(query) }) as never,
    })
    const keyword_props = reactive({ find_kyou_query: view.query, application_config, inited: true })
    const keyword_view = useKeywordQuery({ props: keyword_props as never, emits: vi.fn() as never })
    view.keyword_query.value = keyword_view as never
    const combination = useQueryCombination({
        props: reactive({
            gkill_api, find_kyou_query: view.whole_query, selected_condition_id: view.selected_condition_id, default_query: view.default_query,
        }) as never,
        emits: ((event: string, payload: never) => event === 'requested_edit_tree' ? view.edit_tree(payload) : view.select_condition(payload)) as never,
    })
    const flush = async () => { await nextTick(); await nextTick() }
    const show_column = async (query: FindKyouQuery) => { props.find_kyou_query = query; await flush() }
    /** キーワード欄に入力する。欄を離れたときに updated_query が出る */
    const type_keywords = async (keywords: string) => {
        keyword_view.use_words.value = true
        keyword_view.cloned_find_query.value.keywords = keywords
        view.emits_current_query()
        await flush()
    }
    const run_action = async (row_index: number, icon: string) => {
        combination.list_actions(combination.rows.value[row_index]).find(action => action.icon === icon)!.run()
        await flush()
    }
    const column = new FindKyouQuery()
    column.query_id = 'column'
    column.tags = null
    column.reps = null
    view.tag_query.value = { get_use_tag: () => false, get_tags: () => [], get_is_and_search: () => false, update_check: vi.fn() } as never
    view.rep_query.value = {
        get_use_rep: () => false, get_checked_reps: () => [], get_checked_devices: () => [], get_checked_rep_types: () => [],
        update_check_devices: vi.fn(), update_check_rep_types: vi.fn(), update_check_reps: vi.fn(),
    } as never
    await show_column(column)
    return { view, props, updated, combination, keyword_view, flush, show_column, type_keywords, run_action }
}

const keywords_of = (query: FindKyouQuery) => list_conditions(query).map(condition => condition.keywords)

describe('組み合わせた条件の編集', () => {
    test('条件を足して中身を変えると、選んでいる条件だけが変わる', async () => {
        const { view, updated, combination, show_column, type_keywords } = await create_view()
        await type_keywords('旅行')
        await show_column(updated.at(-1)!)
        combination.onAddCondition(combination.root_id.value)
        await show_column(updated.at(-1)!)
        expect(keywords_of(view.whole_query.value)).toEqual(['旅行', '旅行'])
        expect(combination.selected_number.value).toBe(2)

        await type_keywords('写真')
        const edited = updated.at(-1)!
        expect(edited.query_id, '列の ID は変えない').toBe('column')
        expect(edited).toMatchObject({ tags: null, reps: null, words: null })
        expect(keywords_of(edited)).toEqual(['旅行', '写真'])
        expect(edited.or).toHaveLength(2)
    })

    test('条件を切り替えても検索しない。同じ内容を同期しても検索しない', async () => {
        const { view, updated, combination, keyword_view, show_column, type_keywords, flush } = await create_view()
        await type_keywords('旅行')
        combination.onAddCondition(combination.root_id.value)
        await flush()
        await type_keywords('写真')
        await show_column(updated.at(-1)!)
        const sent = updated.length

        const [first, second] = list_conditions(view.whole_query.value)
        view.select_condition(first.query_id)
        await flush()
        expect(keyword_view.cloned_find_query.value.keywords, '各節には選んだ条件の中身が出る').toBe('旅行')
        view.emits_current_query()
        view.select_condition(second.query_id)
        await flush()
        view.emits_current_query()
        expect(updated).toHaveLength(sent)
        expect(view.generate_query('column')).toEqual(updated.at(-1))

        // 保存して読み戻した列でも同じ
        await show_column(FindKyouQuery.parse_find_kyou_query(JSON.parse(JSON.stringify(updated.at(-1)))))
        view.emits_current_query()
        expect(updated).toHaveLength(sent)
    })

    test('自動で検索しない設定で、列に渡っていない入力は、条件を切り替えても残る', async () => {
        const { view, combination, type_keywords, flush } = await create_view() // 列（props）は最後まで変わらない
        await type_keywords('旅行')
        combination.onAddCondition(combination.root_id.value)
        await flush()
        await type_keywords('写真')
        view.select_condition(list_conditions(view.whole_query.value)[0].query_id)
        await flush()
        expect(keywords_of(view.generate_query('column')), '検索ボタンで検索する条件').toEqual(['旅行', '写真'])
    })

    test('節の「クリア」は選んでいる条件だけ、全体の「クリア」は組み合わせごと消す', async () => {
        const { view, updated, combination, type_keywords, flush } = await create_view()
        await type_keywords('旅行')
        combination.onAddCondition(combination.root_id.value)
        await flush()
        view.emits_cleard_keyword_query()
        expect(keywords_of(updated.at(-1)!)).toEqual(['旅行', ''])
        await view.emits_default_query()
        expect(has_combination(updated.at(-1)!)).toBe(false)
        expect(updated.at(-1)!.query_id).toBe('column')
    })

    test('グループにまとめる・出す・消すの操作で、組み合わせが変わる', async () => {
        const { view, updated, combination, type_keywords, flush, run_action } = await create_view()
        await type_keywords('旅行')
        combination.onAddCondition(combination.root_id.value)
        await flush()
        await run_action(0, 'mdi-code-brackets')
        expect(combination.rows.value.map(row => row.kind)).toEqual(['group', 'condition', 'condition', 'add', 'condition'])
        combination.onChangedCombinator(combination.rows.value[0].id, 'or')
        await flush()
        expect(updated.at(-1)!.or![0].or).toHaveLength(2)
        await run_action(1, 'mdi-arrow-collapse-left')
        expect(combination.rows.value.map(row => row.kind), '1つになったグループは外れる').toEqual(['condition', 'condition', 'condition'])
        await run_action(0, 'mdi-delete')
        await run_action(0, 'mdi-delete')
        expect(combination.is_combined.value).toBe(false)
        expect(view.whole_query.value).toMatchObject({ query_id: 'column', keywords: '旅行' })
    })

    test('チェックを外すと選んでいる条件だけになり、もう一度入れると元の組み合わせに戻る', async () => {
        const { view, updated, combination, type_keywords, flush } = await create_view()
        await type_keywords('旅行')
        view.update_use_combination(true)
        await flush()
        expect(keywords_of(updated.at(-1)!), '今の条件とそのコピーで始める').toEqual(['旅行', '旅行'])
        await type_keywords('写真')

        view.update_use_combination(false)
        await flush()
        expect(combination.is_combined.value).toBe(false)
        expect(updated.at(-1)!).toMatchObject({ query_id: 'column', keywords: '写真', and: null, or: null })

        await type_keywords('家族')
        view.update_use_combination(true)
        await flush()
        expect(keywords_of(updated.at(-1)!), '外している間に変えた内容も入る').toEqual(['旅行', '家族'])
        expect(updated.at(-1)!.query_id).toBe('column')
        expect(combination.selected_number.value).toBe(2)
    })

    test('「クリア」を押した後は、チェックを入れても前の組み合わせに戻らない', async () => {
        const { view, updated, combination, type_keywords, flush } = await create_view()
        for (const clear of [() => view.clear_combination(), () => { view.update_use_combination(false); return view.emits_default_query() }]) {
            await type_keywords('旅行')
            view.update_use_combination(true)
            await flush()
            await type_keywords('写真')
            await clear()
            await flush()
            expect(combination.is_combined.value).toBe(false)
            await type_keywords('家族')
            view.update_use_combination(true)
            await flush()
            expect(keywords_of(updated.at(-1)!)).toEqual(['家族', '家族'])
            view.clear_combination()
            await flush()
        }
    })

    test('保存した組み合わせを呼び出せる', async () => {
        const { view, updated, show_column } = await create_view()
        const saved = new FindKyouQuery()
        saved.tags = null
        saved.reps = null
        saved.words = []
        saved.not_words = []
        saved.keywords = '旅行'
        let count = 0
        const combined = add_condition(saved, '', '', () => `saved-${++count}`).query
        const config = SavedFindQueryConfig.parse(JSON.parse(JSON.stringify({ saved_rykv_find_kyou_querys: [{ id: 'item', title: '旅行', find_kyou_query: combined }] })))
        await view.apply_saved_query(config.saved_rykv_find_kyou_querys[0])
        expect(updated.at(-1)!.query_id).toBe('column')
        expect(keywords_of(updated.at(-1)!)).toEqual(['旅行', '旅行'])
        await show_column(updated.at(-1)!)
        const sent = updated.length
        view.emits_current_query()
        expect(updated).toHaveLength(sent)
    })

    test('出力した HTML では、組み合わせた条件をそのまま使う（各節は隠す）', async () => {
        const application_config = new ApplicationConfig()
        application_config.for_export_kyou = true
        const { view, updated, show_column } = await create_view(application_config)
        expect(view.is_show_condition_sections.value).toBe(true)
        const condition = new FindKyouQuery()
        condition.query_id = 'column'
        condition.semantic_text = condition.keywords = '海'
        let count = 0
        const combined = add_condition(condition, 'column', 'column', () => `exported-${++count}`).query
        await show_column(combined)
        expect(view.is_show_condition_sections.value).toBe(false)
        expect(view.generate_query('column')).toEqual(combined)
        view.emits_current_query()
        expect(updated).toHaveLength(0)
    })
})

describe('条件の要約', () => {
    const default_query = Object.assign(new FindKyouQuery(), { tags: ['no tags', 'TagA'], reps: ['Kmemo_TestPC_20240101'] })
    const condition = (overrides: Partial<FindKyouQuery>) => Object.assign(default_query.clone(), overrides)

    test('選んだものだけを書く。デフォルトと同じタグと記録保管場所は書かない', () => {
        expect(describe_condition(default_query, default_query)).toBe('絞り込みなし')
        const text = describe_condition(condition({
            words: [], keywords: ' 旅行 ', tags: ['TagA'],
            calendar_start_time: new Date(2020, 0, 1), calendar_end_time: new Date(2020, 2, 31),
        }), default_query)
        expect(text).toBe('旅行 / タグ: TagA / 2020-01-01 - 2020-03-31')
        expect(describe_condition(condition({ keywords: '旅行' }), default_query), '使っていないキーワードは書かない').toBe('絞り込みなし')
    })

    test('共有の案内には、条件ごとの行と、どれかの条件でタグの無い記録が見えることを書く', () => {
        const query = Object.assign(new FindKyouQuery(), { tags: null, reps: null, or: [condition({ tags: ['TagA'] }), condition({ tags: ['no tags'] })] })
        const lines = build_share_scope_lines(query, 'rykv', false)
        expect(lines[1]).toBe('複数検索条件: Or')
        expect(lines[2]).toContain('条件1: ')
        expect(lines[2]).toContain('タグ: TagA')
        expect(lines[3]).toContain('条件2: ')
        expect(lines).toContain('タグの付いていない記録も含みます')
    })
})
