import { computed, nextTick, type Ref, ref, watch } from 'vue'
import type { Kyou } from '@/classes/datas/kyou'
import type { SharedMiViewProps } from '@/pages/views/shared-mi-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import type { GkillError } from '@/classes/api/gkill-error'
import type { OpenedRykvDialog, RykvDialogKind, RykvDialogPayload } from '@/pages/views/rykv-dialog-kind'
import { new_reload_batch, refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'
import { remove_kyou_from_list_by_id } from '@/classes/kyou-local-insert'
import type { ComponentRef } from '@/classes/component-ref'
import { log_unless_aborted } from '@/classes/abort-error'

export function useSharedMiView(options: {
    props: SharedMiViewProps,
    emits: KyouViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const kyou_list_view = ref<ComponentRef | null>(null)

    // ── State refs ──
    const match_kyous: Ref<Array<Kyou>> = ref(new Array<Kyou>())
    const focused_time: Ref<Date> = ref(new Date())
    const is_loading: Ref<boolean> = ref(true)
    const focused_kyou: Ref<Kyou | null> = ref(null)
    const opened_dialogs: Ref<Array<OpenedRykvDialog>> = ref([])

    // ── Computed ──
    const kyou_list_view_height = computed(() => props.app_content_height)

    // ── Business logic ──
    // スピナーは finally で必ず消す（use-shared-rykv-view.ts と同じ）。
    // 例外のときに出しっぱなしにすると、読み込み中のまま固まって見える
    async function load_content(): Promise<void> {
        try {
            const get_kyous_req = new GetKyousRequest()
            await props.gkill_api.delete_updated_gkill_caches()
            const res = await props.gkill_api.get_kyous(get_kyous_req)
            const wait_promises = new Array<Promise<Array<GkillError>>>()
            for (let i = 0; i < res.kyous.length; i++) {
                wait_promises.push(res.kyous[i].load_all())
            }
            await Promise.all(wait_promises)
            match_kyous.value = res.kyous
        } finally {
            is_loading.value = false
        }
    }

    async function reload_kyou(kyou: Kyou): Promise<void> {
        // 以前は3ブロックとも load_all の force_attached が無く添付タグを取り直せていなかった。
        // 3ブロックは同じ更新から発生しているので、同じ値を渡して1回の通信にまとめる
        const requested_at = new_reload_batch()
        await refresh_kyou_in_list(match_kyous.value, kyou, {
            requested_at: requested_at,
            replace: (next_list) => { match_kyous.value = next_list },
        })
        if (focused_kyou.value && focused_kyou.value.id === kyou.id) {
            const refreshed = await refresh_kyou(kyou, undefined, requested_at)
            if (refreshed) {
                focused_kyou.value = refreshed
            }
        }
        for (let i = 0; i < opened_dialogs.value.length; i++) {
            if (opened_dialogs.value[i].kyou.id === kyou.id) {
                const refreshed = await refresh_kyou(kyou, undefined, requested_at)
                if (refreshed) {
                    opened_dialogs.value[i] = { ...opened_dialogs.value[i], kyou: refreshed }
                }
            }
        }
    }

    function onDeletedKyou(deleted_kyou: Kyou): void {
        remove_kyou_from_list_by_id(match_kyous.value, deleted_kyou.id)
        if (focused_kyou.value?.id === deleted_kyou.id) {
            focused_kyou.value = null
        }
        emits('deleted_kyou', deleted_kyou)
    }

    function open_rykv_dialog(kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload): void {
        const dialog_id = props.gkill_api.generate_uuid()
        opened_dialogs.value.push({
            id: dialog_id,
            kind,
            kyou: kyou.clone(),
            payload: payload ?? null,
            opened_at: Date.now(),
        })
        // 開いた直後の再取得はしない。アプリ内の編集は updated_kyou / requested_reload_kyou で
        // 行が既に最新化されているので、ここで取り直しても同じ内容を取り直すだけになる。
        // 再取得は id キーの「再取得中」表示を同じ Kyou を出している一覧の行にも出すので、
        // ダイアログを開くたびに親の一覧が読み込み中に見えていた。
        // 別経路（同期スクリプト・他端末）の書き込みは次の検索で取り込む
    }

    function close_rykv_dialog(dialog_id: string): void {
        for (let i = 0; i < opened_dialogs.value.length; i++) {
            if (opened_dialogs.value[i].id === dialog_id) {
                opened_dialogs.value.splice(i, 1)
                break
            }
        }
    }

    // ── Watchers ──
    watch(() => focused_time.value, () => {
        if (!kyou_list_view.value) {
            return
        }
        let target_kyou: Kyou | null = null
        for (let i = 0; i < match_kyous.value.length; i++) {
            const kyou = match_kyous.value[i]
            if (kyou.related_time.getTime() >= focused_time.value.getTime()) {
                target_kyou = kyou
                break
            }
        }
        // 押した日より後の予定が無ければ、一覧の位置を変えない
        if (!target_kyou) {
            return
        }
        kyou_list_view.value.scroll_to_kyou(target_kyou)
    })

    // ── Event relay objects ──
    // ハンドラ一式は必ず build_kyou_view_relay で作る。手書きのオブジェクトリテラルにすると
    // relay-bundle-source-scan.test.ts がハンドラ一式として認識できず、
    // 「v-on と @ で同じイベントを二重に登録する」のを検出できない
    const crudRelayHandlers = build_kyou_view_relay(emits, {
        deleted_kyou: (kyou: Kyou) => onDeletedKyou(kyou),
        requested_reload_kyou: (kyou: Kyou) => reload_kyou(kyou),
        requested_open_rykv_dialog: (kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload) => open_rykv_dialog(kind, kyou, payload),
        // 共有ページは検索条件を持たないので一覧の再取得はしない
        requested_reload_list: () => { },
    })

    const rykvDialogHandlers = {
        ...crudRelayHandlers,
        focused_kyou: (kyou: Kyou) => { focused_kyou.value = kyou },
        clicked_kyou: (kyou: Kyou) => { focused_kyou.value = kyou },
        closed: (dialog_id: string) => close_rykv_dialog(dialog_id),
    }

    // ── Init ──
    nextTick(() => { void load_content().catch(log_unless_aborted) })

    // ── Return ──
    return {
        // Template refs
        kyou_list_view,

        // State
        match_kyous,
        focused_time,
        is_loading,
        focused_kyou,
        opened_dialogs,

        // Computed
        kyou_list_view_height,

        // Business logic
        load_content,
        reload_kyou,
        onDeletedKyou,
        open_rykv_dialog,
        close_rykv_dialog,

        // Event relay objects
        crudRelayHandlers,
        rykvDialogHandlers,
    }
}
