import { computed, nextTick, onUnmounted, ref, watch, type Ref } from 'vue'
import { i18n } from '@/i18n'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { MiCheckState } from '@/classes/api/find_query/mi-check-state'
import { GetSemanticClustersRequest } from '@/classes/api/req_res/get-semantic-clusters-request'
import type { GetSemanticClustersResponse, SemanticCluster, SemanticClustersStatus } from '@/classes/api/req_res/get-semantic-clusters-response'
import { is_abort_error } from '@/classes/abort-error'
import { apply_check_state_to_struct } from '@/classes/foldable-struct-check'
import { CheckState } from '@/pages/views/check-state'
import type FoldableStruct from '@/pages/views/foldable-struct.vue'
import type { SearchLogic } from '@/pages/views/search-logic-toggle-props'
import { FOLDABLE_STRUCT_ROOT_KEY, type FoldableStructModel } from '@/pages/views/foldable-struct-model'
import type { SemanticClusterQueryEmits } from '@/pages/views/semantic-cluster-query-emits'
import type { SemanticClusterQueryProps } from '@/pages/views/semantic-cluster-query-props'

/** どの概念にも入らない記録のまとまりの ID（サーバの UnassignedSemanticClusterID） */
const UNASSIGNED_CLUSTER_ID = 'unassigned'

/**
 * 木そのものを引くときの検索条件。期間やタグのチェックで木の形が変わらないように、絞り込みは全部外す。
 * 隠すタグだけは残す（残さないと、隠した記録だけの概念の名前が見えてしまう）。利用者がそのタグを選んでいるあいだは外す。
 * mi では、タスクのある概念だけの木にする。
 */
function to_tree_query(query: FindKyouQuery): FindKyouQuery {
    const tree_query = new FindKyouQuery()
    tree_query.tags = null
    tree_query.reps = null
    tree_query.hide_tags = query.hide_tags.filter(tag => !query.tags?.includes(tag))
    tree_query.for_mi = query.for_mi
    tree_query.mi_check_state = MiCheckState.all
    return tree_query
}

/** 件数を引くときの検索条件。概念・並び順・件数の指定だけを外し、ほかは列の条件をそのまま使う */
function to_count_query(query: FindKyouQuery): FindKyouQuery {
    const count_query = query.clone()
    count_query.parse_words_and_not_words()
    count_query.update_cache = false
    count_query.semantic_cluster_ids = null
    count_query.semantic_clusters_and = false
    count_query.semantic_top_k = null
    count_query.semantic_max_per_text = null
    count_query.sort_type = KyouSortType.related_time_desc
    return count_query
}

function new_root(children: Array<FoldableStructModel> = []): FoldableStructModel {
    return {
        name: '', id: null, key: FOLDABLE_STRUCT_ROOT_KEY, children,
        is_checked: false, indeterminate: false, is_dir: true,
    }
}

/** 概念を、タグの木と同じ形のノードにする。中に概念のあるものは入れ物、無いものは葉 */
function to_struct(cluster: SemanticCluster, name: string): FoldableStructModel {
    const children = (cluster.children ?? []).map(child => to_struct(child, child.name))
    return {
        name, label: name !== '' ? name : i18n.global.t('SEMANTIC_CLUSTER_NO_NAME_TITLE'),
        id: cluster.id, key: cluster.id, children: children.length !== 0 ? children : null,
        is_checked: false, indeterminate: false, is_dir: children.length !== 0,
    }
}

function for_each_node(struct: FoldableStructModel, visit: (node: FoldableStructModel) => void): void {
    visit(struct)
    struct.children?.forEach(child => for_each_node(child, visit))
}

/** チェックの入った概念の ID。中が全部チェックされた概念は、その概念の ID 1つにまとめる */
function checked_cluster_ids(struct: FoldableStructModel): { is_all: boolean, ids: Array<string> } {
    if (!struct.children) {
        return { is_all: struct.is_checked, ids: struct.is_checked ? [struct.key] : [] }
    }
    const of_children = struct.children.map(checked_cluster_ids)
    if (struct.key !== FOLDABLE_STRUCT_ROOT_KEY && of_children.every(child => child.is_all)) {
        return { is_all: true, ids: [struct.key] }
    }
    return { is_all: false, ids: of_children.flatMap(child => child.ids) }
}

export function useSemanticClusterQuery(options: {
    props: SemanticClusterQueryProps,
    emits: SemanticClusterQueryEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const foldable_struct = ref<InstanceType<typeof FoldableStruct> | null>(null)

    // ── State refs ──
    // 見出しのチェック。付けるだけでは絞らない（概念を選んで初めて絞る）ので、条件とは別に持つ
    const use_clusters: Ref<boolean> = ref(false)
    const is_and_search: Ref<boolean> = ref(false)
    // 選んでいる概念。木のチェックはここから作る（木を読み込む前や、無くなった概念の ID も失わないため）
    const selected_cluster_ids: Ref<Array<string>> = ref([])
    const cluster_struct: Ref<FoldableStructModel> = ref(new_root())
    const status: Ref<SemanticClustersStatus | null> = ref(null)
    const is_loading: Ref<boolean> = ref(false)

    let query_id = ''
    let generation = ''
    // いま出している（引いている）木と件数の条件。同じ条件で引き直さないために持つ
    let loaded_tree_key = ''
    let loaded_count_key = ''
    let counts: Map<string, number> | null = null
    let abort_controllers: Array<AbortController> = []
    let is_tree_in_flight = false

    // ── Computed ──
    // HTML 出力（サーバが無い）と、モデルか概念の分類が無い環境では、見出しごと出さない
    const is_show = computed(() => props.application_config.is_semantic_cluster_available && !props.application_config.for_export_kyou
        && (status.value === null || status.value === 'ok' || status.value === 'no_cluster_member'))

    // ── Watchers ──
    watch(() => props.find_kyou_query, () => {
        if (props.find_kyou_query) {
            sync_from(props.find_kyou_query)
        }
    }, { immediate: true })
    watch(use_clusters, () => reload())
    onUnmounted(() => abort_all())

    // ── Business logic ──
    /** 列の条件を受け取る */
    function sync_from(query: FindKyouQuery): void {
        const is_another_column = query.query_id !== query_id
        query_id = query.query_id
        is_and_search.value = query.semantic_clusters_and
        if (query.semantic_cluster_ids !== null) {
            use_clusters.value = true
            selected_cluster_ids.value = query.semantic_cluster_ids.concat()
        } else if (is_another_column) {
            use_clusters.value = false
            selected_cluster_ids.value = []
        } else if (use_clusters.value) {
            // 同じ列で見出しだけを外したときは、選んだものを残す。付け直したらまたそれで絞る
            selected_cluster_ids.value = []
        }
        apply_selection_to_struct()
        void reload()
    }

    /** 選んでいる概念の ID。選んでいなければ null（絞らない） */
    function get_semantic_cluster_ids(): Array<string> | null {
        return use_clusters.value && selected_cluster_ids.value.length !== 0 ? selected_cluster_ids.value.concat() : null
    }

    function get_is_and_search(): boolean {
        return is_and_search.value
    }

    /** 見出しのチェックも選んだものも外して、はじめの状態に戻す。見出しのチェックは条件に入っていないので、条件を戻すだけでは外れない */
    function turn_off(): void {
        use_clusters.value = false
        is_and_search.value = false
        selected_cluster_ids.value = []
        apply_selection_to_struct()
    }

    function abort_all(): void {
        abort_controllers.forEach(controller => controller.abort())
        abort_controllers = []
        if (is_tree_in_flight) {
            // 引いている途中の木は届かないので、次に引き直す
            is_tree_in_flight = false
            loaded_tree_key = ''
        }
    }

    /**
     * 木と件数のうち、条件の変わったものだけを引き直す。
     * 同時に引くと、サーバで CPU を取り合って両方とも遅くなる。先に木を引いて見せてから、件数を入れる
     */
    async function reload(): Promise<void> {
        if (!use_clusters.value || !is_show.value || !props.find_kyou_query) {
            abort_all()
            is_loading.value = false
            loaded_count_key = ''
            return
        }
        const tree_query = to_tree_query(props.find_kyou_query)
        const count_query = to_count_query(props.find_kyou_query)
        const tree_key = JSON.stringify(tree_query)
        const count_key = JSON.stringify(count_query)
        if (tree_key === loaded_tree_key && count_key === loaded_count_key) {
            return
        }
        abort_all()
        const is_tree_changed = tree_key !== loaded_tree_key
        is_tree_in_flight = is_tree_changed
        loaded_tree_key = tree_key
        loaded_count_key = count_key
        is_loading.value = true
        const controllers: Array<AbortController> = []
        const request = (query: FindKyouQuery): Promise<GetSemanticClustersResponse> => {
            const req = new GetSemanticClustersRequest()
            req.query = query
            controllers.push(req.abort_controller)
            return props.gkill_api.get_semantic_clusters(req)
        }
        abort_controllers = controllers
        /** 応答を使ってよいか。別の条件で引き直していたら使わない。エラーなら伝えて、次に引き直せるようにする */
        const is_usable = (res: GetSemanticClustersResponse): boolean => {
            if (abort_controllers !== controllers) {
                return false
            }
            if (res.errors && res.errors.length !== 0) {
                loaded_tree_key = ''
                loaded_count_key = ''
                emits('received_errors', res.errors)
                return false
            }
            return true
        }
        let is_rebuilt = false
        try {
            if (is_tree_changed) {
                const tree = await request(tree_query)
                if (!is_usable(tree)) {
                    return
                }
                is_tree_in_flight = false
                apply_tree(tree)
                if (!is_show.value) {
                    return
                }
            }
            const count = await request(count_query)
            if (!is_usable(count)) {
                return
            }
            // 開いているあいだに分類が作り直されていたら、木も引き直す
            is_rebuilt = (count.generation ?? '') !== generation
            counts = new Map()
            for (const cluster of count.unassigned ? count.clusters.concat(count.unassigned) : count.clusters) {
                collect_counts(cluster, counts)
            }
            apply_counts()
        } catch (error) {
            // 中断したのが自分（別の条件で引き直した）でなければ、次に引き直せるようにする
            if (abort_controllers === controllers) {
                loaded_tree_key = ''
                loaded_count_key = ''
            }
            if (!is_abort_error(error)) {
                throw error
            }
        } finally {
            if (abort_controllers === controllers) {
                is_loading.value = false
            }
        }
        if (is_rebuilt) {
            loaded_tree_key = ''
            await reload()
        }
    }

    function collect_counts(cluster: SemanticCluster, into: Map<string, number>): void {
        into.set(cluster.id, cluster.record_count)
        cluster.children?.forEach(child => collect_counts(child, into))
    }

    function apply_tree(tree: GetSemanticClustersResponse): void {
        status.value = tree.status
        generation = tree.generation ?? ''
        const nodes = tree.clusters.map(cluster => to_struct(cluster, cluster.name))
        // 合う概念が1つも無いときも、ここだけは出す
        nodes.push(to_struct({ id: UNASSIGNED_CLUSTER_ID, name: '', record_count: 0 }, i18n.global.t('SEMANTIC_CLUSTER_UNASSIGNED_TITLE')))
        counts = null
        cluster_struct.value = new_root(nodes)
        apply_selection_to_struct()
    }

    /** 件数だけを書き換える。条件に合う記録の無い概念も、0件として木に残す */
    function apply_counts(): void {
        for_each_node(cluster_struct.value, node => {
            if (node.key !== FOLDABLE_STRUCT_ROOT_KEY) {
                node.record_count = counts?.get(node.key) ?? 0
            }
        })
    }

    /** 選んでいる概念を、木のチェックに移す。選んだものが入れ物なら、中の概念の全部にチェックを付ける */
    function apply_selection_to_struct(): void {
        const selected = new Set(selected_cluster_ids.value)
        const keys: Array<string> = []
        const walk = (node: FoldableStructModel, is_parent_selected: boolean): void => {
            const is_selected = is_parent_selected || selected.has(node.key)
            if (is_selected) {
                keys.push(node.key)
            }
            node.children?.forEach(child => walk(child, is_selected))
        }
        walk(cluster_struct.value, false)
        apply_check_state_to_struct(cluster_struct.value, keys, CheckState.checked, true)
        void nextTick(() => foldable_struct.value?.update_check())
    }

    /** 利用者がチェックを変えた。無くなった概念は、ここで選択から外れる */
    function update_check(items: Array<string>, check_state: CheckState, pre_uncheck_all: boolean): void {
        apply_check_state_to_struct(cluster_struct.value, items, check_state, pre_uncheck_all)
        selected_cluster_ids.value = checked_cluster_ids(cluster_struct.value).ids
        foldable_struct.value?.update_check()
        emits('request_update_semantic_clusters')
    }

    // ── Template event handlers ──
    function onChangedUseClusters(): void {
        // 親は条件を組み立て直して、変わっていれば検索する
        emits('request_update_semantic_clusters')
    }

    function onChangedSearchLogic(logic: SearchLogic): void {
        is_and_search.value = logic === 'and'
        emits('request_update_semantic_clusters')
    }

    function onClickedClear(): void {
        turn_off()
        emits('request_clear_semantic_cluster_query')
    }

    /** 名前のクリック。それだけを選ぶ */
    function onClickedItems(_e: MouseEvent, items: Array<string>, check_state: CheckState): void {
        update_check(items, check_state, true)
    }

    function onRequestedUpdateCheckState(items: Array<string>, check_state: CheckState): void {
        update_check(items, check_state, false)
    }

    // ── Return ──
    return {
        // Template refs
        foldable_struct,

        // State
        use_clusters,
        is_and_search,
        cluster_struct,
        is_loading,

        // Computed
        is_show,

        // Business logic
        get_semantic_cluster_ids,
        get_is_and_search,
        turn_off,
        reload,

        // Template event handlers
        onChangedUseClusters,
        onChangedSearchLogic,
        onClickedClear,
        onClickedItems,
        onRequestedUpdateCheckState,
    }
}
