/**
 * 「概念」の木。木と件数を引く条件・チェックから条件への変換・出さない環境を見る。
 */
import { nextTick, reactive } from 'vue'
import { describe, expect, it, vi } from 'vitest'

import '@/classes/api/gkill-api'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import type { GetSemanticClustersRequest } from '@/classes/api/req_res/get-semantic-clusters-request'
import { GetSemanticClustersResponse, type SemanticCluster } from '@/classes/api/req_res/get-semantic-clusters-response'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { replace_unusable_semantic_text } from '@/classes/semantic-text-fallback'
import { useSemanticClusterQuery } from '@/classes/use-semantic-cluster-query'
import { CheckState } from '@/pages/views/check-state'
import type { FoldableStructModel } from '@/pages/views/foldable-struct-model'

const HEALTH = 'c00000000001'
const SLEEP = 'c00000000002'
const BODY = 'c00000000003'
const TRAVEL = 'c00000000004'

async function flush_promises(): Promise<void> {
    for (let i = 0; i < 10; i++) {
        await nextTick()
    }
}

function make_cluster(id: string, name: string, record_count: number, children?: Array<SemanticCluster>): SemanticCluster {
    return { id, name, record_count, children }
}

/** 健康（睡眠・体調）と、旅行。どこにも入らない記録が1件 */
function make_tree(): Array<SemanticCluster> {
    return [
        make_cluster(HEALTH, '健康', 5, [make_cluster(SLEEP, '睡眠', 3), make_cluster(BODY, '', 2)]),
        make_cluster(TRAVEL, '旅行', 4),
    ]
}

function make_response(overrides: Partial<GetSemanticClustersResponse> = {}): GetSemanticClustersResponse {
    return Object.assign(new GetSemanticClustersResponse(), {
        generation: '1a', clusters: make_tree(), unassigned: make_cluster('unassigned', '', 1), ...overrides,
    })
}

function make_query(query_id = 'q1'): FindKyouQuery {
    const query = new FindKyouQuery()
    query.query_id = query_id
    return query
}

function create_view(initial = make_query(), respond: (req: GetSemanticClustersRequest) => GetSemanticClustersResponse = () => make_response()) {
    const application_config = new ApplicationConfig()
    application_config.is_semantic_search_available = true
    application_config.is_semantic_cluster_available = true
    const get_semantic_clusters = vi.fn(async (req: GetSemanticClustersRequest) => respond(req))
    const props = reactive({ find_kyou_query: initial, application_config, gkill_api: { get_semantic_clusters }, inited: true })
    const emits = vi.fn()
    const view = useSemanticClusterQuery({ props: props as never, emits: emits as never })
    return { props, view, emits, get_semantic_clusters }
}

/** 木を「名前:件数[チェック]」の並びにする */
function outline(struct: FoldableStructModel, depth = 0): Array<string> {
    return (struct.children ?? []).flatMap(node => [
        `${'  '.repeat(depth)}${node.label}:${node.record_count}${node.is_checked ? '[x]' : ''}`,
        ...outline(node, depth + 1),
    ])
}

describe('useSemanticClusterQuery', () => {
    it('見出しにチェックを付けるまで引かない。付けただけでは絞り込まない', async () => {
        const { view, get_semantic_clusters } = create_view()
        await flush_promises()
        expect(get_semantic_clusters).not.toHaveBeenCalled()

        view.use_clusters.value = true
        await flush_promises()
        expect(outline(view.cluster_struct.value)).toEqual(['健康:5', '  睡眠:3', '  名前の無い概念:2', '旅行:4', '分類されていない記録:1'])
        expect(view.get_semantic_cluster_ids(), '選んでいないのに0件の指定になっている').toBeNull()
    })

    it('木を先に出してから、件数を入れる', async () => {
        const { view, get_semantic_clusters } = create_view()
        let answer_count: () => void = () => { }
        get_semantic_clusters.mockImplementationOnce(async () => make_response())
            .mockImplementationOnce(() => new Promise(resolve => { answer_count = () => resolve(make_response()) }))
        view.use_clusters.value = true
        await flush_promises()
        expect(outline(view.cluster_struct.value)[0], '件数を待って木を出している').toBe('健康:undefined')
        expect(view.is_loading.value).toBe(true)

        answer_count()
        await flush_promises()
        expect(outline(view.cluster_struct.value)[0]).toBe('健康:5')
        expect(view.is_loading.value).toBe(false)
    })

    it('And / Or は列の条件から受け取り、切り替えても木と件数は引き直さない', async () => {
        const query = make_query()
        query.semantic_cluster_ids = [SLEEP, TRAVEL]
        query.semantic_clusters_and = true
        const { props, view, emits, get_semantic_clusters } = create_view(query)
        await flush_promises()
        expect(view.get_is_and_search()).toBe(true)
        const requested = get_semantic_clusters.mock.calls.map(call => call[0].query)
        expect(requested.map(q => q.semantic_clusters_and), '件数を引く条件に概念の指定が残っている').toEqual([false, false])

        view.onChangedSearchLogic('or')
        expect(view.get_is_and_search()).toBe(false)
        expect(emits).toHaveBeenCalledWith('request_update_semantic_clusters')
        const updated = query.clone()
        updated.semantic_clusters_and = false
        props.find_kyou_query = updated
        await flush_promises()
        expect(get_semantic_clusters).toHaveBeenCalledTimes(2)

        props.find_kyou_query = make_query('q2')
        await flush_promises()
        expect(view.get_is_and_search(), '別の列に And が残っている').toBe(false)
    })

    it('木は隠すタグだけを残した条件で引き、件数は列の条件で引く', async () => {
        const query = make_query()
        query.keywords = '海 -雨'
        query.words = []
        query.not_words = []
        query.tags = ['TagA']
        query.hide_tags = ['TagB', 'TagA']
        query.semantic_cluster_ids = [SLEEP]
        query.sort_type = KyouSortType.cluster_center_near
        const { get_semantic_clusters } = create_view(query)
        await flush_promises()
        expect(get_semantic_clusters).toHaveBeenCalledTimes(2)
        expect(get_semantic_clusters.mock.calls[0][0].query).toMatchObject({
            words: null, tags: null, reps: null, hide_tags: ['TagB'], semantic_cluster_ids: null, sort_type: KyouSortType.related_time_desc,
        })
        expect(get_semantic_clusters.mock.calls[1][0].query).toMatchObject({
            words: ['海'], not_words: ['雨'], tags: ['TagA'], hide_tags: ['TagB', 'TagA'], semantic_cluster_ids: null,
            sort_type: KyouSortType.related_time_desc,
        })
    })

    it('列の条件を変えても木は同じままで、件数だけが変わる。合う記録の無い概念も0件で残る', async () => {
        const { props, view, get_semantic_clusters } = create_view(make_query(), req => req.query.tags
            ? make_response({ clusters: [make_cluster(TRAVEL, '帰省', 2)], unassigned: undefined })
            : make_response())
        view.use_clusters.value = true
        await flush_promises()
        get_semantic_clusters.mockClear()

        const other = make_query()
        other.tags = ['TagA']
        props.find_kyou_query = other
        await flush_promises()
        expect(get_semantic_clusters, '木まで引き直している').toHaveBeenCalledTimes(1)
        expect(outline(view.cluster_struct.value)).toEqual(['健康:0', '  睡眠:0', '  名前の無い概念:0', '旅行:2', '分類されていない記録:0'])
    })

    it('中が全部チェックされたら親の ID 1つにまとめる。選んだだけでは引き直さない', async () => {
        const { props, view, emits, get_semantic_clusters } = create_view()
        view.use_clusters.value = true
        await flush_promises()
        get_semantic_clusters.mockClear()

        view.onRequestedUpdateCheckState([SLEEP], CheckState.checked)
        expect(view.get_semantic_cluster_ids()).toEqual([SLEEP])
        expect(emits).toHaveBeenCalledWith('request_update_semantic_clusters')
        expect(outline(view.cluster_struct.value).slice(0, 2)).toEqual(['健康:5', '  睡眠:3[x]'])

        view.onRequestedUpdateCheckState([BODY, TRAVEL], CheckState.checked)
        expect(view.get_semantic_cluster_ids()).toEqual([HEALTH, TRAVEL])

        // 名前を押すと、それだけになる
        view.onClickedItems({} as MouseEvent, [TRAVEL], CheckState.checked)
        expect(view.get_semantic_cluster_ids()).toEqual([TRAVEL])

        const selected = make_query()
        selected.semantic_cluster_ids = [TRAVEL]
        props.find_kyou_query = selected
        await flush_promises()
        expect(view.get_semantic_cluster_ids()).toEqual([TRAVEL])
        expect(get_semantic_clusters).not.toHaveBeenCalled()
    })

    it('親の ID の条件は、中の概念の全部のチェックとして見せる', async () => {
        const query = make_query()
        query.semantic_cluster_ids = [HEALTH]
        const { view } = create_view(query)
        await flush_promises()
        expect(outline(view.cluster_struct.value).slice(0, 4)).toEqual(['健康:5[x]', '  睡眠:3[x]', '  名前の無い概念:2[x]', '旅行:4'])
        view.onRequestedUpdateCheckState([SLEEP], CheckState.unchecked)
        expect(view.get_semantic_cluster_ids()).toEqual([BODY])
    })

    it('別の列へ移ると、その列の指定になる', async () => {
        const { props, view } = create_view()
        view.use_clusters.value = true
        await flush_promises()
        props.find_kyou_query = make_query('q2')
        await flush_promises()
        expect(view.use_clusters.value).toBe(false)

        const other = make_query('q3')
        other.semantic_cluster_ids = [TRAVEL]
        props.find_kyou_query = other
        await flush_promises()
        expect(view.use_clusters.value).toBe(true)
        expect(view.get_semantic_cluster_ids()).toEqual([TRAVEL])
    })

    it('見出しを外すと絞り込みをやめ、付け直すと前に選んだものに戻る。クリアは見出しも外して、はじめの状態に戻す', async () => {
        const query = make_query()
        query.semantic_cluster_ids = [TRAVEL]
        const { props, view, emits } = create_view(query)
        await flush_promises()
        view.use_clusters.value = false
        view.onChangedUseClusters()
        expect(view.get_semantic_cluster_ids()).toBeNull()
        props.find_kyou_query = make_query()
        await flush_promises()
        view.use_clusters.value = true
        await flush_promises()
        expect(view.get_semantic_cluster_ids()).toEqual([TRAVEL])

        view.onChangedSearchLogic('and')
        view.onClickedClear()
        expect(view.get_semantic_cluster_ids()).toBeNull()
        expect(view.use_clusters.value, 'クリアしても見出しのチェックが残った').toBe(false)
        expect(view.get_is_and_search()).toBe(false)
        expect(outline(view.cluster_struct.value).some(line => line.includes('['))).toBe(false)
        expect(emits).toHaveBeenCalledWith('request_clear_semantic_cluster_query')
    })

    it('選んだ概念が無くなっていても条件は勝手に変えず、選び直すと古いものが外れる', async () => {
        const query = make_query()
        query.semantic_cluster_ids = ['c0000000000f', TRAVEL]
        const { view } = create_view(query)
        await flush_promises()
        expect(view.get_semantic_cluster_ids(), '利用者が触る前に条件を変えている').toEqual(['c0000000000f', TRAVEL])

        view.onRequestedUpdateCheckState([SLEEP], CheckState.checked)
        expect(view.get_semantic_cluster_ids()).toEqual([SLEEP, TRAVEL])
    })

    it('開いているあいだに分類が作り直されたら、木も引き直す', async () => {
        let generation = '1a'
        const { props, view, get_semantic_clusters } = create_view(make_query(), () => make_response({ generation }))
        view.use_clusters.value = true
        await flush_promises()
        get_semantic_clusters.mockClear()
        generation = '2b'
        const other = make_query()
        other.tags = ['TagA']
        props.find_kyou_query = other
        await flush_promises()
        expect(get_semantic_clusters).toHaveBeenCalledTimes(3)
        expect(get_semantic_clusters.mock.calls.map(([req]) => req.query.tags)).toEqual([['TagA'], null, ['TagA']])
    })

    it('木を引いている途中で条件が変わっても、木が届く', async () => {
        const { props, view } = create_view()
        view.use_clusters.value = true
        await nextTick()
        const other = make_query()
        other.tags = ['TagA']
        props.find_kyou_query = other
        await flush_promises()
        expect(outline(view.cluster_struct.value)).toHaveLength(5)
        expect(view.is_loading.value).toBe(false)
    })

    it('合う概念が1つも無ければ、分類されていない記録だけを出す', async () => {
        const { view } = create_view(make_query(), () => make_response({ status: 'no_cluster_member', clusters: [], unassigned: undefined }))
        view.use_clusters.value = true
        await flush_promises()
        expect(view.is_show.value).toBe(true)
        expect(outline(view.cluster_struct.value)).toEqual(['分類されていない記録:0'])
    })

    it('モデルか分類が無くなっていたら、見出しごと出さない', async () => {
        for (const status of ['disabled', 'model_unavailable', 'clusters_not_built'] as const) {
            const { view } = create_view(make_query(), () => make_response({ status, clusters: [], unassigned: undefined }))
            expect(view.is_show.value).toBe(true)
            view.use_clusters.value = true
            await flush_promises()
            expect(view.is_show.value, status).toBe(false)
        }
    })

    it('HTML 出力と分類の無い環境では出さず、サーバにも聞かない。出力した列の指定は残す', async () => {
        const query = make_query()
        query.semantic_cluster_ids = [TRAVEL]
        const { props, view, get_semantic_clusters } = create_view()
        props.application_config.is_semantic_cluster_available = false
        expect(view.is_show.value, '分類が無いのに見出しが出ている').toBe(false)
        props.application_config.is_semantic_cluster_available = true
        props.application_config.for_export_kyou = true
        props.find_kyou_query = query
        await flush_promises()
        expect(view.is_show.value).toBe(false)
        expect(get_semantic_clusters).not.toHaveBeenCalled()
        expect(view.get_semantic_cluster_ids()).toEqual([TRAVEL])
    })
})

describe('replace_unusable_semantic_text: 概念', () => {
    it('使えない条件だけを外す', () => {
        const config = new ApplicationConfig()
        const query = make_query()
        query.semantic_cluster_ids = [TRAVEL]
        query.sort_type = KyouSortType.cluster_center_near
        replace_unusable_semantic_text(query, config)
        expect(query).toMatchObject({ semantic_cluster_ids: null, words: null, sort_type: KyouSortType.related_time_desc })

        // 「意味」は使えて、概念の分類だけが無い
        config.is_semantic_search_available = true
        const both = make_query()
        both.semantic_text = '海'
        both.semantic_cluster_ids = [TRAVEL]
        replace_unusable_semantic_text(both, config)
        expect(both).toMatchObject({ semantic_text: '海', semantic_cluster_ids: null })

        config.is_semantic_cluster_available = true
        both.semantic_cluster_ids = [TRAVEL]
        replace_unusable_semantic_text(both, config)
        expect(both.semantic_cluster_ids).toEqual([TRAVEL])
    })
})
