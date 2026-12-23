import { log_unless_aborted } from '@/classes/abort-error'
import { computed, onMounted, ref } from 'vue'
import moment from 'moment'
import { format_duration, format_time_line, to_single_line } from '@/classes/format-date-time'
import type { TimeIsViewProps } from '@/pages/views/time-is-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import type TimeIsContextMenu from '@/pages/views/time-is-context-menu.vue'
import type EndTimeIsPlayingDialog from '@/pages/dialogs/end-time-is-playing-dialog.vue'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'

/**
 * 一覧の行が打刻の区間のどちらの端かを表す文言のキー。出さないときは null。
 *
 * 終了した打刻は、サーバが開始時刻の行（`timeis_start`）と終了時刻の行（`timeis_end`）の
 * 2行で返す（`time_is_repository_sqlite3_impl.go`）。中身が同じなので、ラベルが無いと
 * 「同じ記録が2件に増えた」ように見える。実行中の打刻は開始の1行しか無いので出さない。
 * data_type が `timeis` の画面（詳細ダイアログなど、端を選ばずに Kyou を開いたもの）にも出さない
 */
export function timeis_row_edge_label_key(data_type: string, end_time: Date | null | undefined): string | null {
    if (!end_time) {
        return null
    }
    if (data_type === 'timeis_start') {
        return 'TIMEIS_ROW_START_LABEL'
    }
    if (data_type === 'timeis_end') {
        return 'TIMEIS_ROW_END_LABEL'
    }
    return null
}

export function useTimeIsView(options: {
    props: TimeIsViewProps,
    emits: KyouViewEmits,
    context_menu: ReturnType<typeof ref<InstanceType<typeof TimeIsContextMenu> | null>>,
    end_timeis_playing_dialog: ReturnType<typeof ref<InstanceType<typeof EndTimeIsPlayingDialog> | null>>,
}) {
    const { props, emits, context_menu, end_timeis_playing_dialog } = options

    // ── Lifecycle ──
    // 表示時点で再生中TimeIsを最新化しておき、終了操作時の読み込み待ちをなくす。
    onMounted(async () => {
        const timeis = props.kyou.typed_timeis
        if (!props.show_timeis_playing_end_button || !timeis || timeis.end_time) {
            return
        }
        try {
            await props.kyou.reload_with_typed_datas()
        } catch (err: unknown) {
            // 中断（画面を離れた・後発の検索に差し替わった）は正常なので出さない
            log_unless_aborted(err)
        }
    })

    // ── Computed ──
    const duration = computed(() => {
        const time1 = props.timeis.start_time
        let time2 = props.timeis.end_time

        time2 = time2 ? time2 : moment().toDate()
        const diff = Math.abs(time2.getTime() - time1.getTime())
        return to_single_line(format_duration(diff))
    })

    /** 一覧の行に出す、日時をまとめた1行（Mi の行と同じ形）。実行中の打刻は開始だけになる */
    const time_line = computed(() => format_time_line([
        ['TIMEIS_ROW_START_LABEL', props.kyou.typed_timeis?.start_time],
        ['TIMEIS_ROW_END_LABEL', props.kyou.typed_timeis?.end_time],
    ]))

    const timeis_row_edge_label_key_value = computed(() =>
        timeis_row_edge_label_key(props.kyou.data_type, props.kyou.typed_timeis?.end_time))

    // ── CRUD relay handlers ──
    const crudRelayHandlers = build_kyou_view_relay(emits)

    // ── Methods ──
    function show_context_menu(e: PointerEvent): void {
        if (props.enable_context_menu) {
            context_menu.value?.show(e)
        }
    }

    function show_end_timeis_dialog(): void {
        end_timeis_playing_dialog.value?.show()
    }

    // ── Return ──
    return {
        // State
        duration,
        time_line,
        timeis_row_edge_label_key: timeis_row_edge_label_key_value,

        // Methods
        show_context_menu,
        show_end_timeis_dialog,

        // Event relay objects
        crudRelayHandlers,
    }
}

