// 編集前に読む: .claude/skills/gkill-client-columns/SKILL.md（この領域で必ず守る条件の定義元。記録ビューの節）
// 設計と却下案: documents/adr/0423-simple-record-view-is-a-separate-implementation.md
'use strict'

import { computed, nextTick, onUnmounted, ref, watch, type Ref } from 'vue'
import { tag_exists_in_tag_struct } from '@/classes/tag-struct'
import type { Kyou } from '@/classes/datas/kyou'
import type { Tag } from '@/classes/datas/tag'
// 中継ハンドラ一式が扱うのは gkill のデータクラス。import し忘れると DOM のグローバルを指す
import type { Text } from '@/classes/datas/text'
import type { Notification } from '@/classes/datas/notification'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { ComponentRef } from '@/classes/component-ref'
import type { OpenedRykvDialog, RykvDialogKind, RykvDialogPayload } from '@/pages/views/rykv-dialog-kind'
import type { SimpleRecordViewProps } from '@/pages/views/simple-record-view-props'
import type { SimpleRecordViewEmits } from '@/pages/views/simple-record-view-emits'
import { build_kyou_dialog_host_handlers } from '@/classes/kyou-view-relay'
import { new_reload_batch, refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import { remove_kyou_from_list_by_id, to_refreshed_row } from '@/classes/kyou-local-insert'
import { useRegisteredKyouLocalInsert } from '@/classes/use-registered-kyou-local-insert'
import { useScopedEnterForKFTL } from '@/classes/use-scoped-enter-for-kftl'
import { useScopedCtrlVForClipboard } from '@/classes/use-scoped-ctrl-v-for-clipboard'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import { log_unless_aborted } from '@/classes/abort-error'
import { take_reload_needed_messages } from '@/classes/reload-needed-notice'
import { build_simple_record_view_query, new_simple_record_view_condition, type SimpleRecordViewCondition } from '@/classes/simple-record-view-query'

/**
 * 記録ビュー（simple_record_view）の本体。
 *
 * **rykv の列の処理（`use-rykv-columns.ts`）を使わない別実装**（ADR-0423）。列は1本だけで、
 * 検索条件はサイドバー（ワード・記録分類・タグ）から毎回組み立てて保存しない。共有ページと同じく、
 * 列の ID の発行・列状態の localStorage・サイドバーとの props 同期を持たない。
 *
 * 列の処理が守っている決まりのうち、ここに必要なものは自分で守っている:
 * - **新しい検索を始めたら古い検索を捨てる。** 世代番号（`search_seq`）が合わない結果は書き戻さず、
 *   実行中の取得は中断する。捨てないと、後から押した条件の結果を先に押した条件の結果が上書きする
 * - **ApplicationConfig を読み終えてから検索する。** 元になる条件（保管場所・強制的に隠すタグ）を設定から
 *   作るので、読む前に検索するとエラーも出ずにそれらが抜ける（ADR-0407 と同じ理由）
 * - **追加した記録は再検索せずに挿入する。** `useRegisteredKyouLocalInsert` を「列1本の配列」で使う。
 *   判定の規則（`kyou-local-insert.ts`）は rykv と共有。ワードで絞っているときなど判定できないときも
 *   取り直さず、再読込を促す通知を出す（ADR-0424。rykv と同じ）
 * - **一覧の配列は差し替えず in-place で直す**（`refresh_kyou_in_list` のデフォルト）。KyouListView が
 *   `match_kyous_list[0]` を見ているので、差し替えると開いている行の更新が反映されない
 *
 * rykv の列の処理に入った修正は、ここへは自動では届かない。列の側を直したら、ここに同じ不具合が無いかを確かめること。
 */
export function useSimpleRecordView(options: {
    props: SimpleRecordViewProps,
    emits: SimpleRecordViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const query_sidebar = ref<ComponentRef | null>(null)
    const simple_record_view_root = ref<HTMLElement | null>(null)
    const kyou_list_view = ref<ComponentRef | null>(null)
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
    const help_dialog = ref<ComponentRef | null>(null)
    const kyou_count_calendar_area = ref<HTMLElement | null>(null)

    // ── State refs ──
    // この1列を見分けるための ID。作るときに1回だけ発行し、以後変えない（検索のたびに作り直すと1件だけの挿入の対象の列が分からなくなる）
    const query_id = props.gkill_api.generate_uuid()
    const initial_query = new FindKyouQuery()
    initial_query.query_id = query_id
    // useRegisteredKyouLocalInsert が「列の配列」を受け取る作りなので、1本でも配列で持つ
    const querys: Ref<Array<FindKyouQuery>> = ref([initial_query])
    const match_kyous_list: Ref<Array<Array<Kyou>>> = ref([[]])
    const condition: Ref<SimpleRecordViewCondition> = ref(new_simple_record_view_condition())
    const opened_dialogs: Ref<Array<OpenedRykvDialog>> = ref([])
    const is_loading: Ref<boolean> = ref(true)
    const is_searching: Ref<boolean> = ref(false)
    const inited: Ref<boolean> = ref(false)
    // null = まだ決めていない。設定を読んだ時点の幅で、PC なら開き・スマホなら閉じる
    const drawer: Ref<boolean | null> = ref(null)
    // アプリバーのカレンダー（rykv と同じ件数カレンダー部品。デフォルトはカレンダー表示）
    const is_show_kyou_count_calendar: Ref<boolean> = ref(false)

    let search_seq = 0
    let current_abort_controller: AbortController | null = null
    let is_unmounted = false

    // ── Computed ──
    // rykv と同じしきい値（use-rykv-columns.ts）。幅が変わったら計算し直すよう computed
    const drawer_mode_is_mobile = computed<boolean>(() => !(props.app_content_width.valueOf() >= 760))
    const sidebar_width = 318
    const list_width = computed<number>(() => {
        // スマホの幅では一覧とカレンダーを横に並べて1枚ずつ送る（rykv と同じ scroll-snap）ので、一覧は画面幅いっぱい
        if (drawer_mode_is_mobile.value) {
            return Math.max(280, props.app_content_width.valueOf())
        }
        const side = drawer.value ? sidebar_width : 0
        return Math.max(280, Math.min(props.app_content_width.valueOf() - side, 720))
    })
    const list_height = computed<number>(() => props.app_content_height.valueOf())
    const app_content_height_px = computed<string>(() => `${props.app_content_height.valueOf()}px`)
    // 「操作してよい状態」を E2E が待つための信号。画面の表示/非表示には使わない
    const is_view_ready = computed<boolean>(() => inited.value && !is_searching.value)

    // ── Business logic ──
    // update_cache はサイドバーの「検索」の長押し（rykv と同じく、キャッシュを更新して検索）
    async function search(update_cache: boolean = false): Promise<void> {
        if (!props.application_config.is_loaded || is_unmounted) {
            return
        }
        const my_seq = ++search_seq
        const is_current = () => my_seq === search_seq && !is_unmounted
        current_abort_controller?.abort()
        current_abort_controller = null

        const next_query = build_simple_record_view_query(props.application_config, condition.value, query_id)
        querys.value[0] = next_query
        match_kyous_list.value[0] = []
        is_searching.value = true
        await nextTick()
        kyou_list_view.value?.set_loading(true)
        try {
            if (update_cache) {
                await delete_gkill_kyou_cache(null)
            } else {
                await props.gkill_api.delete_updated_gkill_caches()
            }
            if (!is_current()) {
                return
            }
            const req = new GetKyousRequest()
            req.query = next_query.clone()
            if (update_cache) {
                req.query.update_cache = true
            }
            current_abort_controller = req.abort_controller
            const res = await props.gkill_api.get_kyous(req)
            if (!is_current()) {
                return
            }
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return
            }
            if (res.messages && res.messages.length !== 0) {
                emits('received_messages', res.messages)
            }
            match_kyous_list.value[0] = res.kyous
            await nextTick()
            kyou_list_view.value?.scroll_to(0)
        } catch (err: unknown) {
            // 中断（後発の検索に差し替わった・画面を離れた）は正常なので出さない
            log_unless_aborted(err)
        } finally {
            // 後から別の検索が始まっていたら、自分では検索中の表示を消さない。最新の検索だけが消す
            if (my_seq === search_seq) {
                is_searching.value = false
                kyou_list_view.value?.set_loading(false)
            }
        }
    }

    function onRequestedSearch(next_condition: SimpleRecordViewCondition, update_cache: boolean): void {
        condition.value = next_condition
        void search(update_cache)
    }

    /**
     * その場で作られたタグを、いまのタグの条件へ足す（rykv / mi の use-registered-tag-column-filter.ts と同じ理由）。
     * 足さないと、「タグ」で絞っているときに、新しいタグを付けて追加した記録が一覧に出ない。
     * **親へ emit する前に、同期で呼ぶこと**（親がタグツリーへ足したあとでは、新しいタグだったことが分からない）
     */
    function add_new_tag_names(tag_names: ReadonlyArray<string>): void {
        const new_tag_names = Array.from(new Set(tag_names)).filter(tag_name =>
            tag_name !== '' && !tag_exists_in_tag_struct(tag_name, props.application_config.tag_struct) && !condition.value.tags.includes(tag_name))
        if (new_tag_names.length === 0) {
            return
        }
        query_sidebar.value?.add_checked_tags(new_tag_names)
        // 何も選んでいないのは「タグで絞らない」の意味。足すと、次の検索からそのタグだけに絞られる
        if (condition.value.tags.length === 0) {
            return
        }
        condition.value = { ...condition.value, tags: condition.value.tags.concat(new_tag_names) }
        // tags が null（絞っていない）なら足さない。追加した記録は元から一覧に出る
        const tags = querys.value[0].tags
        if (tags !== null) {
            const next_query = querys.value[0].clone()
            next_query.tags = tags.concat(new_tag_names)
            querys.value[0] = next_query
        }
    }

    // 追加した記録をその場で挿入できなかったとき、再読込を促す。**再検索しない**（ADR-0424）
    function notify_reload_needed(): void {
        const messages = take_reload_needed_messages()
        if (messages.length !== 0) {
            emits('received_messages', messages)
        }
    }

    const { onRegisteredKyou } = useRegisteredKyouLocalInsert({
        querys,
        match_kyous_list,
        // 判定できない条件（ワード）のときも取り直さない。列は1本なので query_id は見なくてよい
        onReloadNeeded: () => notify_reload_needed(),
    })

    async function reload_kyou(kyou: Kyou): Promise<void> {
        // 一覧と開いているダイアログは同じ更新から発生しているので、同じ値を渡して1回の通信にまとめる
        const requested_at = new_reload_batch()
        const list = match_kyous_list.value[0]
        if (list) {
            // 条件を渡すと、打刻の終了などで行の数・日時が変わったとき、並び順の位置へ入れ直す（ADR-0424）
            await refresh_kyou_in_list(list, kyou, { requested_at: requested_at, column_query: querys.value[0] })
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
                kyou: to_refreshed_row(refreshed, target_dialog.kyou, querys.value[0]),
            }
        }
    }

    function onDeletedKyou(deleted_kyou: Kyou): void {
        const list = match_kyous_list.value[0]
        if (list) {
            remove_kyou_from_list_by_id(list, deleted_kyou.id)
        }
    }

    function open_rykv_dialog(kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload): void {
        opened_dialogs.value.push({
            id: props.gkill_api.generate_uuid(),
            kind,
            kyou: kyou.clone(),
            payload: payload ?? null,
            opened_at: Date.now(),
        })
        // 開いた直後には取り直さない（gkill-client-foundation スキル「Kyou の再読込」）
    }

    function close_rykv_dialog(dialog_id: string): void {
        for (let i = 0; i < opened_dialogs.value.length; i++) {
            if (opened_dialogs.value[i].id === dialog_id) {
                opened_dialogs.value.splice(i, 1)
                break
            }
        }
    }

    // ── Calendar ──
    // 詳細表示（rykv）への導線はアプリバーに置かない。設定画面（シンプル）の「詳細表示に切り替える」だけ
    async function toggle_kyou_count_calendar(): Promise<void> {
        is_show_kyou_count_calendar.value = !is_show_kyou_count_calendar.value
        // スマホの幅では一覧の右隣に出るので、開いたらそこまで送る（送らないと押しても何も変わらないように見える）
        if (is_show_kyou_count_calendar.value && drawer_mode_is_mobile.value) {
            await nextTick()
            kyou_count_calendar_area.value?.scrollIntoView({ behavior: 'smooth', inline: 'start', block: 'nearest' })
        }
    }

    // カレンダーで日付を押した: 一覧をその時刻へ送る（rykv の focused_time と同じ送り方）
    function onCalendarRequestedFocusTime(time: Date): void {
        void kyou_list_view.value?.scroll_to_time(time)
    }

    // カレンダー表示で記録を押した: 一覧をその記録まで送る
    function onCalendarRequestedScrollToKyou(kyou: Kyou): void {
        void kyou_list_view.value?.scroll_to_kyou(kyou)
    }

    function toggle_drawer(): void {
        drawer.value = !drawer.value
    }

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

    function show_help_dialog(): void {
        help_dialog.value?.show()
    }

    function floating_action_button_style() {
        return {
            'bottom': '60px',
            'right': '10px',
            'height': '50px',
            'width': '50px',
        }
    }

    // ── Event relay objects ──
    // 一覧・追加ダイアログ・詳細ダイアログのホストに同じハンドラ一式を渡す。
    // ボードツリー/タグツリーの更新はページが持っているので、ローカルの反映に加えて親へも emit する
    const simpleRecordViewHandlers = build_kyou_dialog_host_handlers({
        'closed': (dialog_id: string) => close_rykv_dialog(dialog_id),
        'updated_kyou': (kyou: Kyou) => {
            void reload_kyou(kyou)
            emits('updated_kyou', kyou)
        },
        'deleted_kyou': (kyou: Kyou) => {
            onDeletedKyou(kyou)
            emits('deleted_kyou', kyou)
        },
        // タグ/テキスト/通知の変更はこれしか出さない（gkill-client-foundation スキル）
        'requested_reload_kyou': (kyou: Kyou) => { void reload_kyou(kyou) },
        'requested_open_rykv_dialog': (kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload) => open_rykv_dialog(kind, kyou, payload),
    }, {
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (received_messages: Array<GkillMessage>) => emits('received_messages', received_messages),
        // 追加した記録を取得できなかったとき（追加の処理で失敗したときに来る所）。再検索せず再読込を促す
        'requested_reload_list': () => notify_reload_needed(),
        'registered_kyou': (kyou: Kyou) => {
            onRegisteredKyou(kyou)
            emits('registered_kyou', kyou)
        },
        'registered_tag': (tag: Tag) => {
            add_new_tag_names([tag.tag])
            emits('registered_tag', tag)
        },
        'updated_tag': (tag: Tag) => emits('updated_tag', tag),
        'deleted_tag': (tag: Tag) => emits('deleted_tag', tag),
        'registered_text': (text: Text) => emits('registered_text', text),
        'updated_text': (text: Text) => emits('updated_text', text),
        'deleted_text': (text: Text) => emits('deleted_text', text),
        'registered_notification': (notification: Notification) => emits('registered_notification', notification),
        'updated_notification': (notification: Notification) => emits('updated_notification', notification),
        'deleted_notification': (notification: Notification) => emits('deleted_notification', notification),
    })

    // KFTL/MKFL ダイアログはタグを registered_tag で emit しないので、保存完了で両方取り直す。
    // 取り直しはページの useConfigStructSync が持っているので上げるだけ
    function onSavedKyouByKftl(last_added_request_time: Date, tag_names: Array<string>): void {
        add_new_tag_names(tag_names)
        emits('saved_kyou_by_kftl', last_added_request_time, tag_names)
    }

    // ── Watchers ──
    // 初期化の起点は ApplicationConfig の読み込み（ADR-0407 と同じ）。読み終えたら見せて、それから検索する
    watch(() => props.application_config.is_loaded, (is_loaded) => {
        if (!is_loaded || inited.value) {
            return
        }
        is_loading.value = false
        if (drawer.value === null) {
            drawer.value = !drawer_mode_is_mobile.value
        }
        inited.value = true
        void search()
    }, { immediate: true })

    onUnmounted(() => {
        is_unmounted = true
        current_abort_controller?.abort()
        current_abort_controller = null
    })

    // ── Keyboard shortcuts ──
    // ポートに載せないので、常に有効（載せるなら dashboard と同じく有効かどうかの判定を付けること）
    const enable_shortcuts = computed(() => true)
    useScopedEnterForKFTL(simple_record_view_root, show_kftl_dialog, enable_shortcuts)
    useScopedCtrlVForClipboard(simple_record_view_root, show_save_clipboard_to_file_dialog, enable_shortcuts)

    // ── Return ──
    return {
        // Template refs
        query_sidebar,
        simple_record_view_root,
        kyou_list_view,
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
        help_dialog,
        kyou_count_calendar_area,

        // State
        querys,
        match_kyous_list,
        condition,
        opened_dialogs,
        is_loading,
        is_searching,
        inited,
        drawer,
        is_show_kyou_count_calendar,

        // Computed
        drawer_mode_is_mobile,
        sidebar_width,
        list_width,
        list_height,
        is_view_ready,

        // Business logic
        search,
        reload_kyou,

        // Template event handlers
        onRequestedSearch,
        toggle_kyou_count_calendar,
        onCalendarRequestedFocusTime,
        onCalendarRequestedScrollToKyou,
        open_rykv_dialog,
        toggle_drawer,
        onSavedKyouByKftl,

        // Dialog show methods
        show_kftl_dialog,
        show_add_kc_dialog,
        show_mkfl_dialog,
        show_timeis_dialog,
        show_mi_dialog,
        show_nlog_dialog,
        show_lantana_dialog,
        show_urlog_dialog,
        show_upload_file_dialog,
        show_save_clipboard_to_file_dialog,
        show_help_dialog,
        floating_action_button_style,

        // Event relay objects
        simpleRecordViewHandlers,

        // Style
        app_content_height_px,
    }
}
