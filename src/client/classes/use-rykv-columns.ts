import { log_unless_aborted } from '@/classes/abort-error'
import type { KyouChange } from '@/classes/kyou-change-bus'
import { useKyouChangeSubscriber } from '@/classes/use-kyou-change-subscriber'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { computed, nextTick, onBeforeUnmount, type Ref, ref, type ShallowReactive, shallowReactive, toRaw, watch } from 'vue'
import type { SemanticLocation } from '@/classes/semantic-location'
import { Kyou } from '@/classes/datas/kyou'
import type { RykvColumnsViewEmits } from '@/pages/views/rykv-columns-view-emits'
import type { RykvColumnsViewProps } from '@/pages/views/rykv-columns-view-props'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import { GetKyousResponse } from '@/classes/api/req_res/get-kyous-response'
import moment from 'moment'
import { deep_equals } from '@/classes/deep-equals'
import { useScopedEnterForKFTL } from '@/classes/use-scoped-enter-for-kftl'
import { useScopedCtrlVForClipboard } from '@/classes/use-scoped-ctrl-v-for-clipboard'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { Tag } from '@/classes/datas/tag'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import { new_reload_batch, refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import { useRegisteredKyouLocalInsert } from '@/classes/use-registered-kyou-local-insert'
import { useRegisteredTagColumnFilter } from '@/classes/use-registered-tag-column-filter'
import { take_reload_needed_messages } from '@/classes/reload-needed-notice'
import { tag_exists_in_tag_struct } from '@/classes/tag-struct'
import type { OpenedRykvDialog, RykvDialogKind, RykvDialogPayload } from '@/pages/views/rykv-dialog-kind'
import type { ComponentRef } from '@/classes/component-ref'
import { effective_kyou_sort_type, KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { type SemanticScores, sort_kyous_in_place, to_sorted_kyous } from '@/classes/kyou-sort'
import { overall_calendar_range, with_overall_calendar_range } from '@/classes/api/find_query/find-query-tree'
import { reload_query_of, remove_kyou_from_list_by_id, to_refreshed_row } from '@/classes/kyou-local-insert'
import { collect_all_tag_names, reconcile_saved_column_tags } from '@/classes/saved-column-tag-reconcile'
import { replace_unusable_semantic_text } from '@/classes/semantic-text-fallback'
import { build_similar_kyous_column_query } from '@/classes/similar-kyous-query'
import { useRykvDetailPaneMetrics } from '@/classes/use-rykv-detail-pane-metrics'
import type { Text } from '@/classes/datas/text'
import type { Notification } from '@/classes/datas/notification'
import type { GPSLogMapMode } from '@/classes/gps-heatmap'

/**
 * rykv の「列」の処理。検索・列の復元・サイドバー連携・詳細ペイン・集計・マップ・
 * 件数カレンダー・画面間の変更通知を持つ。
 *
 * **どのモードで使われているかを判定しない。** 通常の rykv（use-rykv-view）と HTML 出力
 * （exported-rykv-view）の2つの外側のビューがこれをホストし、「何ができるか」を
 * props へリテラルで渡す。以前はこの処理と外側のビューの持ち物（アプリバー・編集系の
 * ダイアログ群・FAB・ヘルプ）が1つのビューに同居し、モードの分岐が
 * テンプレートに散っていた。
 *
 * 共有ページはこれも使わない —— 共有は列の処理を一切使わないので
 * use-shared-rykv-view が別実装になっている。
 *
 * **mi の対になる実装は use-mi-columns.ts（コピー由来の対称実装。修正は必ず両方へ）。**
 * あちらは共有も出力も無いので分割していない。
 */
// バーの切り替えボタンを「…」にまとめる画面幅（これより狭いとき）
const COMPACT_APP_BAR_WIDTH = 600
// 記録1件の幅と、KyouListView がその外側に足す幅（縦のスクロールバーのぶん）。
// 合計の 408 は、画像だけの一覧を2列で出したときの幅（200 × 2 + 8）と同じ
const COLUMN_WIDTH = 400
const COLUMN_SCROLLBAR_WIDTH = 8

export function useRykvColumns(options: {
    props: RykvColumnsViewProps,
    emits: RykvColumnsViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const rykv_root = ref<HTMLElement | null>(null)
    const query_editor_sidebar = ref<ComponentRef | null>(null)
    const dnote_view = ref<ComponentRef | null>(null)
    // 列ごとに1つ。v-for の ref なので配列で来る
    const kyou_list_views = ref<Array<ComponentRef> | null>(null)

    // ── State refs ──
    const opened_dialogs: Ref<Array<OpenedRykvDialog>> = ref([])

    const querys: Ref<Array<FindKyouQuery>> = ref([new FindKyouQuery()])
    const querys_backup: Ref<Array<FindKyouQuery>> = ref(new Array<FindKyouQuery>()) // 更新検知用バックアップ
    const match_kyous_list: Ref<Array<Array<Kyou>>> = ref(new Array<Array<Kyou>>())
    const match_kyous_list_top_list: Ref<Array<number>> = ref(new Array<number>())
    const focused_query: Ref<FindKyouQuery> = ref(new FindKyouQuery())
    const focused_column_index: Ref<number> = ref(0)
    const focused_kyous_list: Ref<Array<Kyou>> = ref(new Array<Kyou>())
    const focused_kyou: Ref<Kyou | null> = ref(null)
    const focused_time: Ref<Date> = ref(moment().toDate())
    const focused_column_checked_kyous: Ref<Array<Kyou>> = ref(new Array<Kyou>())
    // 地図に出す条件。選択中の列を最後に検索した条件（一覧に出ている結果の条件）。足しただけで、まだ検索していない列は、列の条件。
    // 列を閉じている途中だけ選択中の列が無くなるので、その間は前の条件のままにする（全期間を取りに行かせない）
    const gps_log_map_query = computed<FindKyouQuery | null>((previous) =>
        querys_backup.value[focused_column_index.value] ?? querys.value[focused_column_index.value] ?? previous ?? null)
    // 地図で選んでいる日。記録や日付を押すと入り、検索を始めるか、別の列に移ると外れる
    const gps_log_map_picked: Ref<{ query_id: string, time: Date } | null> = ref(null)
    const is_gps_log_map_day_picked = computed(() => gps_log_map_picked.value !== null
        && gps_log_map_picked.value.query_id === (gps_log_map_query.value?.query_id ?? ''))
    // 地図の期間（経路・訪問・記録で共通）。選んだ日があればその日、無ければ検索条件の期間。
    // 検索条件に日付の範囲が無いときは両方 null で、全期間を表す。
    //
    // **選んだ日の開始と終了を同じ時刻にしてはいけない。** GPSLog の取得は両端を含む
    // 厳密な範囲比較で（GPX 実装の `!Before(start) && !After(end)`、
    // 出力 HTML の埋め込みを読む側も同じ）、幅0の範囲ではその瞬間ちょうどの点しか
    // 当たらず、**軌跡が1本も出ない**。例外もエラーも出ないので気づけない。
    const gps_log_map_range = computed<{ start: Date | null, end: Date | null }>(() => {
        if (is_gps_log_map_day_picked.value) {
            const picked = moment(gps_log_map_picked.value!.time)
            return { start: picked.clone().startOf('day').toDate(), end: picked.clone().endOf('day').toDate() }
        }
        return gps_log_map_query.value ? overall_calendar_range(gps_log_map_query.value) : { start: null, end: null }
    })
    const gps_log_map_start_time = computed(() => gps_log_map_range.value.start)
    const gps_log_map_end_time = computed(() => gps_log_map_range.value.end)
    const gps_log_map_marker_time: Ref<Date> = ref(moment().toDate())
    // 地図は閉じるとアンマウントされるので、選んだモードはここで持つ（画面を開いている間だけ）
    const gps_log_map_mode: Ref<GPSLogMapMode> = ref('route')
    // 集計（Dnote）に渡す条件。集計は期間を1つだけ受け取るので、組み合わせた条件では全体の期間にする
    const dnote_query = computed(() => with_overall_calendar_range(focused_query.value))
    const is_show_kyou_detail_view: Ref<boolean> = ref(false)
    const is_show_kyou_count_calendar: Ref<boolean> = ref(false)
    const is_show_gps_log_map: Ref<boolean> = ref(false)
    const is_show_dnote: Ref<boolean> = ref(false)
    const drawer: Ref<boolean | null> = ref(false)
    // 一時表示(オーバーレイ)モードにするかは「今の内容領域の幅」で決まる。
    // 初期化時に1回代入するだけにしてはいけない ―― このビューはポート(rudbeckia)の
    // リサイズできるダイアログの中でも描かれるので、幅はあとから変わる
    const drawer_mode_is_mobile = computed<boolean>(() => !(props.app_content_width.valueOf() >= 760))
    // スマホ幅では、バーの切り替えボタン（詳細・集計・地図・カレンダー・ヘルプ）を「…」のメニューにまとめる。
    // 並べたままだと題名が1文字ぶんの幅しか残らない（rykv と mi で同じ。mi-columns / rykv-columns の対称実装）
    const is_compact_app_bar = computed<boolean>(() => props.app_content_width.valueOf() < COMPACT_APP_BAR_WIDTH)
    // 列の幅。画面より広い列は右端が切れるので、狭い画面では画面の幅ちょうどにする。
    // 余白を足して引くと、切れていなかったスマホの幅でも列が細くなり、画像の一覧と揃わなくなる
    const column_width = computed<number>(() => Math.max(200, Math.min(COLUMN_WIDTH, props.app_content_width.valueOf() - COLUMN_SCROLLBAR_WIDTH)))
    const default_query: Ref<FindKyouQuery> = ref(new FindKyouQuery())
    const is_loading: Ref<boolean> = ref(true)
    const inited = ref(false)
    const is_restoring_columns = ref(false) // 保存済み列の初期検索がまだ走っている。表示制御には使わない
    const running_search_count = ref(0) // 実行中の検索の本数。準備完了の判定にだけ使う
    const received_init_request = ref(false)

    const skip_search_this_tick = ref(false)
    const abort_controllers = new Map<string, AbortController>() // 列ごとの検索中断用。キーは列のquery_id
    const search_seqs = new Map<string, number>() // 列ごとの検索の世代番号。キーは列のquery_id。最後の検索だけが結果を書き戻せるようにする
    // 意味検索用のデータが未作成で探せなかった記録の数。キーは列のquery_id。検索し直すたびに入れ替える
    const semantic_pending_counts: Ref<Map<string, number>> = ref(new Map<string, number>())
    // 意味検索で見つかったファイルの中の場所（列の query_id → 記録の ID → 場所）。中身は変わらないので、深くは見張らない
    const semantic_locations: ShallowReactive<Map<string, Record<string, SemanticLocation>>> = shallowReactive(new Map<string, Record<string, SemanticLocation>>())
    // 意味検索の、記録の ID → 近さ。キーは列のquery_id。再検索せずに近い順へ並べ替えるために持つ
    const semantic_scores = new Map<string, SemanticScores>()
    // 列ごとの、検索の結果が届いた回数
    const searched_counts: ShallowReactive<Map<string, number>> = shallowReactive(new Map<string, number>())
    const gps_log_map_searched_count = computed(() => searched_counts.get(gps_log_map_query.value?.query_id ?? '') ?? 0)
    const dnote_reload_seq = ref(0) // Dnote再集計の世代番号。列を連打したとき古い再集計が後勝ちしないようにする

    // ── Computed ──
    const kyou_list_view_height = computed(() => props.app_content_height)

    // サイドバーのキーワード欄に出す、フォーカス列の未作成の件数
    const focused_semantic_pending_count = computed(() =>
        semantic_pending_counts.value.get(querys.value[focused_column_index.value]?.query_id) ?? 0)

    // 「操作してよい状態」をE2Eが決定論的に待つための信号。
    // 画面の表示/非表示には一切使わない(使うと初期検索を待たなくした意味がなくなる)
    const is_view_ready = computed(() =>
        inited.value && !is_restoring_columns.value && running_search_count.value === 0)

    // ── 詳細ペインの寸法 ──
    // 共有された rykv（shared-rykv-view）と同じ計算を使う。計算の定義元は composable 側
    const {
        kyou_detail_view_element,
        kyou_detail_view_width,
        ryuu_pane_height_px,
        ryuu_pane_width_px,
        kyou_detail_view_height_px,
        kyou_detail_view_base_width_px,
        app_content_width_px,
    } = useRykvDetailPaneMetrics({
        application_config: () => props.application_config,
        app_content_height: () => props.app_content_height.valueOf(),
        app_content_width: () => props.app_content_width.valueOf(),
    })
    // 読み込み中オーバーレイの幅。寸法の定義元は use-rykv-detail-pane-metrics.ts で、
    // これだけは is_loading を見るのでここに置く（mi の use-mi-columns.ts と対）
    const overlay_target_min_width_px = computed(() => is_loading.value ? app_content_width_px.value : '0px')

    // ── Watchers ──
    onBeforeUnmount(() => {
        // 実行中の検索を止める。ポート(rudbeckia)ではこのビューごと閉じられるので、
        // 放っておくと閉じたウィンドウぶんの数十万件の取得が最後まで走る
        for (const abort_controller of abort_controllers.values()) {
            abort_controller.abort()
        }
        abort_controllers.clear()
    })

    watch(() => focused_time.value, () => {
        // 共有ページでは初期クエリのquery_idが空文字のまま使われるので、
        // 「列が無い」判定はquery_idの真偽値ではなく列の存在で行う
        const focused_column_query = querys.value[focused_column_index.value]
        if (!focused_column_query) {
            return
        }
        const kyou_list_view = get_kyou_list_view(focused_column_query.query_id)
        if (!kyou_list_view) {
            return
        }
        if (inited.value) {
            kyou_list_view.scroll_to_time(focused_time.value)
        }
    })

    // 別の列に移ったら、選んだ日を外す。記録を押して列が変わったときは、移った後に押した日が入るので、
    // 同期で外す（後から外すと、押した日まで消える）
    watch(() => gps_log_map_query.value?.query_id, () => clear_gps_log_map_day(), { flush: 'sync' })

    // 使っていない間は更新していないので、使い始めたときに今の列の内容へそろえる
    watch([is_show_kyou_count_calendar, is_heatmap_shown], ([is_show_calendar, is_show_heatmap]) => {
        if (is_show_calendar || is_show_heatmap) {
            update_focused_kyous_list(focused_column_index.value)
        }
    })

    watch(() => is_show_dnote.value, async () => {
        if (is_show_dnote.value) {
            await reload_dnote_for_column(focused_column_index.value)
        } else {
            // 実行中の再集計を無効化してから止める
            dnote_reload_seq.value++
            await dnote_view.value?.abort()
        }
    })

    // ── Init trigger ──
    // ApplicationConfig が来たことが初期化の唯一の前提条件なので、それを直接待つ。
    // 以前はサイドバーの @inited を起動条件にしていたが、あれは子ビューの
    // 「その節が描けた」の集約でしかない。設定の到着を表していたのは
    // 「immediateの付いていない application_config watch から emit する子がいる」
    // という偶然で、mi では実質 CalendarQuery 1つの完了待ちになっていた(しかもその節は
    // application_config のフィールドを1つも読まない)。
    // immediate は「setup時点で既にロード済み」の将来ケースへの保険
    watch(() => props.application_config.is_loaded, (is_loaded: boolean) => {
        if (!is_loaded) {
            return
        }
        if (received_init_request.value) {
            return
        }
        received_init_request.value = true
        init()
    }, { immediate: true })

    // ── Internal helpers ──
    const sleep = (time: number) => new Promise<void>((r) => setTimeout(r, time))

    // 列コンポーネントをquery_idで引く。v-forのテンプレートref配列はマウント順で
    // 並び順が保証されないため、indexではなくquery_idで解決する
    function get_kyou_list_view(query_id: string): ComponentRef | undefined {
        return kyou_list_views.value?.filter((kyou_list_view) => kyou_list_view.get_query_id() === query_id)[0]
    }

    // フォーカス切り替え等でfocused_queryを差し替えると、サイドバーが機械的に
    // updated_queryを発火しうるので、差し替えを行うfnをこれで包んで1回分だけ検索を抑止する。
    // 抑止解除のnextTickは「fnのリアクティブ書き込みでflushが予約された後」に登録すること。
    // 書き込みより先に登録すると、VueのnextTickはresolvedPromiseへ直結し、
    // 解除がウォッチャflushより先に走って抑止が一度も働かない(マイクロタスクはFIFO)。
    // コールバック式はこの登録順を構造的に保証する。
    // true のままにするとユーザの次の編集を無視してしまうため、必ずnextTickで false に戻す
    function run_with_sidebar_search_suppressed(fn: () => void): void {
        skip_search_this_tick.value = true
        fn()
        nextTick(() => skip_search_this_tick.value = false)
    }

    // 地図が一覧の記録を使うのはヒートマップのときだけ（「記録」の件数と、期間なしの検索の集計期間）
    function is_heatmap_shown(): boolean {
        return is_show_gps_log_map.value && gps_log_map_mode.value !== 'route'
    }

    // focused_kyous_list を読む部品が画面に出ているか。出ていない間は更新しない
    function is_focused_kyous_list_used(): boolean {
        return is_show_kyou_count_calendar.value || is_show_dnote.value || is_heatmap_shown()
    }

    function update_focused_kyous_list(column_index: number): void {
        if (!match_kyous_list.value || match_kyous_list.value.length === 0) {
            return
        }
        focused_kyous_list.value = match_kyous_list.value[column_index]
    }

    // 指定列の内容でDnoteを再集計する。
    // Dnote非表示・列が存在しない場合は何もしない
    async function reload_dnote_for_column(column_index: number): Promise<void> {
        if (!is_show_dnote.value) {
            return
        }
        const target_query = querys.value[column_index]
        if (!target_query) {
            return
        }

        const seq = ++dnote_reload_seq.value
        update_focused_kyous_list(column_index)

        // Dnoteはv-ifでマウントされるのでrefが使えるようになるまで1tick待つ
        await nextTick()
        if (seq !== dnote_reload_seq.value) {
            return
        }
        await dnote_view.value?.abort()
        if (seq !== dnote_reload_seq.value) {
            return
        }

        // 対象列がまだ検索中なら終わるまで待つ
        const kyou_list_view = get_kyou_list_view(target_query.query_id)
        if (kyou_list_view && kyou_list_view.get_is_loading()) {
            dnote_view.value?.set_loading(true)
            while (kyou_list_view.get_is_loading()) {
                await sleep(500)
                if (seq !== dnote_reload_seq.value) {
                    return
                }
            }
            // 待っている間に検索結果が差し替わっている(列の位置も動きうる)ので取り直す
            const current_index = querys.value.findIndex(q => q.query_id === target_query.query_id)
            if (current_index === -1) {
                return
            }
            update_focused_kyous_list(current_index)
        }

        try {
            // 集計は、配列の先頭と末尾を期間の端や「上位N件」に使う。列が別の順なら関連日時順に並べたコピーを渡す
            const current_query = querys.value.find(q => q.query_id === target_query.query_id) ?? target_query
            const dnote_kyous = effective_kyou_sort_type(current_query) === KyouSortType.related_time_desc
                ? focused_kyous_list.value
                : to_sorted_kyous(focused_kyous_list.value, KyouSortType.related_time_desc)
            await dnote_view.value?.reload(dnote_kyous, with_overall_calendar_range(target_query))
        } catch (err: unknown) {
            // 中断（画面を離れた・後発の検索に差し替わった）は正常なので出さない
            log_unless_aborted(err)
        }
    }

    // 列フォーカスを切り替える。列が実際に変わったときだけDnoteを再集計する
    function focus_column(index: number): void {
        const is_column_changed = focused_column_index.value !== index
        focused_column_index.value = index
        focused_query.value = querys.value[index]
        if (is_focused_kyous_list_used()) {
            update_focused_kyous_list(index)
        }
        if (is_column_changed) {
            // 同じ列内の連続クリックでは重い再集計を実行しない
            reload_dnote_for_column(index)
        }
    }

    function remove_kyou_from_multi_column_lists(lists: Array<Array<Kyou>>, deleted_id: string): void {
        for (let i = 0; i < lists.length; i++) {
            remove_kyou_from_list_by_id(lists[i], deleted_id)
        }
    }

    // ── Business logic ──
    /**
     * 一覧から取り除くだけ。**emit を含めないこと** ―― ポート(rudbeckia)の
     * 変更通知はこの関数を直接呼ぶので、ここで emit するとホストが再 publish して
     * 通知のやり取りが無限に続く
     */
    function apply_deleted_kyou(deleted_kyou: Kyou): void {
        remove_kyou_from_multi_column_lists(match_kyous_list.value, deleted_kyou.id)
        remove_kyou_from_list_by_id(focused_kyous_list.value, deleted_kyou.id)
        if (focused_kyou.value?.id === deleted_kyou.id) {
            focused_kyou.value = null
        }
    }

    function onDeletedKyou(deleted_kyou: Kyou): void {
        apply_deleted_kyou(deleted_kyou)
        emits('deleted_kyou', deleted_kyou)
    }

    // 対象の Kyou が載っている列の検索条件を返す。
    // focused_kyou と opened_dialogs は自分がどの列由来か知らないので、
    // 列を総当たりして最初に見つかったものを使う（mi の対になる関数も同じ形）。
    function find_column_query_for(kyou_id: string): FindKyouQuery | undefined {
        // ダイアログを開くたび・フォーカスKyouを取り直すたびに列を総当たりするので、
        // 元の配列を読む(リアクティブProxy越しだと1要素ごとにProxyを作ることになる)。
        for (let i = 0; i < match_kyous_list.value.length; i++) {
            const raw_list = toRaw(match_kyous_list.value[i])
            for (let j = 0; j < raw_list.length; j++) {
                if (raw_list[j].id === kyou_id) {
                    return querys.value[i]
                }
            }
        }
        return undefined
    }

    /**
     * @param requested_at 再取得を1回にまとめるためのキー。ポートの変更通知から呼ぶときは
     *   **発生元が作った値**を渡す。渡さないとここで新しい値になり、
     *   kyou-reload.ts で1回にまとめられず画面の枚数ぶん通信する
     */
    async function reload_kyou(kyou: Kyou, requested_at_arg?: number): Promise<void> {
        // 列・focused・開いているダイアログは同じ更新を受けて独立に取り直す。
        // 同じ値を渡して1回の通信にまとめる（渡さないと系統ごとに通信が増える）
        const requested_at = requested_at_arg ?? new_reload_batch();
        // 列・ダイアログは**同期のループで全部呼び出してから**まとめて待つ。
        // refresh_kyou は最初の await より前に実行中の一覧へ登録するので、同じ tick で呼べば
        // 2本目以降が同じ通信にまとまる。1本ずつ await すると最初の1本が終わって一覧から消えたあとに
        // 次が始まり、対象が載っている列の数だけ（ダイアログの枚数だけ）フルの再取得が走る
        (async (): Promise<void> => {
            const column_reloads = new Array<Promise<void>>()
            for (let i = 0; i < match_kyous_list.value.length; i++) {
                const column_query = querys.value[i]
                const target_list = match_kyous_list.value[i]
                if (!column_query || !target_list) {
                    continue
                }
                // replace は渡さない = refresh_kyou_in_list のデフォルトの in-place splice に任せる。
                //
                // 以前は replace で `current_list.map(...)` の結果を
                // match_kyous_list.value[index] へ代入していた。これは
                //  (1) 1行の更新のために数十万件の配列を2回作り直し
                //      (refresh_kyou_in_list 側の `[...list]` と、このmapの分)、
                //  (2) focused_kyous_list(= match_kyous_list[focused_column_index] への
                //      エイリアス)をエラーも出ずに切れた状態にする。切れると件数カレンダーとDnoteが
                //      フォーカス列の内容に合わなくなる。
                // in-place なら参照が保たれるので、規約スキル（.claude/skills/gkill-client-columns/SKILL.md）の
                // 「記録の追加は再検索せず」の項目と同じ決まりを守れる。
                //
                // 「await中に列が差し替わる」ケースも in-place のほうが自然に正しく動く。
                // 列が再検索されていれば match_kyous_list[i] は別の配列になっており、
                // ここで保持している target_list は誰も見ていないので書いても無害。
                // 書き戻す位置は refresh_kyou_in_list が await のあとにidで取り直す。
                // 列の条件を渡すと、打刻の終了や予定の変更で行の数・日時が変わったとき、
                // 並び順の位置へ入れ直す（再検索しない。ADR-0424）
                const reload_column = async (): Promise<void> => {
                    const is_changed = await refresh_kyou_in_list(target_list, kyou, {
                        requested_at: requested_at,
                        column_query: column_query,
                    })
                    if (is_changed) {
                        refresh_column_dependents(column_query.query_id)
                    }
                }
                column_reloads.push(reload_column())
            }
            await Promise.all(column_reloads)
        })();
        (async (): Promise<void> => {
            if (focused_kyou.value && focused_kyou.value.id === kyou.id) {
                const previous = focused_kyou.value
                const column_query = find_column_query_for(kyou.id)
                const refreshed = await refresh_kyou(kyou, reload_query_of(column_query), requested_at)
                if (refreshed) {
                    focused_kyou.value = to_refreshed_row(refreshed, previous, column_query)
                }
            }
        })();
        (async (): Promise<void> => {
            const target_dialogs = opened_dialogs.value.filter(dialog => dialog.kyou.id === kyou.id)
            const dialog_reloads = target_dialogs.map(async (target_dialog): Promise<void> => {
                const column_query = find_column_query_for(kyou.id)
                const refreshed = await refresh_kyou(kyou, reload_query_of(column_query), requested_at)
                if (!refreshed) {
                    return
                }
                // await中にダイアログの開閉で並びが変わりうるので、書き戻し先はIDで取り直す。
                // 位置のまま書くと別のダイアログのkyouを差し替えてしまう
                const current_index = opened_dialogs.value.findIndex(dialog => dialog.id === target_dialog.id)
                if (current_index === -1) {
                    return
                }
                opened_dialogs.value[current_index] = {
                    ...opened_dialogs.value[current_index],
                    kyou: to_refreshed_row(refreshed, target_dialog.kyou, column_query),
                }
            })
            await Promise.all(dialog_reloads)
        })();
    }

    async function reload_list(column_index: number): Promise<void> {
        return search(column_index, querys.value[column_index], true, false, true)
    }

    // 追加した記録をその場で挿入できなかった列があるとき、再読込を促す（ADR-0424）。
    // **列を再検索しない** ―― 記録を1件足すたびに列ぶんのフル検索が走り、一覧が空になって待たされる。
    // 再読込は利用者が列の再読込ボタン・検索ボタンで行う
    function notify_reload_needed(): void {
        const messages = take_reload_needed_messages()
        if (messages.length !== 0) {
            emits('received_messages', messages)
        }
    }

    // 追加されたKyouは再検索せず、各列の正しい位置へ挿入する。
    // 再検索するとヒット集合もスクロール位置も変わるし、KyouListViewは
    // 配列参照の差し替えでフル再描画する(reload_kyou と同じ理由)
    // onRegisteredKyou は使わない。中継ハンドラ側で requested_at の値を作って
    // insert_registered_kyou を直接呼び、同じ値を変更通知にも載せる
    const { insert_registered_kyou } = useRegisteredKyouLocalInsert({
        querys: querys,
        match_kyous_list: match_kyous_list,
        onReloadNeeded: () => notify_reload_needed(),
        onColumnMutated: (query_id: string) => refresh_column_dependents(query_id),
    })

    // 列の行が増減・移動したあとに、その列を使っている件数カレンダーと Dnote を更新する
    function refresh_column_dependents(query_id: string): void {
        const column_index = querys.value.findIndex(query => query.query_id === query_id)
        if (column_index === -1 || column_index !== focused_column_index.value) {
            return
        }
        if (is_focused_kyous_list_used()) {
            update_focused_kyous_list(column_index)
        }
        // Dnoteは命令的にreloadするので、配列を変更しただけでは更新されない
        reload_dnote_for_column(column_index)
    }

    // 利用者がその場で作った新しいタグを、開いている列の検索条件へ足す。
    // デフォルトクエリは「絞らない」を tags の具体的な一覧にして保存するので、
    // タグが1つも無い時期に作られた列は tags = ["no tags"] で凍り、
    // **タグを付けて追加した記録が追加直後に一覧から消える**（エラーも警告も出ない）
    const { onRegisteredTag: note_registered_tag, onSavedTagNames, apply_new_tag_names } = useRegisteredTagColumnFilter({
        querys: querys,
        querys_backup: querys_backup,
        is_known_tag_name: (tag_name: string) => tag_exists_in_tag_struct(tag_name, props.application_config.tag_struct),
        // 再検索はしない。再検索が副作用で担っていた2つ ―― フォーカス列ならサイドバーの条件を
        // 差し替えること、列の条件を保存すること ―― をここで行う（search() と同じ順序）。
        // サイドバーの条件を古いまま残すと、次の検索で足したタグが消える
        onColumnsPatched: (patched_query_ids: Array<string>) => {
            const focused = querys.value[focused_column_index.value]
            if (focused && patched_query_ids.includes(focused.query_id)) {
                focused_query.value = focused
            }
            save_column_querys()
        },
        run_with_sidebar_search_suppressed: run_with_sidebar_search_suppressed,
    })

    // 列の条件と、保存した時点のタグ名の一覧を一緒に書く（saved-column-tag-reconcile.ts）。
    // 一覧を書かずに条件だけ保存すると、次の復元で「利用者が外したタグ」を「後から増えたタグ」と取り違えて足し直す
    function save_column_querys(): void {
        props.gkill_api.set_saved_rykv_find_kyou_querys(querys.value, props.column_state_instance_key)
        props.gkill_api.set_saved_column_known_tag_names('rykv', collect_all_tag_names(props.application_config.tag_struct), props.column_state_instance_key)
    }

    async function init(): Promise<void> {
        if (inited.value || is_restoring_columns.value) {
            return
        }
        // 再入ガードは同期で立てる。nextTickの中で立てると、その1tickの間に
        // もう一度呼ばれたときに二重初期化できてしまう
        is_restoring_columns.value = true
        return nextTick(async () => {
            // 起動条件がサイドバー自身の @inited ではなくなったので、テンプレートrefが
            // 埋まっていることを型の上では当てにできない。デフォルトクエリはApplicationConfig
            // 由来なので、空のFindKyouQueryへフォールバックするとデフォルト期間も強制非表示
            // タグも抜けた列ができる(しかもエラーは出ない)。列を作らずに戻し、
            // 次のApplicationConfig再取得でやり直せるようにする
            const sidebar = query_editor_sidebar.value
            if (!sidebar) {
                is_restoring_columns.value = false
                received_init_request.value = false
                return
            }
            const wait_promises = new Array<Promise<unknown>>()
            try {
                // スクロール位置の復元
                match_kyous_list_top_list.value = props.gkill_api.get_saved_rykv_scroll_indexs(props.column_state_instance_key)

                // 前回開いていた列があれば復元する
                const saved_querys = props.gkill_api.get_saved_rykv_find_kyou_querys(props.column_state_instance_key)
                // 意味検索のモデルを外した後に残った「意味」の条件は、ワード検索に読み替える（use-mi-columns.ts と対）
                saved_querys.forEach(query => replace_unusable_semantic_text(query, props.application_config))
                // 保存した後に増えたタグ（他の端末・MCP・メモ帳で作ったもの）を列の条件へ足す。
                // 足さないと、タグが無い時期に作った列が ["no tags"] のまま凍り、タグの付いた記録が出ない
                // （saved-column-tag-reconcile.ts。use-mi-columns.ts と対）
                const reconciled_saved_tags = reconcile_saved_column_tags(saved_querys,
                    props.gkill_api.get_saved_column_known_tag_names('rykv', props.column_state_instance_key),
                    props.application_config.tag_struct)
                default_query.value = sidebar.get_default_query()!.clone()
                default_query.value.query_id = props.gkill_api.generate_uuid()
                if (saved_querys.length.valueOf() === 0) {
                    const cloned_default_query = default_query.value.clone()
                    cloned_default_query.query_id = props.gkill_api.generate_uuid()
                    saved_querys.push(cloned_default_query)
                }

                // 空の列を先に確定させる。hot reloadのON/OFFで分けずここで作る。
                // 検索を投げながら1本ずつ足すと「列が確定した瞬間」が定義できず、
                // 復元中にユーザが列を足したとき search(i, ...) の固定indexと衝突する。
                // querys_backup も先に埋める(サイドバーから自動で起きる余分なイベントが
                // search() の deep_equals 早期returnで無視される)
                querys.value = saved_querys.concat()
                querys_backup.value = saved_querys.map(query => query.clone())
                match_kyous_list.value = saved_querys.map(() => new Array<Kyou>())
                // 補正した列は保存し直す。補正の有無にかかわらず、今のタグ一覧を「保存時の一覧」として書く
                // （次に復元するとき、ここから後に増えたタグだけを足すため）
                if (reconciled_saved_tags) {
                    props.gkill_api.set_saved_rykv_find_kyou_querys(querys.value, props.column_state_instance_key)
                }
                props.gkill_api.set_saved_column_known_tag_names('rykv', collect_all_tag_names(props.application_config.tag_struct), props.column_state_instance_key)

                // focused_queryの差し替えはサイドバーのprops同期を誘発するので抑止で包む。
                // 初期化の間じゅう skip_search_this_tick を立てっぱなしにしてはいけない
                // (機械的なemitが1つ届いただけで onSidebarUpdatedQuery が消費してしまい、
                //  抑止が途中で解ける)。抑止はこのコールバック式だけを使う
                run_with_sidebar_search_suppressed(() => {
                    focused_column_index.value = 0
                    focused_query.value = querys.value[0]
                })

                // ここで画面を見せる。初期検索の完了は待たない。
                // 待つと検索が1本でも解決しないだけで画面全体が固まる。
                // 進行は列ごとのスピナーとフッタの「取得中」で見せる
                // (drawer_mode_is_mobile は app_content_width の computed。ここでは触らない)
                // サイドバーを出さない出力では閉じたままにする。
                // コンポーネント自体は mount しておく（init() が ref を要る）
                drawer.value = props.is_sidebar_available && props.app_content_width.valueOf() >= 760
                inited.value = true
                is_loading.value = false

                if (props.application_config.rykv_hot_reload) {
                    for (let i = 0; i < saved_querys.length; i++) {
                        await nextTick(() => {
                            // 復元は「位置を保つ再検索」。preserve_scrollを渡し忘れると
                            // search()がscroll_to(0)を呼んで保存済みの復元先を上書きする
                            // 列のスピナーとスクロールは search() の世代番号の比較で管理する（成功・エラー・例外の
                            // どれでも search() が自分で元に戻す）。ここで後始末を足してはいけない ——
                            // 初期検索の途中で検索し直すと、中断されてすぐ戻った初期検索の後始末が
                            // 新しい検索のスピナーを消してしまう（use-mi-columns.ts と対）
                            wait_promises.push(search(i, saved_querys[i], true, false, true))
                        })
                    }
                }
            } finally {
                Promise.all(wait_promises).then(() => {
                    is_restoring_columns.value = false
                })
                nextTick(() => {
                    const refreshed_default_query = query_editor_sidebar.value?.get_default_query()
                    if (refreshed_default_query) {
                        default_query.value = refreshed_default_query.clone()
                    }
                })
            }
        })
    }

    // 期間を細かく分けて複数回 get_kyous を送ることはしない（2026-08-18 に入れて翌日取りやめた）。
    // 経緯と実測: documents/adr/0401-do-not-split-search-window-in-client.md
    // 初期化トリガが @inited ではなく ApplicationConfig.is_loaded である理由:
    // documents/adr/0407-init-on-application-config-loaded.md
    async function search(column_index: number, query: FindKyouQuery, force_search?: boolean, update_cache?: boolean, preserve_scroll?: boolean): Promise<void> {
        const query_id = query.query_id
        // この列の最新の検索だけが結果を書き戻せるようにする世代番号。
        // 検索中に同じ列で条件が変更されたら、最後の検索条件の結果だけを表示する
        let seq = -1
        const is_current = () => seq !== -1 && search_seqs.get(query_id) === seq
        // 検索する。Tickでまとめる
        try {
            if (!force_search) {
                if (deep_equals(querys_backup.value[column_index], query)) {
                    return
                }
            }

            seq = (search_seqs.get(query_id) ?? 0) + 1
            search_seqs.set(query_id, seq)
            // 番号を割り当てた回だけ数える。deep_equalsの早期returnはseq=-1のままなので数えない
            running_search_count.value++

            // フォーカス列の検索のときだけDnoteを止める。他列の検索で集計中の内容を消さない。
            // 止めるのは実際に検索することが確定した後。deep_equalsの早期returnより前に
            // 止めると、無変更のupdated_query(クリア操作等)でDnoteを消したまま誰も再集計しない
            if (column_index === focused_column_index.value) {
                dnote_reload_seq.value++
                await dnote_view.value?.abort()
                // await(Dnote abort)の間に close_list_view の splice が走ると位置インデックスが
                // 古くなるので query_id から取り直す。放置すると下の 591/593/604/612 の書き戻しが
                // 別の列を上書きし、query_id 重複による誤配送になる（finally が running_search_count を戻す）。
                // use-mi-columns.ts は Dnote が無く await しないので非該当＝rykv 固有の対処。
                column_index = querys.value.findIndex(q => q.query_id === query_id)
                if (column_index === -1) {
                    return
                }
            }

            querys.value[column_index] = query
            // バックアップは複製で持つ。同じ参照だと後からの変更が両方に反映されて差分を検知できなくなる
            querys_backup.value[column_index] = query.clone()
            // 検索し直した列の地図は、選んでいた日から検索条件の期間へ戻す
            if (gps_log_map_picked.value?.query_id === query_id) {
                clear_gps_log_map_day()
            }
            // フォーカス列の検索だけがサイドバーの表示対象(focused_query)を更新する。
            // 無条件に更新すると全列リロード等でサイドバーが別列の条件に書き換わり、
            // そのquery_idを引き継いだ編集が列間のquery_id重複(結果の誤配送)を生む。
            // 差し替えはサイドバーのprops同期を誘発するので、自動で起きる余分なイベントを1回分抑止する
            if (column_index === focused_column_index.value) {
                run_with_sidebar_search_suppressed(() => {
                    focused_query.value = query
                })
            }

            save_column_querys()

            focused_column_checked_kyous.value = []

            // 前の検索処理を中断する
            abort_controllers.get(query_id)?.abort()
            semantic_pending_counts.value.delete(query_id)
            semantic_locations.delete(query_id)
            semantic_scores.delete(query_id)

            if (match_kyous_list.value[column_index]) {
                match_kyous_list.value[column_index] = []
            }

            nextTick(() => {
                if (!is_current()) {
                    return
                }
                const kyou_list_view = get_kyou_list_view(query_id)
                if (kyou_list_view) {
                    if (inited.value && !preserve_scroll) {
                        kyou_list_view.scroll_to(0)
                    }
                    ((async () => kyou_list_view.set_loading(true))());
                }
            })

            // SWキャッシュの削除は検索1回につき1度だけ
            if (update_cache) {
                await delete_gkill_kyou_cache(null)
            } else {
                await props.gkill_api.delete_updated_gkill_caches()
            }
            if (!is_current()) {
                return
            }

            const base_query = query.clone()
            base_query.parse_words_and_not_words()
            if (update_cache) {
                base_query.update_cache = true
            }

            const req = new GetKyousRequest()
            abort_controllers.set(query_id, req.abort_controller)
            req.query = base_query

            const res: GetKyousResponse = await props.gkill_api.get_kyous(req)

            if (!is_current()) {
                return
            }

            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                // エラー時もスピナーを解除する。解除しないと列が読み込み中のまま残る
                nextTick(() => get_kyou_list_view(query_id)?.set_loading(false))
                return
            }
            if (res.messages && res.messages.length !== 0) {
                emits('received_messages', res.messages)
            }

            // 検索後の列位置を取得する
            column_index = -1
            for (let i = 0; i < querys.value.length; i++) {
                const current_query = querys.value[i]
                if (current_query.query_id === query_id) {
                    column_index = i
                    break
                }
            }

            if (column_index === -1) {
                return
            }

            const scores = res.semantic_scores ?? {}
            // 検索している間にアイコンで並び順を変えていたら、届いた結果（頼んだときの順）を今の順に並べ直す
            const sort_type = effective_kyou_sort_type(querys.value[column_index])
            match_kyous_list.value[column_index] = sort_type === effective_kyou_sort_type(base_query)
                ? res.kyous
                : to_sorted_kyous(res.kyous, sort_type, scores)
            semantic_scores.set(query_id, scores)
            searched_counts.set(query_id, (searched_counts.get(query_id) ?? 0) + 1)
            semantic_pending_counts.value.set(query_id, res.semantic_pending_count ?? 0)
            semantic_locations.set(query_id, res.semantic_locations ?? {})

            // フォーカス列以外の検索完了でfocused_kyous_listを書き換えない
            if (column_index !== -1 && column_index === focused_column_index.value
                && is_focused_kyous_list_used()) {
                update_focused_kyous_list(column_index)
            }
            await nextTick(() => {
                if (!is_current()) {
                    return
                }
                const kyou_list_view = get_kyou_list_view(query_id)
                if (kyou_list_view) {
                    ((async () => kyou_list_view.set_loading(false))());
                    if (inited.value) {
                        if (preserve_scroll) {
                            kyou_list_view.scroll_to(match_kyous_list_top_list.value[column_index] ?? 0)
                        } else {
                            kyou_list_view.scroll_to(0)
                        }
                    }
                }
                // 抑止を解除するのは本来 run_with_sidebar_search_suppressed の1tick。
                // ここは「検索が終わったのに抑止が残っている」場合に解除するための保険
                skip_search_this_tick.value = false
                if (column_index === focused_column_index.value) {
                    reload_dnote_for_column(column_index)
                }
            })
        } catch (err: unknown) {
            // 中断（画面を離れた・後発の検索に差し替わった）は正常なので出さない
            log_unless_aborted(err)
            // abort含め例外時はloading状態を解除する（ただし新しいsearchが開始されていない場合のみ）
            if (is_current()) {
                nextTick(() => get_kyou_list_view(query_id)?.set_loading(false))
            }
        } finally {
            // 番号を割り当てた回だけ減らす。増やしたのと同じ条件にする
            if (seq !== -1) {
                running_search_count.value--
            }
        }
    }

    async function close_list_view(column_index: number): Promise<void> {
        return nextTick(() => {
            // ここでの書き込み(focused_column_index・列配列のsplice)はサイドバーの
            // props(focused_query)に触れないので抑止は不要。抑止が要るのは
            // focused_queryを差し替える下のfocus_columnだけ
            const closed_query = querys.value[column_index]
            const focused_index_before_close = focused_column_index.value
            focused_column_index.value = -1

            querys.value.splice(column_index, 1)
            querys_backup.value.splice(column_index, 1)

            if (closed_query) {
                // 実行中の検索は中断し、世代番号の表からも消す。遅れて届いた結果は世代番号の比較で破棄される
                abort_controllers.get(closed_query.query_id)?.abort()
                abort_controllers.delete(closed_query.query_id)
                search_seqs.delete(closed_query.query_id)
                semantic_pending_counts.value.delete(closed_query.query_id)
                semantic_locations.delete(closed_query.query_id)
                semantic_scores.delete(closed_query.query_id)
                searched_counts.delete(closed_query.query_id)
            }

            match_kyous_list.value.splice(column_index, 1)
            match_kyous_list_top_list.value.splice(column_index, 1)

            save_column_querys()
            props.gkill_api.set_saved_rykv_scroll_indexs(match_kyous_list_top_list.value, props.column_state_instance_key)
            nextTick(() => {
                // 閉じた列の最近傍の列へフォーカスを移す。
                // 削除で-1にしてあるのでfocus_columnが「切り替わった」と判定しDnoteを再集計する
                const next_focused_index = Math.max(0, Math.min(
                    focused_index_before_close > column_index ? focused_index_before_close - 1 : focused_index_before_close,
                    querys.value.length - 1,
                ))
                run_with_sidebar_search_suppressed(() => {
                    focus_column(next_focused_index)
                })
            })
        })
    }

    function add_list_view(query?: FindKyouQuery): void {
        match_kyous_list.value.push(new Array<Kyou>())
        match_kyous_list_top_list.value.push(0)
        // 初期化されていないときはDefaultQueryがない。
        // その場合は初期値のFindKyouQueryをわたして初期化してもらう
        const dq = query_editor_sidebar.value?.get_default_query()?.clone()
        if (query) {
            querys.value.push(query)
            focused_query.value = query
        } else if (dq) {
            dq.query_id = props.gkill_api.generate_uuid()
            querys.value.push(dq)
            focused_query.value = dq
        } else {
            const query = new FindKyouQuery()
            query.query_id = props.gkill_api.generate_uuid()
            querys.value.push(query)
            focused_query.value = query
        }
        if (inited.value) {
            // 列追加もフォーカス切り替えなのでDnoteを追従させる
            focus_column(querys.value.length - 1)
        }
        save_column_querys()
        props.gkill_api.set_saved_rykv_scroll_indexs(match_kyous_list_top_list.value, props.column_state_instance_key)
    }

    async function clicked_kyou_in_list_view(column_index: number, kyou: Kyou): Promise<void> {
        focused_kyou.value = kyou
        focused_column_index.value = column_index

        const update_target_column_indexs = new Array<number>()
        for (let i = 0; i < querys.value.length; i++) {
            if (querys.value[i].is_focus_kyou_in_list_view) {
                update_target_column_indexs.push(i)
            }
        }

        for (let i = 0; i < update_target_column_indexs.length; i++) {
            const target_column_index = update_target_column_indexs[i]
            if (inited.value && column_index !== target_column_index) {
                get_kyou_list_view(querys.value[target_column_index].query_id)?.scroll_to_time(kyou.related_time)
            }
        }
    }

    /** 地図の期間を「その時刻の属する日」にし、マーカーをその時刻へ立てる */
    function focus_gps_log_map_on(time: Date): void {
        gps_log_map_picked.value = { query_id: gps_log_map_query.value?.query_id ?? '', time }
        gps_log_map_marker_time.value = time
    }

    /** 選んだ日を外して、地図を検索条件の期間へ戻す */
    function clear_gps_log_map_day(): void {
        gps_log_map_picked.value = null
    }

    function onFocusedKyouFromSubView(kyou: Kyou): void {
        focused_kyou.value = kyou
        focus_gps_log_map_on(kyou.related_time)
        if (inited.value && kyou_list_views.value) {
            for (let i = 0; i < querys.value.length; i++) {
                if (querys.value[i].is_focus_kyou_in_list_view) {
                    get_kyou_list_view(querys.value[i].query_id)?.scroll_to_time(kyou.related_time)
                }
            }
        }
    }

    async function update_check_kyous(_kyou: Array<Kyou>, _is_checked: boolean): Promise<void> {
        throw new Error('Not implemented')
    }

    // ── Template event handlers ──

    function toggle_drawer(): void {
        if (inited.value) { drawer.value = !drawer.value }
    }

    async function toggle_dnote(): Promise<void> {
        await dnote_view.value?.abort()
        is_show_dnote.value = !is_show_dnote.value
    }

    function onSidebarRequestedSearch(update_cache: boolean): void {
        const column_index = focused_column_index.value
        const base_query = querys.value[column_index]
        if (!base_query) {
            return
        }
        // 検索ボタンはサイドバーに今見えている条件で検索する。
        // hot reload OFFでは編集が列のクエリに保存されていないため、保存済みクエリではなく
        // サイドバーから現在値を組み立てる(query_idは列のものを引き継ぐ)
        const current_query = query_editor_sidebar.value?.generate_query(base_query.query_id) ?? base_query
        nextTick(() => search(column_index, current_query, true, update_cache))
    }

    function onSidebarUpdatedQuery(new_query: FindKyouQuery): void {
        // 「初期化が終わるまで捨てる」ガードは置かない。初期検索の実行中でも
        // ユーザの編集は通してよく、むしろ通すのが正しい。復元検索とユーザ検索は
        // 同じ query_id を共有するので、search() の abort_controllers が復元を中断し、
        // search_seqs の世代番号の比較が遅れて届いた復元結果を捨てる(=ユーザが勝つ)。
        // サイドバーから自動で起きる余分なイベントは emits_current_query の値比較ガードと
        // search() の deep_equals 早期returnで無視される
        if (skip_search_this_tick.value || !props.application_config.rykv_hot_reload) {
            nextTick(() => skip_search_this_tick.value = false)
            return
        }
        // どの列宛ての編集かはquery_idで解決する。focused_column_indexだけを信用すると、
        // フォーカス切り替えと編集が交錯したときに別列へ書き込んでしまう
        const column_index = querys.value.findIndex(q => q.query_id === new_query.query_id)
        if (column_index === -1) {
            return
        }
        search(column_index, new_query)
    }

    function onColumnScrollList(index: number, scroll_top: number): void {
        // 検索中の列のスクロール通知は、リストを空にした副作用で届く機械的なもの。
        // 取り込むと preserve_scroll の復元先が0で上書きされ、そのまま保存位置にも残る
        const column_query = querys.value[index]
        if (column_query && get_kyou_list_view(column_query.query_id)?.get_is_loading()) {
            return
        }
        match_kyous_list_top_list.value[index] = scroll_top
        props.gkill_api.set_saved_rykv_scroll_indexs(match_kyous_list_top_list.value, props.column_state_instance_key)
    }

    function onColumnClickedListView(index: number): void {
        run_with_sidebar_search_suppressed(() => {
            focus_column(index)
        })
    }

    function onColumnClickedKyou(index: number, kyou: Kyou): void {
        run_with_sidebar_search_suppressed(() => {
            focus_column(index)
        })
        clicked_kyou_in_list_view(index, kyou)
        focus_gps_log_map_on(kyou.related_time)
    }

    function onColumnRequestedChangeFocusKyou(index: number, is_focus: boolean): void {
        run_with_sidebar_search_suppressed(() => {
            focused_column_index.value = index
            const query = querys.value[index].clone()
            query.is_focus_kyou_in_list_view = is_focus
            querys.value.splice(index, 1, query)
            querys_backup.value.splice(index, 1, query.clone())
            // サイドバーの表示対象も差し替え後のクエリへ揃える
            focused_query.value = query
        })
    }

    function onColumnRequestedSearch(index: number): void {
        run_with_sidebar_search_suppressed(() => {
            focused_column_index.value = index
            const query = querys.value[index].clone()
            querys.value.splice(index, 1, query)
            querys_backup.value.splice(index, 1, query.clone())
        })
        reload_list(index)
    }

    function onColumnRequestedChangeImageOnlyView(index: number, is_image_only: boolean): void {
        run_with_sidebar_search_suppressed(() => {
            focused_column_index.value = index
            const query = querys.value[index].clone()
            query.is_image_only = is_image_only
            querys.value.splice(index, 1, query)
            querys_backup.value.splice(index, 1, query.clone())
        })
        search(index, querys.value[index], true)
    }

    // 並び順のアイコン。再検索せず、手元の記録を並べ替えて先頭へ戻す（ADR-0121）
    function onColumnRequestedChangeSortType(index: number, sort_type: KyouSortType): void {
        const query = querys.value[index].clone()
        query.sort_type = sort_type
        query.is_sort_type_selected = true
        run_with_sidebar_search_suppressed(() => {
            querys.value.splice(index, 1, query)
            querys_backup.value.splice(index, 1, query.clone())
            focus_column(index)
        })
        save_column_querys()
        // 検索中の列は空なので何も起きない。届いた結果は search() が今の並び順に並べ直す
        if (match_kyous_list.value[index]) {
            sort_kyous_in_place(match_kyous_list.value[index], sort_type, semantic_scores.get(query.query_id))
        }
        match_kyous_list_top_list.value[index] = 0
        props.gkill_api.set_saved_rykv_scroll_indexs(match_kyous_list_top_list.value, props.column_state_instance_key)
        get_kyou_list_view(query.query_id)?.scroll_to(0)
    }

    // 列の中のダイアログで追加した記録を取得できなかったとき（追加の処理で失敗したときに来る所）。
    // 再検索せず再読込を促す（ADR-0424）。列の再読込ボタンは requested_search で別の経路
    function onColumnRequestedReloadList(_index: number): void {
        notify_reload_needed()
    }

    function onRequestedFocusTime(time: Date): void {
        focused_time.value = time
        focus_gps_log_map_on(time)
    }

    // 件数カレンダーのカレンダー表示で記録を押したとき、フォーカス列をその記録まで送る。
    // 送り方は一覧の既存の scroll_to_kyou（id で行を探して scrollToIndex）。カレンダーが渡すのは
    // focused_kyous_list（= フォーカス列の配列）の行なので、送る先もフォーカス列。
    // use-rykv-columns.ts と use-mi-columns.ts で対称（gkill-client-columns スキル）
    function onCalendarRequestedScrollToKyou(kyou: Kyou): void {
        const focused_column_query = querys.value[focused_column_index.value]
        if (!focused_column_query || !inited.value) {
            return
        }
        void get_kyou_list_view(focused_column_query.query_id)?.scroll_to_kyou(kyou)
    }

    function onGpsLogMapRequestedFocusTime(time: Date): void {
        focused_time.value = time
    }

    // 地図の日付ピッカーで選んだ日を地図に映す。検索条件と一覧は動かさない（地図だけ別の日を見たいときのため）。
    function onGpsLogMapRequestedChangeDate(date: Date): void {
        focus_gps_log_map_on(date)
    }

    function onAddColumnClick(): void {
        // add_list_viewはfocused_queryを差し替えるので抑止で包む
        run_with_sidebar_search_suppressed(() => {
            add_list_view()
        })
        if (props.application_config.rykv_hot_reload) {
            search(querys.value.length - 1, querys.value[querys.value.length - 1], true)
        }
    }

    /**
     * 「類似検索」。選んだ記録に近い順の列を右端に開く。同じ記録の列がもうあれば、そこへ移る。
     * 列の条件を変えても勝手に検索しない設定でも、ここでは検索する（開いてすぐ結果を見るための列なので）。
     * 列で開くのはこの画面だけ。タスクの画面を含むほかの画面は、ダイアログで開く
     */
    function open_similar_kyous_column(kyou_id: string): void {
        const opened_index = querys.value.findIndex(query => query.similar_kyou_id === kyou_id)
        if (opened_index !== -1) {
            run_with_sidebar_search_suppressed(() => {
                focus_column(opened_index)
            })
            scroll_to_column(querys.value[opened_index].query_id)
            return
        }
        const default_query = query_editor_sidebar.value?.get_default_query()
        if (!default_query) {
            return
        }
        const query = build_similar_kyous_column_query(kyou_id, default_query, props.application_config)
        query.query_id = props.gkill_api.generate_uuid()
        // add_list_viewはfocused_queryを差し替えるので抑止で包む
        run_with_sidebar_search_suppressed(() => {
            add_list_view(query)
        })
        void search(querys.value.length - 1, query, true)
        scroll_to_column(query.query_id)
    }

    /** 列が画面の外にあれば、見えるところまで横に送る */
    function scroll_to_column(query_id: string): void {
        nextTick(() => document.getElementById(query_id + '_kyou_list_view')
            ?.scrollIntoView({ behavior: 'smooth', inline: 'nearest', block: 'nearest' }))
    }

    function open_rykv_dialog(kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload): void {
        if (kind === 'similar_kyous') {
            open_similar_kyous_column(kyou.id)
            return
        }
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

    // ── Requests to the wrapper ──
    // 編集系のダイアログは外側のビューが持っている。列からは直接開けないので依頼だけ emit する
    function request_kftl_dialog(): void {
        emits('requested_show_kftl_dialog')
    }

    function request_save_clipboard_to_file_dialog(): void {
        emits('requested_show_save_clipboard_to_file_dialog')
    }

    // ── Event relay objects ──
    const crudRelayHandlers = {
        'deleted_kyou': (kyou: Kyou) => { onDeletedKyou(kyou); publish_kyou_change({ kind: 'deleted', kyou: kyou }, new_reload_batch()) },
        'deleted_tag': (tag: Tag) => emits('deleted_tag', tag),
        'deleted_text': (text: Text) => emits('deleted_text', text),
        'deleted_notification': (notification: Notification) => emits('deleted_notification', notification),
        'registered_kyou': (kyou: Kyou) => {
            // 再取得を1回にまとめるためのキーはここで作る。ホスト側で作ると
            // kyou-reload.ts のまとめる条件に間に合わず、画面の枚数ぶん通信する
            const requested_at = new_reload_batch()
            void insert_registered_kyou(kyou, requested_at)
            emits('registered_kyou', kyou)
            publish_kyou_change({ kind: 'registered', kyou: kyou }, requested_at)
        },
        'registered_tag': (tag: Tag) => {
            // **「未知だったか」は emit より前に、同期で決めること。**
            // emit 先(use-rykv-page.ts)の check_tag_update がタグツリーへ足したあとでは、
            // 「利用者がついさっき作った」ことを二度と知れない
            if (note_registered_tag(tag)) {
                // 未知と判定した発生元だけが配る。受け手は判定をやり直さない
                publish_kyou_change({ kind: 'registered_tag', tag_name: tag.tag }, new_reload_batch())
            }
            emits('registered_tag', tag)
        },
        'registered_text': (text: Text) => emits('registered_text', text),
        'registered_notification': (notification: Notification) => emits('registered_notification', notification),
        'updated_kyou': (kyou: Kyou) => {
            const requested_at = new_reload_batch()
            void reload_kyou(kyou, requested_at)
            emits('updated_kyou', kyou)
            publish_kyou_change({ kind: 'reload', kyou: kyou }, requested_at)
        },
        'updated_tag': (tag: Tag) => emits('updated_tag', tag),
        'updated_text': (text: Text) => emits('updated_text', text),
        'updated_notification': (notification: Notification) => emits('updated_notification', notification),
        'received_errors': (errors: Array<GkillError>) => emits('received_errors', errors),
        'received_messages': (messages: Array<GkillMessage>) => emits('received_messages', messages),
    }

    /** メモ帳の保存で付いたタグ。ラッパは `saved_kyou_by_kftl` を親へ emit する前に呼ぶこと（registered_tag と同じ理由） */
    function note_saved_tag_names(tag_names: Array<string>): void {
        for (const tag_name of onSavedTagNames(tag_names)) {
            publish_kyou_change({ kind: 'registered_tag', tag_name: tag_name }, new_reload_batch())
        }
    }

    const allColumnsRequestHandlers = {
        'requested_reload_kyou': (kyou: Kyou) => {
            const requested_at = new_reload_batch()
            void reload_kyou(kyou, requested_at)
            publish_kyou_change({ kind: 'reload', kyou: kyou }, requested_at)
        },
        // 追加した記録を取得できなかったとき（追加の処理で失敗したときに来る所）。列は再検索せず再読込を促す（ADR-0424）。
        // 通知は配る ―― 実行中（playing）と打刻メモ帳は今までどおり自分で取り直す
        'requested_reload_list': () => {
            notify_reload_needed()
            publish_kyou_change({ kind: 'reload_list' }, new_reload_batch())
        },
        'requested_update_check_kyous': (kyous: Array<Kyou>, checked: boolean) => update_check_kyous(kyous, checked),
    }

    const subViewFocusHandlers = {
        'focused_kyou': (kyou: Kyou) => onFocusedKyouFromSubView(kyou),
        'clicked_kyou': (kyou: Kyou) => onFocusedKyouFromSubView(kyou),
    }

    const rykvDialogRelayHandlers = {
        'requested_open_rykv_dialog': (kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload) => open_rykv_dialog(kind, kyou, payload),
    }


    // ── 画面間の変更通知 ──
    // ポート(rudbeckia)で複数の画面を並べているとき、ここで起きた変更を他の画面へ配る。
    // チャネルが null（単独ページ）なら何も起きない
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
        apply_deleted: (kyou) => apply_deleted_kyou(kyou),
        // 他の画面で、追加した記録を取得できなかった。再検索せず再読込を促す（同じ通知は表示中1枚だけに抑えられる）
        apply_reload_list: () => notify_reload_needed(),
        // 他の画面で新しく作られたタグ。**既知判定はやり直さない**
        // （届く頃には発生元の check_tag_update がツリーへ足し終えている）
        apply_registered_tag: (tag_names) => apply_new_tag_names(tag_names),
    })

    // ── Keyboard shortcut ──
    // useScopedEnterForKFTL / useScopedCtrlVForClipboard は window にキャプチャで登録するので、
    // ポート(rudbeckia)で4画面ぶん登録すると1回の Enter でメモ帳が4枚開く。
    // ホストされているとき（と HTML 出力）は false を渡してもらう
    const enable_enter_shortcut = computed(() => props.enable_keyboard_shortcuts)
    useScopedEnterForKFTL(rykv_root, request_kftl_dialog, enable_enter_shortcut)
    useScopedCtrlVForClipboard(rykv_root, request_save_clipboard_to_file_dialog, enable_enter_shortcut)

    // ── Return ──
    return {
        // Template refs
        rykv_root,
        query_editor_sidebar,
        dnote_view,
        kyou_list_views,
        kyou_detail_view_element,

        // State
        opened_dialogs,
        querys,
        match_kyous_list,
        semantic_locations,
        focused_query,
        focused_column_index,
        focused_kyous_list,
        focused_kyou,
        focused_column_checked_kyous,
        gps_log_map_start_time,
        gps_log_map_end_time,
        gps_log_map_marker_time,
        gps_log_map_query,
        gps_log_map_searched_count,
        gps_log_map_mode,
        is_gps_log_map_day_picked,
        clear_gps_log_map_day,
        dnote_query,
        is_show_kyou_detail_view,
        is_show_kyou_count_calendar,
        is_show_gps_log_map,
        is_show_dnote,
        drawer,
        drawer_mode_is_mobile,
        is_compact_app_bar,
        column_width,
        default_query,
        is_loading,
        inited,
        is_restoring_columns,
        kyou_detail_view_width,
        ryuu_pane_height_px,
        ryuu_pane_width_px,
        kyou_detail_view_height_px,
        kyou_detail_view_base_width_px,
        app_content_width_px,
        overlay_target_min_width_px,

        // Computed
        kyou_list_view_height,
        is_view_ready,
        focused_semantic_pending_count,

        // Template event handlers
        toggle_drawer,
        toggle_dnote,
        onSidebarRequestedSearch,
        onSidebarUpdatedQuery,
        onColumnScrollList,
        onColumnClickedListView,
        onColumnClickedKyou,
        onColumnRequestedChangeFocusKyou,
        onColumnRequestedSearch,
        onColumnRequestedChangeImageOnlyView,
        onColumnRequestedChangeSortType,
        onColumnRequestedReloadList,
        onRequestedFocusTime,
        onCalendarRequestedScrollToKyou,
        onGpsLogMapRequestedFocusTime,
        onGpsLogMapRequestedChangeDate,
        onAddColumnClick,
        onFocusedKyouFromSubView,
        close_list_view,
        open_rykv_dialog,
        close_rykv_dialog,
        reload_kyou,
        reload_list,
        insert_registered_kyou,
        update_check_kyous,

        // Event relay objects
        crudRelayHandlers,
        allColumnsRequestHandlers,
        note_saved_tag_names,
        subViewFocusHandlers,
        rykvDialogRelayHandlers,
    }
}
