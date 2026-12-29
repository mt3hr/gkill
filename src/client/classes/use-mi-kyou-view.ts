import { i18n } from '@/i18n'
import { computed, type Ref, ref, watch } from 'vue'
import type { Kyou } from '@/classes/datas/kyou'
import type { Mi } from '@/classes/datas/mi'
import type { MiKyouViewProps } from '@/pages/views/mi-kyou-view-props'
import { GkillError } from '@/classes/api/gkill-error'
import { UpdateMiRequest } from '@/classes/api/req_res/update-mi-request'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import type { ComponentRef } from '@/classes/component-ref'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { format_time_line } from '@/classes/format-date-time'
import { useDeviceKind } from '@/classes/use-device-kind'
import { keep_click_default } from '@/classes/click-default-action'
import { newer_task_version, next_update_time } from '@/classes/task-check-version'

export function useMiKyouView(options: {
    props: MiKyouViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const context_menu = ref<ComponentRef | null>(null)

    // ドラッグ&ドロップはPCでのみ有効にする。
    // タブレット・スマートフォンでは長押しでcontextmenuイベントを発火させるため。
    const { is_pc } = useDeviceKind()
    const effective_draggable = computed(() => is_pc.value && (props.draggable ?? false))

    // ── Computed ──
    /** 一覧の行に出す、日時をまとめた1行。幅が足りないと後ろから切れるので、見落とすと困る期限を先にする */
    const time_line = computed(() => {
        const mi = props.kyou.typed_mi
        if (!mi) {
            return ''
        }
        return format_time_line([
            ['MI_ROW_LIMIT_LABEL', mi.limit_time],
            ['MI_ROW_START_LABEL', mi.estimate_start_time],
            ['MI_ROW_END_LABEL', mi.estimate_end_time],
        ])
    })

    // ── State refs ──
    const is_requested_submit = ref(false)
    const cloned_kyou: Ref<Kyou> = ref(props.kyou.clone())
    const is_checked_mi: Ref<boolean> = ref(props.kyou.typed_mi ? props.kyou.typed_mi.is_checked : false)
    // このチェックボックスで最後に保存した内容。一覧の取り直しが届くまでは props より新しい
    let saved_mi: Mi | null = null

    // ── Watchers ──
    watch(() => props.kyou, async (kyou, old_kyou) => {
        await load_cloned_kyou()
        // 保存中に届くのは前の保存の取り直しなので、切り替えた表示を古い値で上書きしない
        if (is_requested_submit.value && kyou.id === old_kyou.id) {
            return
        }
        is_checked_mi.value = saved_is_checked(cloned_kyou.value.typed_mi)
    })

    // ── Business logic ──
    /** 分かっている中でいちばん新しい保存済みの値 */
    function saved_is_checked(mi: Mi | null): boolean {
        return mi ? newer_task_version(mi, saved_mi).is_checked : false
    }

    async function load_cloned_kyou() {
        const kyou = props.kyou.clone()
        await kyou.load_typed_datas()
        cloned_kyou.value = kyou
    }

    function show_context_menu(e: PointerEvent): void {
        if (props.enable_context_menu) {
            context_menu.value?.show(e)
        }
    }

    // 一覧上のチェックはそのままサーバ更新に繋がる。連打で同じ更新が重なるのを防ぐ
    async function clicked_mi_check(e: Event): Promise<void> {
        // 親に止められると、input の checked だけが押す前の値へ戻る。何もしない場合も含めて最初に呼ぶ
        keep_click_default(e)
        // 読み取り専用表示だったら何もしない
        if (props.is_readonly_mi_check) {
            return
        }
        if (is_requested_submit.value) {
            return
        }
        is_requested_submit.value = true
        let is_failed = true
        try {
            is_failed = !await update_mi_check()
        } finally {
            // 保存できていないのに、完了した（完了を取り消した）ように見せない。例外のときも戻す
            if (is_failed) {
                is_checked_mi.value = saved_is_checked(props.kyou.typed_mi)
            }
            is_requested_submit.value = false
        }
    }

    /** 表示を切り替えて保存する。保存できず、表示を元へ戻す必要があるときに false を返す */
    async function update_mi_check(): Promise<boolean> {
        is_checked_mi.value = !is_checked_mi.value

        cloned_kyou.value = props.kyou.clone()
        await cloned_kyou.value.load_typed_datas()

        // データがちゃんとあるか確認。なければエラーメッセージを出力する
        const loaded_mi = cloned_kyou.value.typed_mi
        if (!loaded_mi) {
            const error = new GkillError()
            error.error_code = GkillErrorCodes.client_mi_is_null
            error.error_message = i18n.global.t("CLIENT_MI_IS_NULL_MESSAGE")
            const errors = new Array<GkillError>()
            errors.push(error)
            emits('received_errors', errors)
            return false
        }

        const mi = newer_task_version(loaded_mi, saved_mi)
        // 更新がなかったらエラーメッセージを出力する。切り替えた後の表示が保存済みの値と同じなので、戻さない
        if (mi.is_checked === is_checked_mi.value) {
            const error = new GkillError()
            error.error_code = GkillErrorCodes.mi_is_no_update
            error.error_message = i18n.global.t("MI_IS_NO_UPDATE_MESSAGE")
            const errors = new Array<GkillError>()
            errors.push(error)
            emits('received_errors', errors)
            return true
        }

        // 更新後mi情報を用意する
        const updated_mi = mi.clone()
        updated_mi.is_checked = is_checked_mi.value
        updated_mi.update_app = "gkill"
        updated_mi.update_device = props.application_config.device
        updated_mi.update_time = next_update_time(mi.update_time)
        updated_mi.update_user = props.application_config.user_id

        // 更新リクエストを送る
        await delete_gkill_kyou_cache(updated_mi.id)
        const req = new UpdateMiRequest()
        req.mi = updated_mi
        req.want_response_kyou = true

        const res = await props.gkill_api.update_mi(req)
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return false
        }
        saved_mi = updated_mi
        if (res.messages && res.messages.length !== 0) {
            emits('received_messages', res.messages)
        }
        emits('requested_reload_kyou', props.kyou)
        return true
    }

    function onDragStart(e: DragEvent) {
        e.dataTransfer!.setData("gkill_mi", JSON.stringify(props.kyou.typed_mi))
    }

    // ── Event relay objects ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Return ──
    return {
        // Template refs
        context_menu,

        // State
        cloned_kyou,
        is_requested_submit,
        is_checked_mi,
        effective_draggable,
        time_line,

        // Business logic
        show_context_menu,
        clicked_mi_check,
        onDragStart,

        // Event relay objects
        crudRelayHandlers,
    }
}

