import { computed, ref, type Ref } from 'vue'
import type { Kyou } from '@/classes/datas/kyou'
import { to_sorted_kyous } from '@/classes/kyou-sort'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { build_similar_kyous_query } from '@/classes/similar-kyous-query'
import { is_similar_search_usable } from '@/classes/semantic-text-fallback'
import { is_abort_error } from '@/classes/abort-error'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { refresh_kyou } from '@/classes/kyou-reload'
import { build_dnote_predicate_from_json } from '@/classes/dnote/serialize/register-dictionary'
import AndPredicate from '@/classes/dnote/dnote-predicate/and-predicate'
import RelatedTimeBeforePredicate from '@/classes/dnote/dnote-predicate/related-time-before-predicate'
import RelatedTimeAfterPredicate from '@/classes/dnote/dnote-predicate/related-time-after-predicate'
import FilterTopKyous from '@/classes/dnote/dnote-filter/filter-top-kyous'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import FilterBottomKyous from '@/classes/dnote/dnote-filter/filter-bottom-kyous'
import { DnoteMatcher } from '@/classes/dnote/dnote-matcher'
import load_kyous from '@/classes/dnote/kyou-loader'
import { RelatedTimeMatchType } from '@/classes/dnote/related-time-match-type'
import moment from 'moment'
import type RelatedKyouQuery from '@/classes/dnote/related-kyou-query'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import EqualTagsAndTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-tags-and-target-kyou-predicate'
import EqualTagsOrTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-tags-or-target-kyou-predicate'
import EqualTitleTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-title-target-kyou-predicate'
import type DnotePredicate from '@/classes/dnote/dnote-predicate'
import type RyuuItemViewEmits from '@/pages/views/ryuu-item-view-emits'
import type RyuuItemViewProps from '@/pages/views/ryuu-item-view-props'
import type { ComponentRef } from '@/classes/component-ref'
import { useDeviceKind } from '@/classes/use-device-kind'
import {
    begin_drag_source,
    decide_drop_position,
    end_drag,
    has_drag_type,
    hide_drop_indicator,
    is_inside_drag_source,
    is_leaving_element,
    show_drop_indicator,
} from '@/classes/drag-drop-indicator'

/** 似た記録を探し始めるまでの待ち時間。一覧の記録を次々に選んでいるあいだは、探さずに済む */
const similar_search_delay_ms = 400

/** 似た記録を探すのを、前のものが終わってから始める。1つの画面にいくつ並べても、サーバで CPU を取り合わない */
let similar_search_queue: Promise<unknown> = Promise.resolve()
function run_similar_search_in_order<T>(search: () => Promise<T>): Promise<T> {
    const result = similar_search_queue.then(search)
    similar_search_queue = result.catch(() => undefined)
    return result
}

export function useRyuuItemView(options: {
    props: RyuuItemViewProps,
    emits: RyuuItemViewEmits,
    model_value: Ref<RelatedKyouQuery | undefined>,
}) {
    const { props, emits, model_value } = options

    // ── Template refs ──
    const contextmenu = ref<ComponentRef | null>(null)
    const edit_related_kyou_query_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    const match_kyou: Ref<Kyou | null> = ref(null)
    const is_no_data = ref(false)
    // 直前に探した似た記録
    let last_similar: { key: string, kyou: Kyou | null } | null = null

    // ── Constants ──
    const _enable_context_menu = props.enable_context_menu
    const _enable_dialog = props.enable_dialog

    /**
     * D&D: FoldableStruct式（上/下判定）
     */
    type DropTypeRyuu = 'up' | 'down'

    // ドラッグ&ドロップでの並べ替えはPCでのみ有効にする。
    // タッチ端末では draggable を付けてもドラッグできないうえ、
    // 立てたままだとスクロールやロングプレスと競合する。
    // 判定は useDeviceKind の is_pc（"タッチできるか"ではない）。
    // 同じ形が use-foldable-struct.ts / use-mi-kyou-view.ts / use-mi-re-kyou-view.ts にある
    const { is_pc } = useDeviceKind()
    const effective_draggable = computed(() => is_pc.value && props.editable)

    function drag_start(e: DragEvent): void {
        if (!effective_draggable.value) return
        const id = model_value.value?.id ?? ''
        if (!id) return

        // Firefox対策で何かしら setData が必要なことがある
        e.dataTransfer?.setData('gkill_ryuu_query_id', id)
        if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
        begin_drag_source(e.currentTarget instanceof HTMLElement ? e.currentTarget : null)
        e.stopPropagation()
    }

    function dragover(e: DragEvent): void {
        if (!effective_draggable.value) return
        if (e.dataTransfer) e.dataTransfer.dropEffect = 'move'
        e.preventDefault()      // dropを許可する
        e.stopPropagation()
        // 挿入位置の線（drop と同じ判定。ドラッグ中の項目そのものには出さない）
        const el = e.currentTarget
        if (!(el instanceof HTMLElement) || !has_drag_type(e, 'gkill_ryuu_query_id') || is_inside_drag_source(el)) return
        show_drop_indicator(el, decide_drop_position(el.getBoundingClientRect(), e.clientY, false))
    }

    function dragleave(e: DragEvent): void {
        if (!is_leaving_element(e)) return
        hide_drop_indicator(e.currentTarget instanceof HTMLElement ? e.currentTarget : null)
    }

    function dragend(): void {
        end_drag()
    }

    function drop(e: DragEvent): void {
        if (!effective_draggable.value) return
        end_drag()

        const src_id = e.dataTransfer?.getData('gkill_ryuu_query_id')
        const target_id = model_value.value?.id ?? ''
        if (!src_id || !target_id) return
        if (src_id === target_id) return

        // currentTarget基準で上/下を判定（子要素の上にドロップしても正しく判定できる）
        const el = e.currentTarget as HTMLElement | null
        if (!el) return
        const drop_type: DropTypeRyuu = decide_drop_position(el.getBoundingClientRect(), e.clientY, false) === 'before' ? 'up' : 'down'

        emits('requested_move_related_kyou_query', src_id, target_id, drop_type)

        e.preventDefault()
        e.stopPropagation()
    }

    /** 「Titleが同じ」「タグが同じ」を、サーバへ渡す検索条件にする（読み込む記録を減らすため。判定は読み込んだ後にもう一度する） */
    function apply_target_predicates_to_query(ryuu_predicate: DnotePredicate, find_kyou_query: FindKyouQuery): void {
        // Titleが同じ であれば検索条件に入れる
        if (ryuu_predicate && ryuu_predicate instanceof AndPredicate) {
            ryuu_predicate.get_predicates().forEach((predicate: DnotePredicate) => {
                if (predicate && predicate instanceof EqualTitleTargetKyouPredicate) {
                    const get_title_func = (kyou: Kyou | null): string | null => {
                        if (kyou === null) return null
                        if (kyou.data_type.startsWith("kmemo")) return kyou.typed_kmemo ? kyou.typed_kmemo.content : null
                        if (kyou.data_type.startsWith("kc")) return kyou.typed_kc ? kyou.typed_kc.title : null
                        if (kyou.data_type.startsWith("urlog")) return kyou.typed_urlog ? kyou.typed_urlog.url : null
                        if (kyou.data_type.startsWith("nlog")) return kyou.typed_nlog ? kyou.typed_nlog.title : null
                        if (kyou.data_type.startsWith("timeis")) return kyou.typed_timeis ? kyou.typed_timeis.title : null
                        // "mirekyou" は "mi" に前方一致するので、MiReKyou を先に判定すること。
                        // MiReKyou は自身のタイトルを持たない(ターゲットの内容が実体)ため対象外にする
                        if (kyou.data_type.startsWith("mirekyou")) return null
                        if (kyou.data_type.startsWith("mi")) return kyou.typed_mi ? kyou.typed_mi.title : null
                        if (kyou.data_type.startsWith("lantana")) return null
                        if (kyou.data_type.startsWith("idf")) return kyou.typed_idf_kyou ? kyou.typed_idf_kyou.file_name : null
                        if (kyou.data_type.startsWith("git")) return kyou.typed_git_commit_log ? kyou.typed_git_commit_log.commit_message : null
                        if (kyou.data_type.startsWith("rekyou")) return null
                        return null
                    }
                    const title = get_title_func(props.target_kyou)
                    if (title && title !== "") {
                        // 非nullの words / not_words 代入がキーワードグループ有効を表す
                        find_kyou_query.words = [title]
                        find_kyou_query.not_words = []
                    }
                }
            })
            if (ryuu_predicate && ryuu_predicate instanceof AndPredicate) {
                ryuu_predicate.get_predicates().forEach((predicate: DnotePredicate) => {
                    if (predicate && (predicate instanceof EqualTagsAndTargetKyouPredicate || predicate instanceof EqualTagsOrTargetKyouPredicate)) {
                        find_kyou_query.tags_and = predicate instanceof EqualTagsAndTargetKyouPredicate
                        // 非nullのtags代入がタグフィルタ有効を表す
                        find_kyou_query.tags = props.target_kyou ? props.target_kyou.attached_tags.map(tag => tag.tag) : []
                    }
                })
            }
        }
    }

    /**
     * 対象の記録にいちばん似た記録を1件出す。
     *
     * 対象は保存せず、表示している記録をそのつど使う。期間は絞らない（検索条件をカスタマイズしていれば、その期間で絞る）。
     * 全部の記録から探すので時間がかかる。対象を次々に切り替えるあいだは探さず、探すのも1つずつにする。
     */
    async function load_similar_kyou(): Promise<void> {
        const target_kyou = props.target_kyou
        const related_kyou_query = model_value.value
        // 待っているあいだに対象が変わると、親が新しいものに差し替える。途中で読み直さない
        const abort_controller = props.abort_controller
        if (!target_kyou || !related_kyou_query || !is_similar_search_usable(props.application_config)) {
            is_no_data.value = true
            return
        }
        const predicate = build_dnote_predicate_from_json(related_kyou_query.predicate.predicate_struct_to_json())
        const has_predicate = !(predicate instanceof AndPredicate) || predicate.get_predicates().length !== 0

        let query = build_similar_kyous_query(target_kyou.id, props.application_config)
        if (related_kyou_query.find_kyou_query) {
            query = related_kyou_query.find_kyou_query.clone()
            query.parse_words_and_not_words()
            query.apply_rep_summary_to_detaul(props.application_config)
            query.semantic_text = null
            query.similar_kyou_id = target_kyou.id
            query.sort_type = KyouSortType.semantic_score
        }
        apply_target_predicates_to_query(predicate, query)
        // 抽出条件があるときは、合う記録が何件目にあるか分からないので、件数では絞らない
        query.semantic_top_k = has_predicate ? null : 1

        // 同じ対象を表示し直しただけなら、探し直さない
        const key = JSON.stringify([query, target_kyou.update_time])
        if (last_similar?.key === key) {
            match_kyou.value = last_similar.kyou
            is_no_data.value = last_similar.kyou === null
            return
        }

        try {
            await new Promise<void>(resolve => setTimeout(resolve, similar_search_delay_ms))
            const res = await run_similar_search_in_order(async () => {
                if (abort_controller.signal.aborted) {
                    return undefined
                }
                const req = new GetKyousRequest()
                req.abort_controller = abort_controller
                req.query = query
                await props.gkill_api.delete_updated_gkill_caches()
                return props.gkill_api.get_kyous(req)
            })
            if (!res) {
                return
            }
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                is_no_data.value = true
                return
            }
            // 近い順に読み、条件に合う1件目で止める。合う記録が無いと全部読むので、ほかの項目が探すのは待たせない
            const loaded = await load_kyous(abort_controller, res.kyous, false, true, predicate, target_kyou, 1)
            const last_kyou = loaded[loaded.length - 1]
            const kyou = last_kyou && await predicate.is_match(last_kyou, target_kyou) ? last_kyou : null
            await kyou?.load_all()
            if (abort_controller.signal.aborted) {
                return
            }
            last_similar = { key: key, kyou: kyou }
            match_kyou.value = kyou
            is_no_data.value = kyou === null
        } catch (error) {
            if (!is_abort_error(error)) {
                throw error
            }
        }
    }

    async function load_related_kyou(): Promise<void> {
        match_kyou.value = null
        is_no_data.value = false

        if (model_value.value!.related_time_match_type === RelatedTimeMatchType.similar_to_target) {
            await load_similar_kyou()
            return
        }

        let related_time = new Date(Date.now())
        if (props.target_kyou) {
            related_time = props.target_kyou.related_time
        }
        const ryuu_predicate = build_dnote_predicate_from_json(model_value.value!.predicate.predicate_struct_to_json())
        const related_time_match_type = model_value.value!.related_time_match_type
        const predicate_for_before = new AndPredicate([
            ryuu_predicate,
            new RelatedTimeBeforePredicate(related_time),
        ])
        const matcher_for_before = new DnoteMatcher(predicate_for_before)
        const predicate_for_after = new AndPredicate([
            ryuu_predicate,
            new RelatedTimeAfterPredicate(related_time),
        ])
        const matcher_for_after = new DnoteMatcher(predicate_for_after)
        const find_kyou_query = model_value.value?.find_kyou_query ? model_value.value.find_kyou_query.clone() : props.find_kyou_query_default.clone()
        // 保存した条件の語は keywords にだけ入っている（words は仮の []）。送る前に必ず分ける。
        // 下の「Titleが同じ」が words を直接入れるので、その前に呼ぶこと（後で呼ぶと keywords で上書きされる）
        find_kyou_query.parse_words_and_not_words()
        // カレンダーフィルタの活性は下のswitchでのcalendar_*_date代入（全分岐で少なくとも片側非null）が担う
        find_kyou_query.apply_rep_summary_to_detaul(props.application_config)

        switch (related_time_match_type) {
            case RelatedTimeMatchType.near_related_time: {
                find_kyou_query.calendar_start_time = new Date(related_time.getTime() - (model_value.value!.find_duration_hour * 60 * 60 * 1000))
                find_kyou_query.calendar_end_time = new Date(related_time.getTime() + (model_value.value!.find_duration_hour * 60 * 60 * 1000))
                break
            }
            case RelatedTimeMatchType.near_related_time_before: {
                find_kyou_query.calendar_start_time = new Date(related_time.getTime() - (model_value.value!.find_duration_hour * 60 * 60 * 1000))
                find_kyou_query.calendar_end_time = props.target_kyou && props.target_kyou?.related_time ? props.target_kyou.related_time : null
                break
            }
            case RelatedTimeMatchType.near_related_time_after: {
                find_kyou_query.calendar_start_time = props.target_kyou && props.target_kyou?.related_time ? props.target_kyou.related_time : null
                find_kyou_query.calendar_end_time = new Date(related_time.getTime() + (model_value.value!.find_duration_hour * 60 * 60 * 1000))
                break
            }
        }

        apply_target_predicates_to_query(ryuu_predicate, find_kyou_query)

        // 検索条件カスタマイズOFF（find_kyou_query === null）かつ親からKyou配列が渡されている場合は、
        // KyouListViewが取得済みの検索結果を再利用してサーバ検索（get_kyous）を省略する。
        const use_matched_kyous = model_value.value?.find_kyou_query === null && !!props.matched_kyous

        let source_kyous: Array<Kyou>
        if (use_matched_kyous) {
            // find_kyou_queryのcalendar window（related_time範囲）でクライアント側フィルタし、
            // サーバ検索が返していた母集団と同等にする（null境界は無制限）。
            const start = find_kyou_query.calendar_start_time
            const end = find_kyou_query.calendar_end_time
            source_kyous = props.matched_kyous!.filter((kyou) => {
                const related_time = kyou.related_time
                if (start && related_time.getTime() < start.getTime()) return false
                if (end && related_time.getTime() > end.getTime()) return false
                return true
            })
        } else {
            const get_kyous_req = new GetKyousRequest()
            get_kyous_req.abort_controller = props.abort_controller
            get_kyous_req.query = find_kyou_query
            await props.gkill_api.delete_updated_gkill_caches()
            const res = await props.gkill_api.get_kyous(get_kyous_req)
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return
            }
            source_kyous = res.kyous
        }
        // 下の「直前・直後の1件」は関連日時の新しい順が前提。列や保存した条件は、別の順に並べていることがある
        source_kyous = to_sorted_kyous(source_kyous, KyouSortType.related_time_desc)

        const trimed_kyous_map = new Map<string, Kyou>()
        for (let i = 0; i < source_kyous.length; i++) {
            trimed_kyous_map.set(source_kyous[i].id, source_kyous[i])
        }
        const trimed_kyous = new Array<Kyou>()
        trimed_kyous_map.forEach((kyou) => trimed_kyous.push(kyou))

        const clone = true
        // 再利用時はKyouListViewが取得済みの新鮮なデータのため、各Kyouのサーバ再取得を省略する。
        const get_latest_data = !use_matched_kyous
        let kyous = new Array<Kyou>()
        switch (related_time_match_type) {
            case RelatedTimeMatchType.near_related_time: {
                kyous = await load_kyous(props.abort_controller, trimed_kyous, get_latest_data, clone)
                break
            }
            case RelatedTimeMatchType.near_related_time_before: {
                kyous = await load_kyous(props.abort_controller, trimed_kyous, get_latest_data, clone, predicate_for_before, props.target_kyou, 1)
                break
            }
            case RelatedTimeMatchType.near_related_time_after: {
                kyous = await load_kyous(props.abort_controller, trimed_kyous, get_latest_data, clone, predicate_for_after, props.target_kyou, 1)
                break
            }
        }

        const kyou_is_loaded = true
        const limit_count = 1
        const match_kyous_before = await (new FilterTopKyous(limit_count).filter_kyous(
            (await matcher_for_before.match(props.abort_controller, kyous, find_kyou_query, props.target_kyou, kyou_is_loaded)),
            find_kyou_query
        ))
        const match_kyous_after = await (new FilterBottomKyous(limit_count).filter_kyous(
            (await matcher_for_after.match(props.abort_controller, kyous, find_kyou_query, props.target_kyou, kyou_is_loaded)),
            find_kyou_query
        ))

        switch (related_time_match_type) {
            case RelatedTimeMatchType.near_related_time: {
                let match_kyou_before: Kyou | null = null
                if (match_kyous_before.length !== 0) {
                    match_kyou_before = match_kyous_before[0]
                }
                let match_kyou_after: Kyou | null = null
                if (match_kyous_after.length !== 0) {
                    match_kyou_after = match_kyous_after[0]
                }
                if (match_kyou_before && !match_kyou_after) {
                    match_kyou.value = match_kyou_before
                } else if (!match_kyou_before && match_kyou_after) {
                    match_kyou.value = match_kyou_after
                } else if (match_kyou_before && match_kyou_after) {
                    if (Math.abs(moment(match_kyou_before.related_time).diff(related_time)) < Math.abs(moment(match_kyou_after.related_time).diff(related_time))) {
                        await match_kyou_before.load_all()
                        match_kyou.value = match_kyou_before
                    } else {
                        await match_kyou_after.load_all()
                        match_kyou.value = match_kyou_after
                    }
                }
                break
            }
            case RelatedTimeMatchType.near_related_time_before: {
                let match_kyou_before: Kyou | null = null
                if (match_kyous_before.length !== 0) {
                    match_kyou_before = match_kyous_before[0]
                    await match_kyou_before.load_all()
                }
                match_kyou.value = match_kyou_before
                break
            }
            case RelatedTimeMatchType.near_related_time_after: {
                let match_kyou_after: Kyou | null = null
                if (match_kyous_after.length !== 0) {
                    match_kyou_after = match_kyous_after[0]
                    await match_kyou_after.load_all()
                }
                match_kyou.value = match_kyou_after
                break
            }
        }

        if (!match_kyou.value) {
            is_no_data.value = true
        }
    }

    function show_kyou_dialog(): void {
        if (props.enable_dialog && match_kyou.value) {
            // rykv画面のDialogHostで開くように上位へ伝播する（ローカルのKyouDialogは使わない）
            emits('requested_open_rykv_dialog', 'kyou', match_kyou.value)
        }
    }

    async function show_context_menu(e: PointerEvent): Promise<void> {
        if (props.editable) {
            contextmenu.value?.show(e)
        }
    }

    async function show_edit_ryuu_item_dialog(): Promise<void> {
        edit_related_kyou_query_dialog.value?.show()
    }

    // ── Event relay objects ──
    // Ryuuのクリックでは Focused を変更しないので、focused_kyou/clicked_kyou を登録しない
    // view用を使う（dialog用だとフォーカス2件も中継してしまう）。
    // 手書きで3件だけ並べていた頃は残り15件を全部渡し忘れており、
    // Ryuuに出ているKyouは編集してもタグを足しても永久に古いままだった
    const kyouViewRelayHandlers = build_kyou_view_relay(emits, {
        'requested_reload_kyou': (kyou: Kyou) => { refresh_match_kyou(kyou); emits('requested_reload_kyou', kyou) },
        'updated_kyou': (kyou: Kyou) => { refresh_match_kyou(kyou); emits('updated_kyou', kyou) },
        'deleted_kyou': (kyou: Kyou) => {
            last_similar = null
            if (match_kyou.value?.id === kyou.id) {
                match_kyou.value = null
                is_no_data.value = true
            }
            emits('deleted_kyou', kyou)
        },
    })

    async function refresh_match_kyou(kyou: Kyou): Promise<void> {
        if (match_kyou.value?.id !== kyou.id) {
            return
        }
        const refreshed = await refresh_kyou(kyou)
        if (!refreshed) {
            return
        }
        match_kyou.value = refreshed
        last_similar = null
    }

    const contextMenuRelayHandlers = {
        'requested_delete_related_kyou_query': (value: string) => emits('requested_delete_related_kyou_list_query', value),
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
    }

    // ── Return ──
    return {
        // DnD
        effective_draggable,
        // Template refs
        contextmenu,
        edit_related_kyou_query_dialog,

        // State
        match_kyou,
        is_no_data,

        // Methods
        drag_start,
        dragover,
        dragleave,
        dragend,
        drop,
        load_related_kyou,
        show_kyou_dialog,
        show_context_menu,
        show_edit_ryuu_item_dialog,

        // Event relay objects
        kyouViewRelayHandlers,
        contextMenuRelayHandlers,
    }
}
