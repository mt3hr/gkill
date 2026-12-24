import { i18n } from '@/i18n'
import router from '@/router'
import { computed, onUnmounted, ref, toRaw, type Ref } from 'vue'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { DashboardConfig } from '@/classes/datas/config/dashboard-config'
import { Kyou } from '@/classes/datas/kyou'
import { reset_dialog_history } from '@/classes/use-dialog-history-stack'
import type { ComponentRef } from '@/classes/component-ref'
import type { OpenedRykvDialog, RykvDialogKind, RykvDialogPayload } from '@/pages/views/rykv-dialog-kind'
import moment from 'moment'
import { useScopedEnterForKFTL } from '@/classes/use-scoped-enter-for-kftl'
import { useScopedCtrlVForClipboard } from '@/classes/use-scoped-ctrl-v-for-clipboard'
import { build_kyou_dialog_host_handlers } from '@/classes/kyou-view-relay'
import { new_reload_batch, refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import type { KyouChange } from '@/classes/kyou-change-bus'
import { useKyouChangeSubscriber } from '@/classes/use-kyou-change-subscriber'
import { can_decide_query_locally, decide_local_insert, insert_kyou_rows_sorted, reload_query_of, remove_kyou_from_list_by_id, replace_kyou_rows, to_refreshed_row } from '@/classes/kyou-local-insert'
import { hydrate } from '@/classes/api/hydrate'
import { take_reload_needed_messages } from '@/classes/reload-needed-notice'
import type { Tag } from '@/classes/datas/tag'
// 中継ハンドラ一式が扱うのは gkill のデータクラス。import し忘れると DOM のグローバルを指す
import type { Text } from '@/classes/datas/text'
import type { Notification } from '@/classes/datas/notification'
import type { DashboardViewProps } from '@/pages/views/dashboard-view-props'
import type { DashboardViewEmits } from '@/pages/views/dashboard-view-emits'

/**
 * ダッシュボードの本体。
 *
 * ページ(use-dashboard-page.ts)からは ApplicationConfig の取得・テーマ・
 * ウィンドウのリサイズの監視・メッセージ表示・ボード/タグツリーの更新・ログアウトだけが残り、
 * 中身はすべてこちらに居る。rykv / mi と同じ「ページは外側だけの薄い部品、ビューが本体」の形。
 * こうしておくとポート(rudbeckia)のフローティングダイアログの中にも同じものを置ける。
 */
export function useDashboardView(options: {
    props: DashboardViewProps,
    emits: DashboardViewEmits,
    /**
     * 全体を取り直す処理（利用者が押した再読込）。
     * DnoteView の reload() はテンプレートref経由でしか呼べないので、実際の関数は .vue 側が渡す
     */
    reload_all?: () => Promise<void>,
    /**
     * Dnote を、手元の `dnote_kyous` で**集計し直すだけ**の処理（サーバへは取りに行かない）。
     * 追加した記録を `dnote_kyous` へ挿入したあとに呼ぶ。実際の関数は .vue 側が渡す
     */
    reaggregate_dnote?: () => Promise<void>,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const dashboard_root = ref<HTMLElement | null>(null)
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

    // ── State refs ──
    const selected_date: Ref<Date> = ref(moment().startOf('day').toDate())
    const checked_kyous: Ref<Array<Kyou>> = ref([])
    const mi_kyous: Ref<Array<Kyou>> = ref([])
    const dnote_kyous: Ref<Array<Kyou>> = ref([])
    let mi_kyous_fetch_epoch = 0
    let current_mi_abort_controller: AbortController | null = null
    let current_dnote_abort_controller: AbortController | null = null
    const opened_dialogs: Ref<Array<OpenedRykvDialog>> = ref([])

    const gkill_api = computed(() => props.gkill_api)
    const application_config = computed(() => props.application_config)

    // ── Computed ──
    // 画面切替メニューの一覧は classes/gkill-page-list.ts に1つだけ置いてある

    const panel_height = computed<number>(() => Math.max(400, props.app_content_height.valueOf() - 350))

    const target_date_start = computed<Date>(() => moment(selected_date.value).startOf('day').toDate())
    const target_date_end = computed<Date>(() => moment(selected_date.value).endOf('day').toDate())

    const date_label = computed<string>(() => {
        const weekday_keys = [
            'SUNDAY_TITLE', 'MONDAY_TITLE', 'TUESDAY_TITLE', 'WEDNESDAY_TITLE',
            'THURSDAY_TITLE', 'FRIDAY_TITLE', 'SATURDAY_TITLE',
        ]
        const day_of_week = i18n.global.t(weekday_keys[moment(selected_date.value).day()])
        return `${moment(selected_date.value).format('YYYY/M/D')}(${day_of_week})`
    })

    const date_picker_model = computed<Date>({
        get: () => selected_date.value,
        set: (value: Date) => {
            selected_date.value = moment(value).startOf('day').toDate()
        },
    })

    // 保存した条件は欄を1つずつコピーせず、clone を元にして「この画面が決める値」だけを上書きする。
    // コピーする欄を並べていたころは、編集画面（find-query-editor-view）で選べる欄が増えてもコピー忘れが見えず、
    // 状況・時間帯・場所・画像のみ・ワードの And を設定してもエラーも出ずに無視されていた
    const dnote_query = computed<FindKyouQuery>(() => {
        const saved = application_config.value.dashboard_json_data
            ? DashboardConfig.parse(application_config.value.dashboard_json_data).dashboard_dnote_find_kyou_query
            : null
        let base_query: FindKyouQuery
        if (saved) {
            base_query = saved.clone()
        } else {
            // rep/tagフィルタはデフォルトで未使用(null)
            base_query = new FindKyouQuery()
            base_query.reps = null
            base_query.tags = null
        }
        // 編集画面で選べない欄は、保存に何が残っていても使わない
        base_query.query_id = ''
        base_query.update_cache = false
        base_query.semantic_text = null
        base_query.similar_kyou_id = null
        base_query.semantic_min_score = null
        base_query.semantic_top_k = null
        base_query.semantic_max_per_text = null
        base_query.semantic_image_min_score = null
        base_query.sort_type = KyouSortType.related_time_desc
        base_query.is_sort_type_selected = false
        base_query.rep_types = null
        base_query.playing_time = null
        base_query.for_mi = false
        base_query.mi_board_name = null
        base_query.calendar_start_time = target_date_start.value
        base_query.calendar_end_time = target_date_end.value
        // 保存した条件の語は keywords にだけ入っている（words は仮の []）。送る前に必ず分ける
        base_query.parse_words_and_not_words()
        base_query.apply_hide_tags(application_config.value)
        return base_query
    })

    const mi_kyou_query = computed<FindKyouQuery>(() => {
        const query = new FindKyouQuery()
        if (application_config.value.dashboard_json_data) {
            const config = DashboardConfig.parse(application_config.value.dashboard_json_data)
            if (config.dashboard_mi_find_kyou_query) {
                const saved = config.dashboard_mi_find_kyou_query
                query.include_create_mi = saved.include_create_mi
                query.include_check_mi = saved.include_check_mi
                query.include_limit_mi = saved.include_limit_mi
                query.include_start_mi = saved.include_start_mi
                query.include_end_mi = saved.include_end_mi
                query.mi_sort_type = saved.mi_sort_type
                query.tags = saved.tags === null ? null : saved.tags.concat()
                query.tags_and = saved.tags_and
                query.keywords = saved.keywords
                query.words_and = saved.words_and
                query.words = saved.words === null ? null : saved.words.concat()
                query.not_words = saved.not_words === null ? null : saved.not_words.concat()
                query.mi_check_state = saved.mi_check_state
                // 保存した条件の語は keywords にだけ入っている（words は仮の []）。送る前に必ず分ける
                query.parse_words_and_not_words()
            }
        }
        query.for_mi = true
        query.include_limit_mi = true
        query.reps = null
        query.calendar_start_time = target_date_start.value
        query.calendar_end_time = target_date_end.value
        query.apply_hide_tags(application_config.value)
        return query
    })

    // ── Loading state ──
    const is_loading = ref(true)
    // パネルのデータ取得の実行中フラグ。表示制御には使わず、E2Eの準備完了の判定にだけ使う
    const is_fetching = ref(false)

    // 「操作してよい状態」をE2Eが決定論的に待つための信号。
    // 画面の表示/非表示には一切使わない(使うと取得完了を待たなくした意味がなくなる)
    const is_view_ready = computed(() => application_config.value.is_loaded && !is_fetching.value)

    // ── Business logic ──
    function abort_all_fetches(): void {
        if (current_mi_abort_controller) {
            current_mi_abort_controller.abort()
            current_mi_abort_controller = null
        }
        if (current_dnote_abort_controller) {
            current_dnote_abort_controller.abort()
            current_dnote_abort_controller = null
        }
        mi_kyous_fetch_epoch++
    }

    function clear_dashboard_datas(): void {
        checked_kyous.value.splice(0)
        dnote_kyous.value.splice(0)
        mi_kyous.value.splice(0)
    }

    async function fetch_mi_kyous(): Promise<void> {
        const current_epoch = ++mi_kyous_fetch_epoch
        const req = new GetKyousRequest()
        req.query = mi_kyou_query.value
        current_mi_abort_controller = req.abort_controller

        try {
            const res = await gkill_api.value.get_kyous(req)
            if (current_epoch !== mi_kyous_fetch_epoch) {
                return
            }
            if (res.errors && res.errors.length !== 0) {
                write_errors(res.errors)
                return
            }
            mi_kyous.value = res.kyous
        } catch (_e: unknown) {
            // abort時は無視
        }
    }

    async function fetch_dnote_kyous(): Promise<Array<Kyou>> {
        if (current_dnote_abort_controller) {
            current_dnote_abort_controller.abort()
        }
        const req = new GetKyousRequest()
        req.query = dnote_query.value
        current_dnote_abort_controller = req.abort_controller
        try {
            const res = await gkill_api.value.get_kyous(req)
            if (res.errors && res.errors.length !== 0) {
                write_errors(res.errors)
                return []
            }
            dnote_kyous.value = res.kyous
            return res.kyous
        } catch (_e: unknown) {
            // abort時は無視
            return []
        }
    }

    // メッセージの表示はページが持っている。ビューは上げるだけ
    function write_errors(errors: Array<GkillError>): void {
        emits('received_errors', errors)
    }

    function write_messages(messages: Array<GkillMessage>): void {
        emits('received_messages', messages)
    }

    // ── Rykv dialog ──
    function open_rykv_dialog(kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload): void {
        const dialog_id = gkill_api.value.generate_uuid()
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

    // ── Kyou update propagation ──
    // ダッシュボードは Mi リスト / Dnote / 開いているダイアログの3箇所にKyouを保持している。
    // 以前は RykvDialogHost に closed / received_errors / received_messages しか登録しておらず、
    // Kyouもタグもどう編集しても、どこも（開いているダイアログ自身すら）更新されなかった
    /**
     * @param requested_at_arg 再取得を1回にまとめるためのキー。ポートの変更通知から呼ぶときは
     *   **発生元が作った値**を渡す
     */
    async function reload_kyou(kyou: Kyou, requested_at_arg?: number): Promise<void> {
        // 再検索ではなく該当Kyouだけ差し替える。再検索するとソート順もヒット集合も変わって
        // スクロール位置がずれるし、KyouListView は配列参照の差し替えでフル再描画する。
        // 再検索したいときは requested_reload_list という別のイベントが届く
        // 4か所は同じ更新から発生しているので、同じ値を渡して1回の通信にまとめる。
        // まとまるのは先の取得が終わる前に呼んだときだけなので、1つずつ待たずに全部呼び出してから待つ
        const requested_at = requested_at_arg ?? new_reload_batch()
        // Mi の条件は、Mi リストに出ているタスクのときだけ使う。ほかの記録に渡すと、打刻やメモにも Mi の取得を送る
        const dialog_query = toRaw(mi_kyous.value).some(row => row.id === kyou.id) ? mi_kyou_query.value : undefined
        const reload_mi_list = refresh_kyou_in_list(mi_kyous.value, kyou, {
            requested_at: requested_at,
            column_query: mi_kyou_query.value,
            replace: (next_list) => { mi_kyous.value = next_list },
        })
        // こちらは replace を渡さない（デフォルトの in-place splice）。
        // mi_kyous は KyouListView へ渡していて配列参照の差し替えで再描画を仕掛けるが、
        // checked_kyous はこのビューの中だけで読む普通の Ref なので、
        // 全長ぶんコピーする意味が無い
        const reload_checked = refresh_kyou_in_list(checked_kyous.value, kyou, { requested_at: requested_at })
        const target_dialogs = opened_dialogs.value.filter(dialog => dialog.kyou.id === kyou.id)
        const reload_dialogs = target_dialogs.map(async (target_dialog): Promise<void> => {
            const refreshed = await refresh_kyou(kyou, reload_query_of(dialog_query), requested_at)
            if (!refreshed) {
                return
            }
            // 待っている間にダイアログの開閉で並びが変わりうるので、書き戻し先はIDで取り直す
            const current_index = opened_dialogs.value.findIndex(dialog => dialog.id === target_dialog.id)
            if (current_index === -1) {
                return
            }
            opened_dialogs.value[current_index] = {
                ...opened_dialogs.value[current_index],
                kyou: to_refreshed_row(refreshed, target_dialog.kyou, dialog_query),
            }
        })
        await Promise.all([reload_mi_list, reload_checked, reload_dnote_kyou(kyou, requested_at), ...reload_dialogs])
    }

    /** 集計に使っている記録を差し替えて、手元の記録で集計し直す（取り直さない）。集計に無い記録なら何もしない */
    async function reload_dnote_kyou(kyou: Kyou, requested_at: number): Promise<void> {
        const is_in_dnote = () => toRaw(dnote_kyous.value).some(row => row.id === kyou.id)
        if (!is_in_dnote()) {
            return
        }
        // Mi の条件は渡さない（insert_into_dnote_kyous と同じ理由）
        const refreshed = await refresh_kyou(kyou, undefined, requested_at)
        // 待っている間に日付が変わる・ほかの記録が入ることがあるので、書き戻すときの一覧を元にする
        if (!refreshed || !is_in_dnote()) {
            return
        }
        const next_list = dnote_kyous.value.concat()
        replace_kyou_rows(next_list, refreshed, dnote_query.value)
        dnote_kyous.value = next_list
        reaggregate_dnote_debounce.schedule()
    }

    function onDeletedKyou(deleted_kyou: Kyou): void {
        remove_kyou_from_list_by_id(mi_kyous.value, deleted_kyou.id)
        remove_kyou_from_list_by_id(checked_kyous.value, deleted_kyou.id)
        const dnote_count = dnote_kyous.value.length
        remove_kyou_from_list_by_id(dnote_kyous.value, deleted_kyou.id)
        if (dnote_kyous.value.length !== dnote_count) {
            reaggregate_dnote_debounce.schedule()
        }
    }

    function update_check_kyous(kyous: Array<Kyou>, is_checked: boolean): void {
        for (let i = 0; i < kyous.length; i++) {
            const index = checked_kyous.value.findIndex(checked_kyou => checked_kyou.id === kyous[i].id)
            if (is_checked && index < 0) {
                checked_kyous.value.push(kyous[i])
            } else if (!is_checked && index >= 0) {
                checked_kyous.value.splice(index, 1)
            }
        }
    }

    async function reload_all(): Promise<void> {
        if (options?.reload_all) {
            await options.reload_all()
            return
        }
        await Promise.all([fetch_mi_kyous(), fetch_dnote_kyous()])
    }

    async function reaggregate_dnote(): Promise<void> {
        await options?.reaggregate_dnote?.()
    }

    // 追加した記録をその場で挿入できなかったとき、再読込を促す。**取り直さない**（ADR-0424）。
    // 以前は Dnote（その日の全記録）と Mi リストを取り直していて、記録を1件足すたびに待たされた
    function notify_reload_needed(): void {
        const messages = take_reload_needed_messages()
        if (messages.length !== 0) {
            write_messages(messages)
        }
    }

    // KFTLで複数行を一度に投げると registered_kyou が連続発火するのでまとめる。
    // 予約は再取得のawaitより後に来ることがあるので、アンマウント後は受け付けない
    // (cancelだけでは、画面を離れたあとに終わった再取得が設定したタイマーを止められない)
    let is_unmounted = false
    const reload_debounce_milli_seconds = 300
    function make_debounced(run: () => void): { schedule: () => void, cancel: () => void } {
        let timer: ReturnType<typeof setTimeout> | null = null
        return {
            schedule: () => {
                if (is_unmounted) {
                    return
                }
                if (timer) {
                    clearTimeout(timer)
                }
                timer = setTimeout(() => {
                    timer = null
                    run()
                }, reload_debounce_milli_seconds)
            },
            cancel: () => {
                if (timer) {
                    clearTimeout(timer)
                    timer = null
                }
            },
        }
    }
    const reaggregate_dnote_debounce = make_debounced(() => { void reaggregate_dnote() })
    onUnmounted(() => {
        is_unmounted = true
        reaggregate_dnote_debounce.cancel()
        // 実行中の取得を止める。ポート(rudbeckia)ではこのビューごと閉じられる
        abort_all_fetches()
    })

    /**
     * 追加されたKyouを、再検索せずに Mi リストと Dnote の記録へ挿入する。
     * Dnote は挿入したあと手元の記録で集計し直す（サーバへは取りに行かない）。
     * どちらかへ挿入できない（条件をクライアントで判定しきれない・取得し直せない）ときは、
     * 取り直さずに再読込を促す（ADR-0424）。
     *
     * rykv / mi が使う `useRegisteredKyouLocalInsert` は「列の配列」を前提にしていて
     * （query_id で列を取り直す・列ごとに in-place で挿入する）、
     * 列を持たないダッシュボードには合わない。
     * **判定と整列の規則は共有していて**（`can_decide_query_locally` /
     * `decide_local_insert` / `insert_kyou_rows_sorted` の3つを同じように呼ぶ）、
     * 違うのは挿入先が2つ（Mi リストと Dnote の記録）ある点だけ。
     */
    async function insert_registered_kyou(raw: unknown, requested_at_arg?: number): Promise<void> {
        // add_* の応答は hydrate を通っていないただの JSON なのでインスタンス化する
        const kyou = raw instanceof Kyou ? raw : hydrate(new Kyou(), raw)
        if (!kyou.id) {
            return
        }
        // Miリストと Dnote は同じ追加から発生しているので、同じ値を渡して通信をまとめる
        const requested_at = requested_at_arg ?? new_reload_batch()
        const results = await Promise.all([
            insert_into_mi_list(kyou, requested_at),
            insert_into_dnote_kyous(kyou, requested_at),
        ])
        if (results.includes(false)) {
            notify_reload_needed()
        }
    }

    /** @returns 挿入できなかった（再読込が必要）なら false */
    async function insert_into_mi_list(kyou: Kyou, requested_at: number): Promise<boolean> {
        const query = mi_kyou_query.value
        if (!can_decide_query_locally(query).ok) {
            return false
        }
        const refreshed = await refresh_kyou(kyou, query, requested_at)
        if (!refreshed || !refreshed.id) {
            return false
        }
        if (refreshed.is_deleted) {
            return true
        }
        const decision = decide_local_insert(refreshed.clone(), query)
        if (decision.kind === 'undecidable') {
            return false
        }
        if (decision.kind === 'skip') {
            return true
        }
        // ダッシュボードは他所も copy-on-write でリアクティブな更新を使っていないので合わせる
        const next_list = mi_kyous.value.concat()
        if (insert_kyou_rows_sorted(next_list, decision.rows, query)) {
            mi_kyous.value = next_list
        }
        return true
    }

    /**
     * Dnote の記録（その日の記録）へ挿入し、集計し直す。
     * 再取得のクエリは渡さない ―― Dnote の条件は for_mi ではないので、渡すと `Kyou.reload` が
     * 無駄に `/api/get_mi` を投げる（use-registered-kyou-local-insert.ts の build_refresh_query と同じ理由）。
     * @returns 挿入できなかった（再読込が必要）なら false
     */
    async function insert_into_dnote_kyous(kyou: Kyou, requested_at: number): Promise<boolean> {
        const query = dnote_query.value
        if (!can_decide_query_locally(query).ok) {
            return false
        }
        const refreshed = await refresh_kyou(kyou, undefined, requested_at)
        if (!refreshed || !refreshed.id) {
            return false
        }
        if (refreshed.is_deleted) {
            return true
        }
        const decision = decide_local_insert(refreshed.clone(), query)
        if (decision.kind === 'undecidable') {
            return false
        }
        if (decision.kind === 'skip') {
            return true
        }
        const next_list = dnote_kyous.value.concat()
        if (insert_kyou_rows_sorted(next_list, decision.rows, query)) {
            dnote_kyous.value = next_list
            // KFTL で複数行を一度に保存すると連続で来るので、集計し直しはまとめる
            reaggregate_dnote_debounce.schedule()
        }
        return true
    }

    // ── Event relay objects ──
    // RykvDialogHost / DnoteView / KyouListView の3箇所に同じハンドラ一式を渡す。
    // closed を出さないコンポーネントに渡っても発火しないので無害。
    // ボードツリー/タグツリーの更新はページが持っているので、ローカルの反映に加えて親へも emit する
    const dashboardKyouHandlers = build_kyou_dialog_host_handlers({
        'closed': (dialog_id: string) => close_rykv_dialog(dialog_id),
        'updated_kyou': (kyou: Kyou) => {
            // 再取得を1回にまとめるためのキーはここで作って、通知にも同じ値を入れる
            const requested_at = new_reload_batch()
            reload_kyou(kyou, requested_at)
            emits('updated_kyou', kyou)
            publish_kyou_change({ kind: 'reload', kyou: kyou }, requested_at)
        },
        'deleted_kyou': (kyou: Kyou) => {
            onDeletedKyou(kyou)
            emits('deleted_kyou', kyou)
            publish_kyou_change({ kind: 'deleted', kyou: kyou }, new_reload_batch())
        },
        // タグ/テキスト/通知の変更はこれしか出さない。配らないと他の画面に一切届かない
        'requested_reload_kyou': (kyou: Kyou) => {
            const requested_at = new_reload_batch()
            reload_kyou(kyou, requested_at)
            publish_kyou_change({ kind: 'reload', kyou: kyou }, requested_at)
        },
        'requested_open_rykv_dialog': (kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload) => open_rykv_dialog(kind, kyou, payload),
    }, {
        'received_errors': (errors: Array<GkillError>) => write_errors(errors),
        'received_messages': (received_messages: Array<GkillMessage>) => write_messages(received_messages),
        // 追加した記録を取得できなかったとき（追加の処理で失敗したときに来る所）。取り直さず再読込を促す（ADR-0424）。
        // 通知は配る ―― 実行中（playing）と打刻メモ帳は今までどおり自分で取り直す
        'requested_reload_list': () => {
            notify_reload_needed()
            publish_kyou_change({ kind: 'reload_list' }, new_reload_batch())
        },
        'requested_update_check_kyous': (kyous: Array<Kyou>, is_checked: boolean) => update_check_kyous(kyous, is_checked),
        'registered_kyou': (kyou: Kyou) => {
            const requested_at = new_reload_batch()
            insert_registered_kyou(kyou, requested_at).catch((err: unknown) => console.error(err))
            emits('registered_kyou', kyou)
            publish_kyou_change({ kind: 'registered', kyou: kyou }, requested_at)
        },
        'registered_tag': (tag: Tag) => emits('registered_tag', tag),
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
        emits('saved_kyou_by_kftl', last_added_request_time, tag_names)
    }

    // ── Navigation ──
    async function navigate_to_page(page_name: string): Promise<void> {
        // ポート(rudbeckia)の中では行き先を親が決める。
        // ここで reset_dialog_history() を呼んではいけない ―― モジュール共有の履歴スタックを
        // 巻き戻すので、ポートで開いている他のウィンドウまで一斉に閉じる
        if (props.is_hosted_in_dialog) {
            emits('requested_navigate_page', page_name)
            return
        }
        await reset_dialog_history()
        router.replace('/' + page_name + '?loaded=true')
    }

    // ── Floating button ──
    function floating_action_button_style() {
        return {
            'bottom': '60px',
            'right': '10px',
            'height': '50px',
            'width': '50px',
        }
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

    // ── Date navigation ──
    function go_prev_day(): void {
        selected_date.value = moment(selected_date.value).subtract(1, 'day').startOf('day').toDate()
    }
    function go_next_day(): void {
        selected_date.value = moment(selected_date.value).add(1, 'day').startOf('day').toDate()
    }
    function go_today(): void {
        selected_date.value = moment().startOf('day').toDate()
    }
    // 地図の日付ピッカーで選んだ日。地図は表示日に従っているので、表示日ごと移す
    function go_date(date: Date): void {
        selected_date.value = moment(date).startOf('day').toDate()
    }

    // ── 画面間の変更通知 ──
    function publish_kyou_change(change: KyouChange, requested_at: number): void {
        const channel = props.kyou_change_channel
        if (!channel) {
            return
        }
        channel.bus.publish(channel.origin_id, change, requested_at)
    }

    // 他の画面で起きた変更を反映する。**適用関数だけを渡すこと** ――
    // 中継ハンドラ一式を渡すと emit が起きてホストがもう一度通知を送り、通知のやり取りが無限に続く
    useKyouChangeSubscriber(() => props.kyou_change_channel, {
        apply_registered: (kyou, requested_at) => { void insert_registered_kyou(kyou, requested_at) },
        apply_reload: (kyou, requested_at) => { void reload_kyou(kyou, requested_at) },
        apply_deleted: (kyou) => onDeletedKyou(kyou),
        // 他の画面で、追加した記録を取得できなかった。取り直さず再読込を促す（同じ通知は表示中1枚だけに抑えられる）
        apply_reload_list: () => notify_reload_needed(),
    })

    // ── Keyboard shortcuts ──
    // window にキャプチャで登録するので、ポート(rudbeckia)で複数枚ホストすると多重登録になる
    const enable_enter_shortcut = computed(() => !props.is_hosted_in_dialog)
    useScopedEnterForKFTL(dashboard_root, show_kftl_dialog, enable_enter_shortcut)
    useScopedCtrlVForClipboard(dashboard_root, show_save_clipboard_to_file_dialog, enable_enter_shortcut)

    // ── Return ──
    return {
        // Template refs
        dashboard_root,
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

        // State
        is_loading,
        is_fetching,
        gkill_api,
        application_config,
        selected_date,
        checked_kyous,
        mi_kyous,
        dnote_kyous,
        opened_dialogs,

        // Computed
        is_view_ready,
        panel_height,
        target_date_start,
        target_date_end,
        date_label,
        date_picker_model,
        dnote_query,
        mi_kyou_query,

        // Methods
        write_errors,
        write_messages,
        navigate_to_page,
        abort_all_fetches,
        clear_dashboard_datas,
        fetch_mi_kyous,
        fetch_dnote_kyous,
        reload_all,
        go_prev_day,
        go_next_day,
        go_today,
        go_date,
        floating_action_button_style,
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
        open_rykv_dialog,
        close_rykv_dialog,
        reload_kyou,
        insert_registered_kyou,

        // Event relay objects
        dashboardKyouHandlers,
        onSavedKyouByKftl,
    }
}
