import { computed, ref, type Ref } from 'vue'
import type DnoteItemProps from '@/pages/views/dnote-item-props'
import type DnoteItemViewEmits from '@/pages/views/dnote-item-view-emits'
import { DnoteAgregator } from '@/classes/dnote/dnote-aggregator'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type DnoteItem from '@/classes/dnote/dnote-item'
import type { Kyou } from '@/classes/datas/kyou'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { ComponentRef } from '@/classes/component-ref'
import { build_kyou_dialog_relay } from '@/classes/kyou-view-relay'
import { to_single_line } from '@/classes/format-date-time'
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

export function useDnoteItemView(options: {
    props: DnoteItemProps,
    emits: DnoteItemViewEmits,
    model_value: Ref<DnoteItem | undefined>,
}) {
    const { props, emits, model_value } = options

    // ── Template refs ──
    const contextmenu = ref<ComponentRef | null>(null)
    const confirm_delete_dnote_item_list_dialog = ref<ComponentRef | null>(null)
    const edit_dnote_item_dialog = ref<ComponentRef | null>(null)
    const kyou_list_view_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    const value = ref("")
    const related_kyous: Ref<Array<Kyou>> = ref([])
    const list_height = computed(() => (window.screen.height * 7) / 10)

    // ── Computed ──
    const aggregate_target_type = computed(() => (model_value.value?.aggregate_target?.to_json().type as string)?.toString() ?? "")
    const is_lantana_type = computed(() => aggregate_target_type.value.includes("Lantana"))

    const is_plus_number_value = computed(() => {
        if (aggregate_target_type.value.includes("Git") || aggregate_target_type.value.includes("Nlog")) {
            return !value.value.startsWith("-")
        }
        return false
    })
    const is_minus_number_value = computed(() => {
        if (aggregate_target_type.value.includes("Git") || aggregate_target_type.value.includes("Nlog")) {
            return value.value.toString().startsWith("-")
        }
        return false
    })
    const value_class = computed(() => (is_plus_number_value.value ? "plus_value" : is_minus_number_value.value ? "minus_value" : ""))
    const mood_value = computed(() => Number(value.value).valueOf())

    // ── Business logic ──
    async function load_aggregated_value(
        abort_controller: AbortController,
        kyous: Array<Kyou>,
        query: FindKyouQuery,
        kyou_is_loaded: boolean
    ): Promise<void> {
        related_kyous.value.splice(0)
        const dnote_aggregator = new DnoteAgregator(model_value.value!.predicate, model_value.value!.aggregate_target)
        const aggregate_result = await dnote_aggregator.aggregate(abort_controller, kyous, query, kyou_is_loaded)
        value.value = to_single_line(aggregate_result.result_string)
        related_kyous.value.splice(0, Infinity, ...aggregate_result.match_kyous)
        emits("finish_a_aggregate_task")
    }

    async function reset(): Promise<void> {
        value.value = ""
    }

    // ── DnD ──
    // ドラッグ&ドロップでの並べ替えはPCでのみ有効にする。
    // タッチ端末では draggable を付けてもドラッグできないうえ、
    // 立てたままだとスクロールやロングプレスと競合する。
    // 判定は useDeviceKind の is_pc（"タッチできるか"ではない）。
    // 同じ形が use-foldable-struct.ts / use-mi-kyou-view.ts / use-mi-re-kyou-view.ts にある
    const { is_pc } = useDeviceKind()
    const effective_draggable = computed(() => is_pc.value && props.editable)

    function drag_start(e: DragEvent): void {
        if (!effective_draggable.value) return
        const id = model_value.value?.id ?? ""
        if (!id) return

        if (e.dataTransfer) {
            e.dataTransfer.effectAllowed = "move"
            e.dataTransfer.setData("gkill_dnote_item_id", id)
            e.dataTransfer.setData("gkill_dnote_item_src_list_index", String(props.dnd_list_index))
        }
        begin_drag_source(e.currentTarget instanceof HTMLElement ? e.currentTarget : null)
        e.stopPropagation()
    }

    function dragover(e: DragEvent): void {
        if (!effective_draggable.value) return
        if (e.dataTransfer) e.dataTransfer.dropEffect = "move"
        e.preventDefault()
        e.stopPropagation()
        // 挿入位置の線（drop と同じ判定。ドラッグ中の項目そのものには出さない）
        const el = e.currentTarget
        if (!(el instanceof HTMLElement) || !has_drag_type(e, "gkill_dnote_item_id") || is_inside_drag_source(el)) return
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

        const src_id = e.dataTransfer?.getData("gkill_dnote_item_id")
        const src_list_index_str = e.dataTransfer?.getData("gkill_dnote_item_src_list_index")
        const target_id = model_value.value?.id ?? ""
        if (!src_id || src_list_index_str === undefined || src_list_index_str === null || src_list_index_str === "") return
        if (!target_id) return

        const src_list_index = Number(src_list_index_str)
        const target_list_index = props.dnd_list_index
        if (src_id === target_id && src_list_index === target_list_index) return

        const el = e.currentTarget as HTMLElement | null
        if (!el) return
        const drop_type: "up" | "down" = decide_drop_position(el.getBoundingClientRect(), e.clientY, false) === "before" ? "up" : "down"

        emits("requested_move_dnote_item", src_id, src_list_index, target_id, target_list_index, drop_type)
        e.preventDefault()
        e.stopPropagation()
    }

    // ── Template event handlers ──
    function onContextmenu(e: MouseEvent): void {
        if (props.editable) {
            contextmenu.value?.show(e, model_value.value!.id)
        }
    }

    // 閲覧画面では集計に使った記録の一覧を開く。編集画面（集計ビューの設定）は記録を0件で読み込むので
    // 一覧は常に空になる。代わりに項目の編集ダイアログを開く（相関グラフ・関連情報の編集画面と同じ）
    function onDblclick(): void {
        if (props.editable) {
            onRequestedEditDnoteItemList()
            return
        }
        kyou_list_view_dialog.value?.show()
    }

    function onRequestedDeleteDnoteItemList(): void {
        confirm_delete_dnote_item_list_dialog.value?.show(model_value.value!)
    }

    function onRequestedEditDnoteItemList(): void {
        edit_dnote_item_dialog.value?.show()
    }

    // ── CRUD relay handlers ──
    // 手書きで並べていた頃は requested_reload_kyou / requested_reload_list /
    // requested_update_check_kyous の3つを渡し忘れており、
    // KyouListViewDialogの中でタグを足してもDnoteにも上のページにも伝わらなかった。
    // 自分ではフォーカスを発火しない中間層なので dialog 用（focus系を含む）を使う
    const kyouListViewDialogHandlers = build_kyou_dialog_relay(emits, {
        // クリックはフォーカス移動も伴う
        'clicked_kyou': (kyou: Kyou) => { emits('focused_kyou', kyou); emits('clicked_kyou', kyou) },
    })

    const contextMenuHandlers = {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
        'requested_delete_dnote_item_list': () => onRequestedDeleteDnoteItemList(),
        'requested_edit_dnote_item_list': () => onRequestedEditDnoteItemList(),
    }

    const confirmDeleteHandlers = {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
        'requested_delete_dnote_list_item': (value: string) => emits('requested_delete_dnote_item', value),
    }

    const editDnoteItemHandlers = {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
        'requested_update_dnote_item': (item: DnoteItem) => emits('requested_update_dnote_item', item),
    }

    return {
        // DnD
        effective_draggable,
        // Template refs
        contextmenu,
        confirm_delete_dnote_item_list_dialog,
        edit_dnote_item_dialog,
        kyou_list_view_dialog,

        // State
        value,
        related_kyous,
        list_height,

        // Computed
        is_lantana_type,
        value_class,
        mood_value,

        // Business logic
        load_aggregated_value,
        reset,

        // DnD
        drag_start,
        dragover,
        dragleave,
        dragend,
        drop,

        // Template event handlers
        onContextmenu,
        onDblclick,

        // Event relay objects
        kyouListViewDialogHandlers,
        contextMenuHandlers,
        confirmDeleteHandlers,
        editDnoteItemHandlers,
    }
}
