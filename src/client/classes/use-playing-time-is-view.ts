import { log_unless_aborted } from '@/classes/abort-error'
import { computed, nextTick, type Ref, ref, watch } from 'vue'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { Kyou } from '@/classes/datas/kyou'
import type { PlayingTimeIsViewProps } from '@/pages/views/playing-time-is-view-props'
import type { PlayingTimeIsViewEmits } from '@/pages/views/playing-time-is-view-emits'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import generate_get_playing_timeis_kyous_query from '@/classes/api/generate-get-playing-timeis-kyous-query'
import moment from 'moment'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { Tag } from '@/classes/datas/tag'
import { is_in_similar_kyous_column_view } from '@/classes/similar-kyous-column'
import type { OpenedRykvDialog, RykvDialogKind, RykvDialogPayload } from '@/pages/views/rykv-dialog-kind'
import { useScopedEnterForKFTL } from '@/classes/use-scoped-enter-for-kftl'
import { useScopedCtrlVForClipboard } from '@/classes/use-scoped-ctrl-v-for-clipboard'
import { new_reload_batch, refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import type { KyouChange } from '@/classes/kyou-change-bus'
import { useKyouChangeSubscriber } from '@/classes/use-kyou-change-subscriber'
import type { ComponentRef } from '@/classes/component-ref'
import { remove_kyou_from_list_by_id, to_refreshed_row } from '@/classes/kyou-local-insert'
import type { Text } from '@/classes/datas/text'
import type { Notification } from '@/classes/datas/notification'

export function usePlayingTimeIsView(options: {
    props: PlayingTimeIsViewProps,
    emits: PlayingTimeIsViewEmits,
}) {
    const { props, emits } = options
    const is_in_column_view = is_in_similar_kyous_column_view()

    // ── Template refs ──
    const playing_timeis_root = ref<HTMLElement | null>(null)
    const add_mi_dialog = ref<ComponentRef | null>(null)
    const add_nlog_dialog = ref<ComponentRef | null>(null)
    const add_lantana_dialog = ref<ComponentRef | null>(null)
    const add_timeis_dialog = ref<ComponentRef | null>(null)
    const add_urlog_dialog = ref<ComponentRef | null>(null)
    const kftl_dialog = ref<ComponentRef | null>(null)
    const add_kc_dialog = ref<ComponentRef | null>(null)
    const mkfl_dialog = ref<ComponentRef | null>(null)
    const upload_file_dialog = ref<ComponentRef | null>(null)
    const save_clipboard_to_file_dialog = ref<ComponentRef | null>(null)
    // 実行中(playing)の一覧は1つだけ。rykv / mi と違って列を持たない
    const kyou_list_views = ref<ComponentRef | null>(null)

    // ── State refs ──
    const enable_context_menu = ref(true)
    const enable_dialog = ref(true)
    const opened_dialogs: Ref<Array<OpenedRykvDialog>> = ref([])

    const query: Ref<FindKyouQuery> = ref(new FindKyouQuery())
    const match_kyous_list: Ref<Array<Kyou>> = ref(new Array<Kyou>())
    const focused_kyous_list: Ref<Array<Kyou>> = ref(new Array<Kyou>())
    const focused_kyou: Ref<Kyou | null> = ref(null)
    const focused_time: Ref<Date> = ref(moment().toDate())
    const last_added_request_time: Ref<Date | null> = ref(null)
    const is_loading = ref(false)
    // 初回の検索が終わったか。E2Eの準備完了の判定にだけ使う。
    // is_loading は検索が始まるまで false なので、これが無いと「まだ何も出ていない」を
    // 「準備できた」と読み違える
    const has_searched_once = ref(false)
    const skip_search_this_tick = ref(false)
    const abort_controller: Ref<AbortController> = ref(new AbortController())
    /** 検索中に頼まれた一覧の取り直し。何度頼まれても、検索が終わってから1回だけ行う */
    let reload_after_search: { update_cache: boolean } | null = null

    // ── Computed ──
    const kyou_list_view_height = computed(() => props.app_content_height)
    const is_view_ready = computed(() => has_searched_once.value && !is_loading.value)
    const timeis_kyou_list_view_width = computed(() => {
        const app_content_width = props.app_content_width
        if ((typeof app_content_width) !== "number") {
            return app_content_width
        }
        return app_content_width.valueOf() - 8/* --gkill-scrollbar-size */
    })

    // ── Watchers ──
    if (props.application_config.is_loaded) {
        nextTick(() => {
            search(false)
        })
    }

    watch(() => props.application_config.is_loaded, () => {
        nextTick(async () => {
            await nextTick(async () => {
                const kyou_list_view = kyou_list_views.value
                if (!kyou_list_view) {
                    return
                }
                kyou_list_view.set_loading(true)
                return nextTick(() => { }) // loading表記切り替え待ち
            })
            search(false)
        })
    })

    watch(() => focused_time.value, () => {
        if (!kyou_list_views.value) {
            return
        }
        kyou_list_views.value.scroll_to_time(focused_time.value)
    })

    // ── Business logic ──
    /**
     * 一覧から取り除くだけ。**emit を含めないこと** ―― ポート(rudbeckia)の
     * 変更通知はこの関数を直接呼ぶので、ここで emit するとホストが再 publish して
     * 通知のやり取りが無限に続く
     */
    function apply_deleted_kyou(deleted_kyou: Kyou): void {
        remove_kyou_from_list_by_id(match_kyous_list.value, deleted_kyou.id)
        remove_kyou_from_list_by_id(focused_kyous_list.value, deleted_kyou.id)
        if (focused_kyou.value?.id === deleted_kyou.id) {
            focused_kyou.value = null
        }
    }

    function onDeletedKyou(deleted_kyou: Kyou): void {
        apply_deleted_kyou(deleted_kyou)
        emits('deleted_kyou', deleted_kyou)
    }

    /**
     * @param requested_at_arg 再取得を1回にまとめるためのキー。ポートの変更通知から呼ぶときは
     *   **発生元が作った値**を渡す
     */
    async function reload_kyou(kyou: Kyou, requested_at_arg?: number): Promise<void> {
        // 以前は3ブロックとも load_all の force_attached が無く添付タグを取り直せていなかった。
        // focused の分岐だけ reload(false) になっていて「更新後の最新版を取る」意図とも
        // 食い違っていたが、共通関数にまとめて reload(true) にそろえた
        // 3ブロックは同じ更新から発生しているので、同じ値を渡して1回の通信にまとめる
        const requested_at = requested_at_arg ?? new_reload_batch()
        await refresh_kyou_in_list(match_kyous_list.value, kyou, {
            requested_at: requested_at,
            replace: (next_list) => { match_kyous_list.value = next_list },
        })
        if (focused_kyou.value && focused_kyou.value.id === kyou.id) {
            const previous = focused_kyou.value
            const refreshed = await refresh_kyou(kyou, undefined, requested_at)
            // 待っている間に別の記録を選んでいたら、選んだほうを上書きしない
            if (refreshed && focused_kyou.value?.id === kyou.id) {
                focused_kyou.value = to_refreshed_row(refreshed, previous)
            }
        }
        const target_dialogs = opened_dialogs.value.filter(dialog => dialog.kyou.id === kyou.id)
        for (const target_dialog of target_dialogs) {
            const refreshed = await refresh_kyou(kyou, undefined, requested_at)
            // 待っている間にダイアログの開閉で並びが変わりうるので、書き戻し先はIDで取り直す
            const current_index = opened_dialogs.value.findIndex(dialog => dialog.id === target_dialog.id)
            if (!refreshed || current_index === -1) {
                continue
            }
            opened_dialogs.value[current_index] = {
                ...opened_dialogs.value[current_index],
                kyou: to_refreshed_row(refreshed, target_dialog.kyou),
            }
        }
    }

    async function search(update_cache: boolean): Promise<void> {
        if (is_loading.value) {
            return
        }
        is_loading.value = true
        // 検索する。Tickでまとめる
        query.value = generate_get_playing_timeis_kyous_query(last_added_request_time.value)
        try {
            if (abort_controller.value) {
                abort_controller.value.abort()
                abort_controller.value = new AbortController()
            }

            if (match_kyous_list.value) {
                match_kyous_list.value.splice(0)
            }

            match_kyous_list.value.splice(0)
            focused_kyous_list.value.splice(0)

            await nextTick(async () => {
                const kyou_list_view = kyou_list_views.value
                if (!kyou_list_view) {
                    return
                }
                kyou_list_view.set_loading(true)
                return nextTick(() => { }) // loading表記切り替え待ち
            })

            const req = new GetKyousRequest()
            abort_controller.value = req.abort_controller
            req.query = query.value.clone()
            req.query.parse_words_and_not_words()
            if (update_cache) {
                req.query.update_cache = true
            }

            await props.gkill_api.delete_updated_gkill_caches()
            const res = await props.gkill_api.get_kyous(req)
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return
            }
            if (res.messages && res.messages.length !== 0) {
                emits('received_messages', res.messages)
            }
            match_kyous_list.value.push(...res.kyous)
            focused_kyous_list.value.push(...res.kyous)

            const kyou_list_view = kyou_list_views.value
            if (kyou_list_view) {
                kyou_list_view.scroll_to(1)
            }
            await nextTick(() => {
                const kyou_list_view = kyou_list_views.value
                if (!kyou_list_view) {
                    return
                }
                kyou_list_view.scroll_to(0)
                kyou_list_view.set_loading(false)
                skip_search_this_tick.value = false
            })
        } catch (err: unknown) {
            // 中断（画面を離れた・後発の検索に差し替わった）は正常なので出さない
            log_unless_aborted(err)
        } finally {
            is_loading.value = false
            has_searched_once.value = true
        }
        if (reload_after_search) {
            const update_cache_again = reload_after_search.update_cache
            reload_after_search = null
            await reload_list(update_cache_again)
        }
    }

    async function reload_list(update_cache: boolean): Promise<void> {
        if (is_loading.value) {
            // 実行中の検索は、記録の追加・更新より前の内容を返すかもしれない。終わってからもう一度探す
            reload_after_search = { update_cache: update_cache || (reload_after_search?.update_cache ?? false) }
            return
        }
        // nextTickでまとめる
        match_kyous_list.value.splice(0)

        await search(update_cache)
        if (!kyou_list_views.value) {
            return
        }
        kyou_list_views.value.scroll_to(0)
    }

    function set_last_added_request_time(time: Date): void {
        last_added_request_time.value = time
    }

    function open_rykv_dialog(kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload): void {
        if (kind === 'similar_kyous' && is_in_column_view) {
            // ライフログビューから開いた打刻メモ帳の中。右端の列で開いてもらう
            emits('requested_open_rykv_dialog', kind, kyou)
            return
        }
        opened_dialogs.value.push({
            id: props.gkill_api.generate_uuid(),
            kind,
            kyou: kyou.clone(),
            payload: payload ?? null,
            opened_at: Date.now(),
        })
    }

    function close_rykv_dialog(dialog_id: string): void {
        for (let i = 0; i < opened_dialogs.value.length; i++) {
            if (opened_dialogs.value[i].id === dialog_id) {
                opened_dialogs.value.splice(i, 1)
                break
            }
        }
    }


    // ── 画面間の変更通知 ──
    function publish_kyou_change(change: KyouChange, requested_at: number): void {
        const channel = props.kyou_change_channel
        if (!channel) {
            return
        }
        channel.bus.publish(channel.origin_id, change, requested_at)
    }

    // 実行中は1件だけ挿入する処理を持たないので、追加のときは一覧を取り直す
    useKyouChangeSubscriber(() => props.kyou_change_channel, {
        apply_registered: () => { void reload_list(false) },
        apply_reload: (kyou, requested_at) => { void reload_kyou(kyou, requested_at) },
        apply_deleted: (kyou) => apply_deleted_kyou(kyou),
        apply_reload_list: () => { void reload_list(false) },
    })

    // ── Enter key → KFTL dialog ──
    // window にキャプチャで登録するので、打刻メモ帳ダイアログやポート(rudbeckia)の中で
    // 描かれているときは登録しない（ホスト側のぶんと二重になる）
    const enable_enter_shortcut = computed(() => !props.is_hosted_in_dialog)
    useScopedEnterForKFTL(playing_timeis_root, show_kftl_dialog, enable_enter_shortcut)
    useScopedCtrlVForClipboard(playing_timeis_root, show_save_clipboard_to_file_dialog, enable_enter_shortcut)

    // ── Dialog show methods ──
    function show_kftl_dialog(): void {
        kftl_dialog.value?.show()
    }

    function show_add_kc_dialog(): void {
        add_kc_dialog.value?.show()
    }

    function show_mkfl_dialog(): void {
        mkfl_dialog.value?.show()
    }

    function show_timeis_dialog(): void {
        add_timeis_dialog.value?.show()
    }

    function show_mi_dialog(): void {
        add_mi_dialog.value?.show()
    }

    function show_nlog_dialog(): void {
        add_nlog_dialog.value?.show()
    }

    function show_lantana_dialog(): void {
        add_lantana_dialog.value?.show()
    }

    function show_urlog_dialog(): void {
        add_urlog_dialog.value?.show()
    }

    function show_upload_file_dialog(): void {
        upload_file_dialog.value?.show()
    }

    function show_save_clipboard_to_file_dialog(): void {
        save_clipboard_to_file_dialog.value?.show()
    }

    function floating_action_button_style() {
        return {
            'bottom': '60px',
            'right': '10px',
            'height': '50px',
            'width': '50px'
        }
    }

    // ── Event relay objects ──
    // Note: this view uses reload_list(false) for registered/updated_kyou, NOT reload_kyou
    const crudRelayHandlers = {
        'deleted_kyou': (kyou: Kyou) => { onDeletedKyou(kyou); publish_kyou_change({ kind: 'deleted', kyou: kyou }, new_reload_batch()) },
        'deleted_tag': (tag: Tag) => emits('deleted_tag', tag),
        'deleted_text': (text: Text) => emits('deleted_text', text),
        'deleted_notification': (notification: Notification) => emits('deleted_notification', notification),
        'registered_kyou': (kyou: Kyou) => { reload_list(false); emits('registered_kyou', kyou); publish_kyou_change({ kind: 'registered', kyou: kyou }, new_reload_batch()) },
        'registered_tag': (tag: Tag) => emits('registered_tag', tag),
        'registered_text': (text: Text) => emits('registered_text', text),
        'registered_notification': (notification: Notification) => emits('registered_notification', notification),
        'updated_kyou': (kyou: Kyou) => { reload_list(false); emits('updated_kyou', kyou); publish_kyou_change({ kind: 'reload', kyou: kyou }, new_reload_batch()) },
        'updated_tag': (tag: Tag) => emits('updated_tag', tag),
        'updated_text': (text: Text) => emits('updated_text', text),
        'updated_notification': (notification: Notification) => emits('updated_notification', notification),
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
    }

    const reloadListRequestHandlers = {
        'requested_reload_kyou': () => reload_list(false),
        'requested_reload_list': () => reload_list(false),
    }

    const dialogReloadRequestHandlers = {
        'requested_reload_kyou': (kyou: Kyou) => {
            const requested_at = new_reload_batch()
            void reload_kyou(kyou, requested_at)
            publish_kyou_change({ kind: 'reload', kyou: kyou }, requested_at)
        },
        'requested_reload_list': () => {
            void reload_list(false)
            publish_kyou_change({ kind: 'reload_list' }, new_reload_batch())
        },
    }

    const rykvDialogRelayHandlers = {
        'requested_open_rykv_dialog': (kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload) => open_rykv_dialog(kind, kyou, payload),
    }

    // ── Return ──
    return {
        // Template refs
        playing_timeis_root,
        add_mi_dialog,
        add_nlog_dialog,
        add_lantana_dialog,
        add_timeis_dialog,
        add_urlog_dialog,
        kftl_dialog,
        add_kc_dialog,
        mkfl_dialog,
        upload_file_dialog,
        save_clipboard_to_file_dialog,
        kyou_list_views,

        // State
        enable_context_menu,
        enable_dialog,
        opened_dialogs,
        query,
        match_kyous_list,
        focused_kyou,
        is_loading,
        is_view_ready,

        // Computed
        kyou_list_view_height,
        timeis_kyou_list_view_width,

        // Business logic
        reload_list,
        search,
        set_last_added_request_time,
        open_rykv_dialog,
        close_rykv_dialog,

        // Dialog show methods
        show_kftl_dialog,
        show_mkfl_dialog,
        show_add_kc_dialog,
        show_urlog_dialog,
        show_timeis_dialog,
        show_mi_dialog,
        show_nlog_dialog,
        show_lantana_dialog,
        show_upload_file_dialog,
        show_save_clipboard_to_file_dialog,
        floating_action_button_style,

        // Event relay objects
        crudRelayHandlers,
        reloadListRequestHandlers,
        dialogReloadRequestHandlers,
        rykvDialogRelayHandlers,
    }
}
