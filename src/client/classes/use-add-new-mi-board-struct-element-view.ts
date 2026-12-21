import { i18n } from '@/i18n'
import { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'
import { type Ref, ref } from 'vue'
import type { AddNewMiBoardStructElementViewEmits } from '@/pages/views/add-new-mi-board-struct-element-view-emits'
import type { AddNewMiBoardStructElementViewProps } from '@/pages/views/add-new-mi-board-struct-element-view-props'
import { GkillError } from '@/classes/api/gkill-error'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import { board_exists_in_mi_board_struct } from '@/classes/mi-board-struct'

export function useAddNewMiBoardStructElementView(options: {
    props: AddNewMiBoardStructElementViewProps,
    emits: AddNewMiBoardStructElementViewEmits,
}) {
    const { props, emits } = options

    // ── State refs ──
    const board_name: Ref<string> = ref("")
    const description: Ref<string> = ref("")

    // ── Business logic ──
    function emit_error(error_code: GkillErrorCodes, error_message: string): void {
        const error = new GkillError()
        error.error_code = error_code
        error.error_message = error_message
        emits('received_errors', [error])
    }

    function emits_board_name(): void {
        const name = board_name.value.trim()
        if (name === "") {
            emit_error(GkillErrorCodes.mi_board_struct_name_is_blank, i18n.global.t("MI_BOARD_NAME_IS_BLANK_MESSAGE"))
            return
        }
        // 同じ名前のボードが2つあると、並び順と説明をどちらから取るか決まらない
        if (board_exists_in_mi_board_struct(name, props.application_config.mi_board_struct)) {
            emit_error(GkillErrorCodes.mi_board_struct_already_exists, i18n.global.t("MI_BOARD_ALREADY_EXISTS_MESSAGE"))
            return
        }

        const mi_board_struct_element = new MiBoardStructElementData()
        mi_board_struct_element.id = props.gkill_api.generate_uuid()
        mi_board_struct_element.is_dir = false
        mi_board_struct_element.check_when_inited = true
        mi_board_struct_element.is_checked = true
        mi_board_struct_element.description = description.value
        mi_board_struct_element.children = null
        mi_board_struct_element.key = name
        mi_board_struct_element.board_name = name
        mi_board_struct_element.name = name
        emits('requested_add_mi_board_struct_element', mi_board_struct_element)
        emits('requested_close_dialog')
    }

    function reset_board_name(): void {
        board_name.value = ""
        description.value = ""
    }

    // ── Return ──
    return {
        // State
        board_name,
        description,

        // Business logic
        emits_board_name,
        reset_board_name,
    }
}
