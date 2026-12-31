import { i18n } from '@/i18n'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { computed, nextTick, ref, watch, type Ref } from 'vue'
import DnoteItem from '@/classes/dnote/dnote-item'
import { parse_dnote_list_sort_order, parse_dnote_list_sort_target } from '@/classes/dnote/dnote-list-sort'
import DnoteListQuery from '@/pages/views/dnote-list-query'
import DnoteTrendGraphQuery from '@/pages/views/dnote-trend-graph-query'
import {
    parse_dnote_correlation_graph,
    serialize_dnote_correlation_graph,
    type DnoteCorrelationGraphQuery,
} from '@/classes/dnote/dnote-correlation'
import type { DnoteEmits } from '@/pages/views/dnote-emits'
import type { DnoteViewProps } from '@/pages/views/dnote-view-props'
import register_dictionary, { build_dnote_aggregate_target_from_json, build_dnote_key_getter_from_json, build_dnote_predicate_from_json } from '@/classes/dnote/serialize/register-dictionary'
import moment from 'moment'
import { save_as } from '@/classes/save-as'
import type { Kyou } from '@/classes/datas/kyou'
import { build_kyou_dialog_relay } from '@/classes/kyou-view-relay'
import { GkillMessage } from '@/classes/api/gkill-message'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { to_export_kyou_dto } from '@/classes/dto/export_dto'
import { prune_empty } from '@/classes/dto/export_prune'
import type { ComponentRef } from '@/classes/component-ref'
import { build_error_message_relay } from '@/classes/kyou-view-relay'
import { push_errors } from '@/classes/use-gkill-message-feed'

// 記録の関連データを同時に読む件数。1件ずつ待つと件数×RTTかかる(1,000件 × RTT20ms で約20秒)ので
// 並列で読むが、サーバのgoroutineプールを埋め尽くさない程度に抑える
const LOAD_CONCURRENCY = 8

export interface DnoteDefinition {
    name: string
    items: Array<Array<DnoteItem>>
    lists: Array<DnoteListQuery>
    trends: Array<DnoteTrendGraphQuery>
    correlations: Array<DnoteCorrelationGraphQuery>
}

export function useDnoteView(options: {
    props: DnoteViewProps,
    emits: DnoteEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const add_dnote_list_dialog = ref<ComponentRef | null>(null)
    const add_dnote_item_dialog = ref<ComponentRef | null>(null)
    const add_dnote_trend_graph_dialog = ref<ComponentRef | null>(null)
    const add_dnote_correlation_graph_dialog = ref<ComponentRef | null>(null)

    // ── View refs (Map-based, for dynamic :ref bindings) ──
    const item_view_refs = new Map<number, ComponentRef>()
    const list_view_refs = new Map<number, ComponentRef>()
    const trend_view_refs = new Map<number, ComponentRef>()
    const correlation_view_refs = new Map<number, ComponentRef>()

    function set_item_table_ref(i: number, el: ComponentRef | null): void {
        if (el) item_view_refs.set(i, el)
        else item_view_refs.delete(i)
    }
    function set_list_table_ref(i: number, el: ComponentRef | null): void {
        if (el) list_view_refs.set(i, el)
        else list_view_refs.delete(i)
    }
    function set_trend_table_ref(i: number, el: ComponentRef | null): void {
        if (el) trend_view_refs.set(i, el)
        else trend_view_refs.delete(i)
    }
    function set_correlation_table_ref(i: number, el: ComponentRef | null): void {
        if (el) correlation_view_refs.set(i, el)
        else correlation_view_refs.delete(i)
    }

    // ── State refs ──
    const dnote_definitions: Ref<Array<DnoteDefinition>> = ref([])
    const current_definition_index = ref(0)
    const abort_controller = ref(new AbortController())
    // 編集画面（editable）は集計しないので、読み込み中の幕を最初から出さない
    const is_loading = ref(!props.editable)
    const is_fetching_from_api = ref(false)
    const is_exporting = ref(false)

    const target_kyous_count = ref(0)
    const getted_kyous_count = ref(0)
    const estimate_aggregate_task = ref(0)
    const finished_aggregate_task = ref(0)

    const first_kyou_date_str = ref("")
    const last_kyou_date_str = ref("")

    const loaded_kyous: Ref<Array<Kyou> | null> = ref(null)
    const last_reload_query: Ref<FindKyouQuery> = ref(new FindKyouQuery())

    // ── Computed ──
    const start_date_str: Ref<string> = computed(() => props.query.calendar_start_time !== null ? moment(props.query.calendar_start_time).format("YYYY-MM-DD") : first_kyou_date_str.value)
    const end_date_str: Ref<string> = computed(() => props.query.calendar_end_time !== null ? moment(props.query.calendar_end_time).format("YYYY-MM-DD") : last_kyou_date_str.value)

    const dnote_item_table_view_data = computed({
        get: () => {
            if (dnote_definitions.value.length === 0) return [[]] as Array<Array<DnoteItem>>
            const idx = current_definition_index.value
            const safe_idx = (idx >= 0 && idx < dnote_definitions.value.length) ? idx : 0
            return dnote_definitions.value[safe_idx].items
        },
        set: (val: Array<Array<DnoteItem>>) => {
            if (dnote_definitions.value.length === 0) return
            const idx = current_definition_index.value
            if (idx >= 0 && idx < dnote_definitions.value.length) {
                dnote_definitions.value[idx].items = val
            }
        }
    })

    const dnote_list_item_table_view_data = computed({
        get: () => {
            if (dnote_definitions.value.length === 0) return [] as Array<DnoteListQuery>
            const idx = current_definition_index.value
            const safe_idx = (idx >= 0 && idx < dnote_definitions.value.length) ? idx : 0
            return dnote_definitions.value[safe_idx].lists
        },
        set: (val: Array<DnoteListQuery>) => {
            if (dnote_definitions.value.length === 0) return
            const idx = current_definition_index.value
            if (idx >= 0 && idx < dnote_definitions.value.length) {
                dnote_definitions.value[idx].lists = val
            }
        }
    })

    const dnote_trend_graph_view_data = computed({
        get: () => {
            if (dnote_definitions.value.length === 0) return [] as Array<DnoteTrendGraphQuery>
            const idx = current_definition_index.value
            const safe_idx = (idx >= 0 && idx < dnote_definitions.value.length) ? idx : 0
            return dnote_definitions.value[safe_idx].trends
        },
        set: (val: Array<DnoteTrendGraphQuery>) => {
            if (dnote_definitions.value.length === 0) return
            const idx = current_definition_index.value
            if (idx >= 0 && idx < dnote_definitions.value.length) {
                dnote_definitions.value[idx].trends = val
            }
        }
    })

    const dnote_correlation_graph_view_data = computed({
        get: () => {
            if (dnote_definitions.value.length === 0) return [] as Array<DnoteCorrelationGraphQuery>
            const index = current_definition_index.value
            const safe_index = index >= 0 && index < dnote_definitions.value.length ? index : 0
            return dnote_definitions.value[safe_index].correlations
        },
        set: (value: Array<DnoteCorrelationGraphQuery>) => {
            if (dnote_definitions.value.length === 0) return
            const index = current_definition_index.value
            if (index >= 0 && index < dnote_definitions.value.length) dnote_definitions.value[index].correlations = value
        },
    })

    // ── Watchers ──
    watch(() => props.application_config, () => {
        load_from_application_config()
    })

    nextTick(() => {
        load_from_application_config()
    })

    watch(current_definition_index, async (new_idx, old_idx) => {
        if (new_idx === old_idx) return
        if (!props.editable && loaded_kyous.value && loaded_kyous.value.length > 0) {
            await re_aggregate_current_definition()
        }
    })

    // ── Internal helpers ──
    async function reset_view(): Promise<void> {
        return nextTick(async () => {
            for (const ref of item_view_refs.values()) {
                await ref.reset()
            }
            for (const ref of list_view_refs.values()) {
                await ref.reset()
            }
            for (const ref of trend_view_refs.values()) {
                await ref.reset()
            }
            for (const ref of correlation_view_refs.values()) {
                await ref.reset()
            }
        })
    }

    async function load_aggregated_value(ac: AbortController, kyous: Array<Kyou>, query: FindKyouQuery, kyou_is_loaded: boolean) {
        return item_view_refs.get(current_definition_index.value)?.load_aggregated_value(ac, kyous, query, kyou_is_loaded)
    }

    async function load_aggregate_grouping_list(ac: AbortController, kyous: Array<Kyou>, find_kyou_query: FindKyouQuery, kyou_is_loaded: boolean): Promise<void> {
        return await list_view_refs.get(current_definition_index.value)?.load_aggregate_grouping_list(ac, kyous, find_kyou_query, kyou_is_loaded)
    }

    async function load_trend_graphs(ac: AbortController, kyous: Array<Kyou>, find_kyou_query: FindKyouQuery, kyou_is_loaded: boolean): Promise<void> {
        return await trend_view_refs.get(current_definition_index.value)?.load_trend_graph(ac, kyous, find_kyou_query, kyou_is_loaded)
    }

    async function load_correlation_graphs(ac: AbortController, kyous: Array<Kyou>, find_kyou_query: FindKyouQuery, kyou_is_loaded: boolean): Promise<void> {
        return await correlation_view_refs.get(current_definition_index.value)?.load_correlation(ac, kyous, find_kyou_query, kyou_is_loaded)
    }

    function parse_single_definition_json(def_json: Record<string, unknown>): DnoteDefinition {
        register_dictionary()
        const name = (def_json.name as string) || i18n.global.t('DNOTE_DEFINITION_DEFAULT_NAME')
        const items: Array<Array<DnoteItem>> = ((def_json && def_json.dnote_item_table_view_data ? def_json.dnote_item_table_view_data : []) as Array<Array<Record<string, unknown>>> || []).map((col) =>
            col.map((item_json) => {
                const item = new DnoteItem()
                item.id = String(item_json.id ?? '')
                item.prefix = String(item_json.prefix ?? '')
                item.suffix = String(item_json.suffix ?? '')
                item.title = String(item_json.title ?? '')
                item.aggregate_target = build_dnote_aggregate_target_from_json(item_json.aggregate_target as Record<string, unknown>)
                item.predicate = build_dnote_predicate_from_json(item_json.predicate as Record<string, unknown>)
                return item
            })
        )
        const lists: Array<DnoteListQuery> = ((def_json && def_json.dnote_list_item_table_view_data ? def_json.dnote_list_item_table_view_data : []) as Array<Record<string, unknown>> || []).map((query_json) => {
            const query = new DnoteListQuery()
            query.id = String(query_json.id ?? '')
            query.prefix = String(query_json.prefix ?? '')
            query.suffix = String(query_json.suffix ?? '')
            query.title = String(query_json.title ?? '')
            query.aggregate_target = build_dnote_aggregate_target_from_json(query_json.aggregate_target as Record<string, unknown>)
            query.predicate = build_dnote_predicate_from_json(query_json.predicate as Record<string, unknown>)
            query.key_getter = build_dnote_key_getter_from_json(query_json.key_getter as Record<string, unknown>)
            // 欄が無い（並べ替えを足す前に保存した）・未定義の値はデフォルト（集計値の降順 = 以前の並び）として扱う
            query.sort_target = parse_dnote_list_sort_target(query_json.sort_target)
            query.sort_order = parse_dnote_list_sort_order(query_json.sort_order)
            return query
        })
        const trends: Array<DnoteTrendGraphQuery> = ((def_json && def_json.dnote_trend_graph_view_data ? def_json.dnote_trend_graph_view_data : []) as Array<Record<string, unknown>> || []).map((query_json) => {
            const query = new DnoteTrendGraphQuery()
            query.id = String(query_json.id ?? '')
            query.title = String(query_json.title ?? '')
            query.aggregate_target = build_dnote_aggregate_target_from_json(query_json.aggregate_target as Record<string, unknown>)
            query.predicate = build_dnote_predicate_from_json(query_json.predicate as Record<string, unknown>)
            query.granularity = (query_json.granularity === 'week' || query_json.granularity === 'month') ? query_json.granularity : 'day'
            query.chart_type = query_json.chart_type === 'bar' ? 'bar' : 'line'
            return query
        })
        const correlations: Array<DnoteCorrelationGraphQuery> = ((def_json && def_json.dnote_correlation_graph_view_data ? def_json.dnote_correlation_graph_view_data : []) as Array<Record<string, unknown>> || [])
            .map(parse_dnote_correlation_graph)
        if (items.length === 0) {
            items.push(new Array<DnoteItem>())
        }
        return { name, items, lists, trends, correlations }
    }

    function serialize_single_definition(def: DnoteDefinition): Record<string, unknown> {
        const dnote_item_table_view_data_serialized = []
        for (let i = 0; i < def.items.length; i++) {
            const list = []
            const dnote_item_col = def.items[i]
            for (let j = 0; j < dnote_item_col.length; j++) {
                const dnote_item = dnote_item_col[j]
                const record = {
                    id: dnote_item.id,
                    prefix: dnote_item.prefix,
                    suffix: dnote_item.suffix,
                    title: dnote_item.title,
                    aggregate_target: dnote_item.aggregate_target.to_json(),
                    predicate: dnote_item.predicate.predicate_struct_to_json(),
                }
                list.push(record)
            }
            dnote_item_table_view_data_serialized.push(list)
        }

        const dnote_list_item_table_view_data_serialized = []
        for (let i = 0; i < def.lists.length; i++) {
            const list_find_query = def.lists[i]
            const record = {
                id: list_find_query.id,
                prefix: list_find_query.prefix,
                suffix: list_find_query.suffix,
                title: list_find_query.title,
                aggregate_target: list_find_query.aggregate_target.to_json(),
                predicate: list_find_query.predicate.predicate_struct_to_json(),
                key_getter: list_find_query.key_getter.to_json(),
                sort_target: list_find_query.sort_target,
                sort_order: list_find_query.sort_order,
            }
            dnote_list_item_table_view_data_serialized.push(record)
        }

        const dnote_trend_graph_view_data_serialized = []
        for (let i = 0; i < def.trends.length; i++) {
            const trend_graph_query = def.trends[i]
            const record = {
                id: trend_graph_query.id,
                title: trend_graph_query.title,
                aggregate_target: trend_graph_query.aggregate_target.to_json(),
                predicate: trend_graph_query.predicate.predicate_struct_to_json(),
                granularity: trend_graph_query.granularity,
                chart_type: trend_graph_query.chart_type,
            }
            dnote_trend_graph_view_data_serialized.push(record)
        }

        const dnote_correlation_graph_view_data_serialized = def.correlations.map(serialize_dnote_correlation_graph)

        return {
            name: def.name,
            dnote_item_table_view_data: dnote_item_table_view_data_serialized,
            dnote_list_item_table_view_data: dnote_list_item_table_view_data_serialized,
            dnote_trend_graph_view_data: dnote_trend_graph_view_data_serialized,
            dnote_correlation_graph_view_data: dnote_correlation_graph_view_data_serialized,
        }
    }

    function to_json(): Array<Record<string, unknown>> {
        return dnote_definitions.value.map(serialize_single_definition)
    }

    function from_json(json: unknown): void {
        register_dictionary()
        let definitions_json: Array<Record<string, unknown>>
        if (Array.isArray(json)) {
            definitions_json = json as Array<Record<string, unknown>>
        } else if (json && typeof json === 'object' && ((json as Record<string, unknown>).dnote_item_table_view_data || (json as Record<string, unknown>).dnote_list_item_table_view_data || (json as Record<string, unknown>).dnote_correlation_graph_view_data)) {
            definitions_json = [json as Record<string, unknown>]
        } else {
            definitions_json = []
        }
        // 定義は必ずオブジェクト。以前のデフォルト値 [[], []] が保存されていることがあり、
        // そのまま読むと空の定義が2つになるので、オブジェクトでないものは捨てる
        definitions_json = definitions_json.filter(def_json => def_json !== null && typeof def_json === 'object' && !Array.isArray(def_json))
        if (definitions_json.length === 0) {
            definitions_json = [{ name: i18n.global.t('DNOTE_DEFINITION_DEFAULT_NAME'), dnote_item_table_view_data: [[]], dnote_list_item_table_view_data: [] }]
        }
        dnote_definitions.value = definitions_json.map(parse_single_definition_json)
        if (current_definition_index.value >= dnote_definitions.value.length) {
            current_definition_index.value = 0
        }
    }

    function load_from_application_config(): void {
        from_json(props.application_config.dnote_json_data)
    }

    async function re_aggregate_current_definition(): Promise<void> {
        if (!loaded_kyous.value) return
        is_loading.value = true
        finished_aggregate_task.value = 0
        estimate_aggregate_task.value = 0
        for (let i = 0; i < dnote_item_table_view_data.value.length; i++) {
            estimate_aggregate_task.value += dnote_item_table_view_data.value[i].length
        }
        estimate_aggregate_task.value += dnote_list_item_table_view_data.value.length
        estimate_aggregate_task.value += dnote_trend_graph_view_data.value.length
        estimate_aggregate_task.value += dnote_correlation_graph_view_data.value.length
        target_kyous_count.value = loaded_kyous.value.length
        getted_kyous_count.value = loaded_kyous.value.length

        abort_controller.value.abort()
        abort_controller.value = new AbortController()
        await nextTick()
        await item_view_refs.get(current_definition_index.value)?.reset()
        await list_view_refs.get(current_definition_index.value)?.reset()
        await trend_view_refs.get(current_definition_index.value)?.reset()
        await correlation_view_refs.get(current_definition_index.value)?.reset()

        const kyou_is_loaded = true
        const wait_promises = new Array<Promise<unknown>>()
        wait_promises.push(load_aggregated_value(abort_controller.value, loaded_kyous.value, last_reload_query.value, kyou_is_loaded))
        wait_promises.push(load_aggregate_grouping_list(abort_controller.value, loaded_kyous.value, last_reload_query.value, kyou_is_loaded))
        wait_promises.push(load_trend_graphs(abort_controller.value, loaded_kyous.value, last_reload_query.value, kyou_is_loaded))
        wait_promises.push(load_correlation_graphs(abort_controller.value, loaded_kyous.value, last_reload_query.value, kyou_is_loaded))
        await Promise.all(wait_promises)
        is_loading.value = false
    }

    // ── Business logic ──
    async function reload(kyous: Array<Kyou>, query: FindKyouQuery): Promise<void> {
        // 編集画面（ApplicationConfig）には集計対象が無い。呼び出し元が増えても集計を実行しない
        if (props.editable) {
            is_loading.value = false
            return
        }
        is_fetching_from_api.value = false
        loaded_kyous.value = null
        is_loading.value = true
        last_reload_query.value = query
        first_kyou_date_str.value = kyous && kyous.length > 0 ? moment(kyous[kyous.length - 1].related_time).format("YYYY-MM-DD") : ""
        last_kyou_date_str.value = kyous && kyous.length > 0 ? moment(kyous[0].related_time).format("YYYY-MM-DD") : ""

        reset_view()
        if (dnote_item_table_view_data.value.length === 0) {
            dnote_item_table_view_data.value.push(new Array<DnoteItem>())
        }
        await abort()

        const trimed_kyous_map = new Map<string, Kyou>()
        for (let i = 0; i < kyous.length; i++) {
            if (trimed_kyous_map.has(kyous[i].id) && trimed_kyous_map.get(kyous[i].id)!.update_time.getTime() > kyous[i].update_time.getTime()) {
                continue
            }
            trimed_kyous_map.set(kyous[i].id, kyous[i])
        }
        const trimed_kyous = new Array<Kyou>()
        trimed_kyous_map.forEach((kyou) => trimed_kyous.push(kyou))

        target_kyous_count.value = trimed_kyous.length
        getted_kyous_count.value = 0
        finished_aggregate_task.value = 0
        estimate_aggregate_task.value = 0
        for (let i = 0; i < dnote_item_table_view_data.value.length; i++) {
            estimate_aggregate_task.value += dnote_item_table_view_data.value[i].length
        }
        estimate_aggregate_task.value += dnote_list_item_table_view_data.value.length
        estimate_aggregate_task.value += dnote_trend_graph_view_data.value.length
        estimate_aggregate_task.value += dnote_correlation_graph_view_data.value.length

        const cloned_kyou = await load_kyous(abort_controller.value, trimed_kyous)
        const kyou_is_loaded = true
        const wait_promises = new Array<Promise<unknown>>()
        wait_promises.push(load_aggregated_value(abort_controller.value, cloned_kyou, query, kyou_is_loaded))
        wait_promises.push(load_aggregate_grouping_list(abort_controller.value, cloned_kyou, query, kyou_is_loaded))
        wait_promises.push(load_trend_graphs(abort_controller.value, cloned_kyou, query, kyou_is_loaded))
        wait_promises.push(load_correlation_graphs(abort_controller.value, cloned_kyou, query, kyou_is_loaded))
        await Promise.all(wait_promises)
        is_loading.value = false
        loaded_kyous.value = cloned_kyou
    }

    async function abort(): Promise<void> {
        abort_controller.value.abort()
        abort_controller.value = new AbortController()
        return reset_view()
    }

    function set_loading(loading: boolean): void {
        is_loading.value = loading
        if (loading) {
            is_fetching_from_api.value = true
        }
    }

    // 定義に項目が1つも無いか。真っ白な画面の代わりに、どこで足すかの案内を出す
    function is_empty_definition(def: DnoteDefinition): boolean {
        return def.items.every(column => column.length === 0)
            && def.lists.length === 0 && def.trends.length === 0 && def.correlations.length === 0
    }

    function add_definition(): void {
        // 途中の定義を消したあとは「数 + 1」の名前が既に使われていることがあるので、空いている番号まで進める
        const used_names = new Set(dnote_definitions.value.map(def => def.name))
        const default_name = i18n.global.t('DNOTE_DEFINITION_DEFAULT_NAME')
        let number = dnote_definitions.value.length + 1
        while (used_names.has(default_name + " " + number)) {
            number++
        }
        const new_def: DnoteDefinition = {
            name: default_name + " " + number,
            items: [new Array<DnoteItem>()],
            lists: new Array<DnoteListQuery>(),
            trends: new Array<DnoteTrendGraphQuery>(),
            correlations: new Array<DnoteCorrelationGraphQuery>(),
        }
        dnote_definitions.value.push(new_def)
        current_definition_index.value = dnote_definitions.value.length - 1
    }

    function delete_current_definition(): void {
        if (dnote_definitions.value.length <= 1) return
        dnote_definitions.value.splice(current_definition_index.value, 1)
        if (current_definition_index.value >= dnote_definitions.value.length) {
            current_definition_index.value = dnote_definitions.value.length - 1
        }
    }

    function floating_action_button_style() {
        return {
            'bottom': '60px',
            'right': '10px',
            'height': '50px',
            'width': '50px',
        }
    }

    async function apply(): Promise<void> {
        const dnote_json_data = to_json()
        emits('requested_apply_dnote', dnote_json_data)
        nextTick(() => emits('requested_close_dialog'))
    }

    // 進捗表示のためかか共通からコピー。
    // 呼び出し元はここ1箇所で「複製して関連データを読む」用途しかないため、
    // 元実装にあった get_latest_data / clone の分岐は取り除いてある
    // 付いているテキストは集計に使わないので読まない（使うのは JSON の書き出しだけ。load_texts_for_export）
    async function load_kyous(ac: AbortController, kyous: Array<Kyou>): Promise<Array<Kyou>> {
        const cloned_kyous = new Array<Kyou>()
        for (let start = 0; start < kyous.length; start += LOAD_CONCURRENCY) {
            const chunk = kyous.slice(start, start + LOAD_CONCURRENCY)
            const prepared = await Promise.all(chunk.map(async source => {
                const kyou: Kyou = source.clone()
                kyou.abort_controller = ac
                await Promise.all([
                    kyou.load_typed_datas(),
                    kyou.load_attached_tags(),
                ])
                // 進捗表示用。1件終わるごとに増やす
                getted_kyous_count.value++
                return kyou
            }))
            cloned_kyous.push(...prepared)
        }
        return cloned_kyous
    }

    /**
     * 書き出す記録に付いているテキストを読む。読めなければエラーを画面に出して false を返す。
     *
     * 記録が持っている abort_controller は使わない。集計の定義を切り替えると中断済みになり、
     * そのまま読むと、テキストの入っていない JSON がエラーも出ずにできる。
     */
    async function load_texts_for_export(kyous: Array<Kyou>): Promise<boolean> {
        const ac = new AbortController()
        for (let start = 0; start < kyous.length; start += LOAD_CONCURRENCY) {
            const chunk = kyous.slice(start, start + LOAD_CONCURRENCY)
            const errors = (await Promise.all(chunk.map(kyou => {
                kyou.abort_controller = ac
                return kyou.load_attached_texts()
            }))).flat()
            if (errors.length !== 0) {
                // emit は、読んでいる間に集計ビューを閉じると届かない。失敗に気づけるように、画面のエラー一覧へ直接出す
                push_errors(errors)
                return false
            }
        }
        return true
    }

    async function download_kyous_json(): Promise<void> {
        const kyous = loaded_kyous.value
        // 書き出しには件数に応じた時間がかかる。その間にもう一度押されても、2つ目は始めない
        if (!kyous || kyous.length === 0 || is_exporting.value) return
        is_exporting.value = true
        try {
            await export_kyous_json(kyous)
        } finally {
            is_exporting.value = false
        }
    }

    async function export_kyous_json(kyous: Array<Kyou>): Promise<void> {
        const start_date = new Date(kyous[kyous.length - 1].related_time)
        const end_date = new Date(kyous[0].related_time)
        const now = new Date(Date.now())
        const pad2 = (n: number) => String(n).padStart(2, "0")
        const format_date_string = (d: Date) => `${d.getFullYear()}${pad2(d.getMonth() + 1)}${pad2(d.getDate())}`
        const format_date_time_string = (d: Date) => `${d.getFullYear()}${pad2(d.getMonth() + 1)}${pad2(d.getDate())}${pad2(d.getHours())}${pad2(d.getMinutes())}${pad2(d.getSeconds())}`
        const filename = `gkill_export_data_${format_date_string(start_date)}_${format_date_string(end_date)}_exported_${format_date_time_string(now)}.json`

        // 保存先の選択は、ボタンを押した直後でないとブラウザに拒まれる。時間のかかるテキストの読み込みより先に行う
        const handle = window.showSaveFilePicker ? await window.showSaveFilePicker({
            suggestedName: filename,
            types: [{ description: "JSON", accept: { "application/json": [".json"] } }],
        }) : null

        const start_message = new GkillMessage()
        start_message.message_code = GkillMessageCodes.start_export_kyous
        start_message.message = i18n.global.t('START_EXPORT_KYOUS_MESSAGE')
        emits('received_messages', [start_message])

        let is_saved = false
        try {
            if (!await load_texts_for_export(kyous)) return

            if (handle) {
                await stream_save_json_array(kyous, handle)
            } else {
                const json_str = JSON.stringify(kyous)
                const blob = new Blob([json_str], { type: "application/json;charset=utf-8" })
                save_as(blob, filename)
            }
            is_saved = true
        } finally {
            // 選んだファイルは、選んだ時点でブラウザが空にしている。書き出せなかったら、空や途中までのファイルを残さない
            if (!is_saved) await handle?.remove?.().catch(() => { })
        }

        const finish_message = new GkillMessage()
        finish_message.message_code = GkillMessageCodes.start_export_kyous
        finish_message.message = i18n.global.t('FINISH_EXPORT_KYOUS_MESSAGE')
        emits('received_messages', [finish_message])
    }

    async function stream_save_json_array(items: Kyou[], handle: FileSystemFileHandleLike): Promise<void> {
        const writable = await handle.createWritable()

        try {
            await writable.write("[\n")
            for (let i = 0; i < items.length; i++) {
                const dto = to_export_kyou_dto(items[i]);
                const pruned = prune_empty(dto);
                if (pruned === undefined) continue;

                const seen = new WeakSet<object>()
                const replacer = (_k: string, v: unknown) => {
                    if (typeof v === "bigint") return v.toString()
                    if (v && typeof v === "object") {
                        if (seen.has(v)) return "[Circular]"
                        seen.add(v)
                    }
                    return v
                }

                if (i > 0) await writable.write(",\n")

                // 1要素ずつstringifyする
                const s = JSON.stringify(pruned, replacer, 0)
                await writable.write(s)
            }
            await writable.write("\n]\n")
        } finally {
            await writable.close()
        }
    }

    // ── Template event handlers ──
    function onRequestedAddDnoteListQuery(dnote_list_query: DnoteListQuery): void {
        dnote_list_item_table_view_data.value.push(dnote_list_query)
        load_aggregated_value(abort_controller.value, [], new FindKyouQuery(), true)
        load_aggregate_grouping_list(abort_controller.value, [], new FindKyouQuery(), true)
    }

    function onRequestedAddDnoteItem(dnote_item: DnoteItem): void {
        dnote_item_table_view_data.value[0].push(dnote_item)
        load_aggregated_value(abort_controller.value, [], new FindKyouQuery(), true)
        load_aggregate_grouping_list(abort_controller.value, [], new FindKyouQuery(), true)
    }

    function onRequestedAddDnoteTrendGraph(dnote_trend_graph_query: DnoteTrendGraphQuery): void {
        dnote_trend_graph_view_data.value.push(dnote_trend_graph_query)
        load_trend_graphs(abort_controller.value, [], new FindKyouQuery(), true)
    }

    function onRequestedAddDnoteCorrelationGraph(dnote_correlation_graph_query: DnoteCorrelationGraphQuery): void {
        dnote_correlation_graph_view_data.value.push(dnote_correlation_graph_query)
        load_correlation_graphs(abort_controller.value, [], new FindKyouQuery(), true)
    }

    function increment_finished_aggregate_task(): void {
        finished_aggregate_task.value++
    }

    // ── Event relay objects ──
    // 以前は crud / focusClick / rykvDialog の3グループに分かれていて、
    // どのグループにも requested_reload_kyou / requested_reload_list /
    // requested_update_check_kyous が入っていなかった。
    // rykv-view.vue は allColumnsRequestHandlers を渡してくれているのに、
    // Dnote側がこれらをemitしないので使われていなかった
    const crudRelayHandlers = build_kyou_dialog_relay(emits, {
        // クリックはフォーカス移動も伴う
        'clicked_kyou': (kyou: Kyou) => { emits('focused_kyou', kyou); emits('clicked_kyou', kyou) },
    })

    // errors/messagesしかemitしない子（AddDnote*Dialog等）には20件のハンドラ一式を渡す意味がない
    const errorMessageRelayHandlers = build_error_message_relay(emits)

    // ── Return ──
    return {
        // Template refs
        add_dnote_list_dialog,
        add_dnote_item_dialog,
        add_dnote_trend_graph_dialog,
        add_dnote_correlation_graph_dialog,

        // View ref helpers
        item_view_refs,
        list_view_refs,
        trend_view_refs,
        correlation_view_refs,
        set_item_table_ref,
        set_list_table_ref,
        set_trend_table_ref,
        set_correlation_table_ref,

        // State
        dnote_definitions,
        current_definition_index,
        abort_controller,
        is_loading,
        is_fetching_from_api,
        is_exporting,
        target_kyous_count,
        getted_kyous_count,
        estimate_aggregate_task,
        finished_aggregate_task,
        loaded_kyous,

        // Computed
        start_date_str,
        end_date_str,
        dnote_item_table_view_data,
        dnote_list_item_table_view_data,
        dnote_trend_graph_view_data,
        dnote_correlation_graph_view_data,

        // Business logic (exposed for defineExpose)
        reload,
        abort,
        set_loading,

        // Template event handlers
        is_empty_definition,
        add_definition,
        delete_current_definition,
        floating_action_button_style,
        apply,
        download_kyous_json,
        onRequestedAddDnoteListQuery,
        onRequestedAddDnoteItem,
        onRequestedAddDnoteTrendGraph,
        onRequestedAddDnoteCorrelationGraph,
        increment_finished_aggregate_task,

        // Event relay objects
        crudRelayHandlers,
        errorMessageRelayHandlers,
    }
}
