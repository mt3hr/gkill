import { nextTick, type Ref, ref, watch } from 'vue'
import type { EditMiBoardStructViewEmits } from '@/pages/views/edit-mi-board-struct-view-emits'
import type { EditMiBoardStructViewProps } from '@/pages/views/edit-mi-board-struct-view-props'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import type { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'
import type { ComponentRef } from '@/classes/component-ref'
import { move_struct_up, move_struct_down } from '@/classes/foldable-struct-move'
import { build_error_message_relay } from '@/classes/kyou-view-relay'

/**
 * Mi のボード構造の編集。
 *
 * ボードはフォルダ分けも表示名の変更もしない ―― フラットな一覧にボードを足し、並べ替えて、
 * 使わなくなったボードを消す。足しただけでタスクの無いボードは設定（mi_board_struct）にだけ残り、
 * タスクの追加・編集のボードの選択欄にも出る（sort_mi_board_names_by_config_order）。ボード名は実データ(Mi/MiReKyou のレコード)由来なので
 * ここでは変更しない。編集できるのはボードの説明（MCP へ渡す運用メモ）だけ。
 */
export function useEditMiBoardStructView(options: {
    props: EditMiBoardStructViewProps,
    emits: EditMiBoardStructViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const foldable_struct = ref<ComponentRef | null>(null)
    const add_new_mi_board_struct_element_dialog = ref<ComponentRef | null>(null)
    const edit_mi_board_struct_element_dialog = ref<ComponentRef | null>(null)
    const mi_board_struct_context_menu = ref<ComponentRef | null>(null)
    const confirm_delete_mi_board_struct_dialog = ref<ComponentRef | null>(null)

    // ── State refs ──
    const cloned_application_config: Ref<ApplicationConfig> = ref(props.application_config.clone())

    // ── Watchers ──
    watch(() => props.application_config, () => reload_cloned_application_config())

    // ── Business logic ──
    async function reload_cloned_application_config(): Promise<void> {
        cloned_application_config.value = props.application_config.clone()
        // 実在するボードでノードが無いものを補う。
        // append_all_mi_board は呼ばない ―― load_all で実行済みだし、
        // ダイアログを開くたびに「すべて」を unshift すると並び順が戻ってしまう
        await cloned_application_config.value.append_not_found_mi_boards()
    }

    function show_mi_board_contextmenu(e: MouseEvent, id: string | null): void {
        if (id) {
            mi_board_struct_context_menu.value?.show(e, id)
        }
    }

    function find_mi_board_struct(id: string): MiBoardStructElementData | null {
        let found: MiBoardStructElementData | null = null
        const walk = (board: MiBoardStructElementData): void => {
            if (board.id === id) {
                found = board
                return
            }
            board.children?.forEach(child => {
                if (child) {
                    walk(child)
                }
            })
        }
        walk(cloned_application_config.value.mi_board_struct)
        return found
    }

    function show_edit_mi_board_struct_dialog(id: string): void {
        // ルート自身は update_mi_board_struct の walk（子だけを splice）で差し替わらないので開かない
        if (id === cloned_application_config.value.mi_board_struct.id) {
            return
        }
        const target_struct_object = find_mi_board_struct(id)
        if (!target_struct_object) {
            return
        }
        edit_mi_board_struct_element_dialog.value?.show(target_struct_object)
    }

    // 編集ダイアログが組み直したノードを id 一致で差し替える（他の構造ツリーと同じ形）
    function update_mi_board_struct(mi_board_struct_obj: MiBoardStructElementData): void {
        let walk = (_board: MiBoardStructElementData): boolean => false
        walk = (board: MiBoardStructElementData): boolean => {
            const children = board.children
            if (board.id === mi_board_struct_obj.id) {
                return true
            } else if (children) {
                for (let i = 0; i < children.length; i++) {
                    if (walk(children[i])) {
                        children.splice(i, 1, mi_board_struct_obj)
                        return false
                    }
                }
            }
            return false
        }
        walk(cloned_application_config.value.mi_board_struct)
    }

    async function apply(): Promise<void> {
        emits('requested_apply_mi_board_struct', cloned_application_config.value.mi_board_struct)
        nextTick(() => emits('requested_close_dialog'))
    }

    function show_add_new_mi_board_struct_element_dialog(): void {
        add_new_mi_board_struct_element_dialog.value?.show()
    }

    function add_mi_board_struct_element(mi_board_struct_element: MiBoardStructElementData): void {
        const root = cloned_application_config.value.mi_board_struct
        if (!root.children) {
            root.children = []
        }
        root.children.push(mi_board_struct_element)
    }

    function show_confirm_delete_mi_board_struct_dialog(id: string): void {
        const target_struct_object = find_mi_board_struct(id)
        if (!target_struct_object) {
            return
        }
        confirm_delete_mi_board_struct_dialog.value?.show(target_struct_object)
    }

    function delete_mi_board_struct(id: string): void {
        let walk = (_board: MiBoardStructElementData): boolean => false
        walk = (board: MiBoardStructElementData): boolean => {
            const children = board.children
            if (board.id === id) {
                return true
            } else if (children) {
                for (let i = 0; i < children.length; i++) {
                    if (walk(children[i])) {
                        children.splice(i, 1)
                        return false
                    }
                }
            }
            return false
        }
        walk(cloned_application_config.value.mi_board_struct)
    }

    function move_mi_board_struct_up(id: string): void {
        move_struct_up(cloned_application_config.value.mi_board_struct, id)
    }

    function move_mi_board_struct_down(id: string): void {
        move_struct_down(cloned_application_config.value.mi_board_struct, id)
    }

    // ── Template event handlers ──
    function onDblclickedItem(_e: MouseEvent, id: string | null): void {
        if (id) show_edit_mi_board_struct_dialog(id)
    }

    function onRequestedCloseDialog(): void {
        emits('requested_close_dialog')
    }

    // ── Event relay objects ──
    const errorMessageRelayHandlers = build_error_message_relay(emits)

    // ── Return ──
    return {
        // Template refs
        foldable_struct,
        add_new_mi_board_struct_element_dialog,
        edit_mi_board_struct_element_dialog,
        mi_board_struct_context_menu,
        confirm_delete_mi_board_struct_dialog,

        // State
        cloned_application_config,

        // Business logic
        reload_cloned_application_config,
        show_mi_board_contextmenu,
        show_edit_mi_board_struct_dialog,
        update_mi_board_struct,
        apply,
        show_add_new_mi_board_struct_element_dialog,
        add_mi_board_struct_element,
        show_confirm_delete_mi_board_struct_dialog,
        delete_mi_board_struct,
        move_mi_board_struct_up,
        move_mi_board_struct_down,

        // Template event handlers
        onDblclickedItem,
        onRequestedCloseDialog,

        // Event relay objects
        errorMessageRelayHandlers,
    }
}
