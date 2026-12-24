
// 列を query_id で見分ける理由と、ID を発行し直すと検索結果が別の列に届く経緯:
// documents/adr/0405-column-identity-query-id.md
import { log_unless_aborted } from '@/classes/abort-error'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { computed, nextTick, onBeforeUnmount, type Ref, ref, type ShallowReactive, shallowReactive, toRaw, watch } from 'vue'
import type { SemanticLocation } from '@/classes/semantic-location'
import { Kyou } from '@/classes/datas/kyou'
import type { MiColumnsViewEmits } from '@/pages/views/mi-columns-view-emits'
import type { MiColumnsViewProps } from '@/pages/views/mi-columns-view-props'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import { GetKyousResponse } from '@/classes/api/req_res/get-kyous-response'
import moment from 'moment'
import { deep_equals } from '@/classes/deep-equals'
import { useScopedEnterForKFTL } from '@/classes/use-scoped-enter-for-kftl'
import { useScopedCtrlVForClipboard } from '@/classes/use-scoped-ctrl-v-for-clipboard'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import { Tag } from '@/classes/datas/tag'
import { Mi } from '@/classes/datas/mi'
import { MiReKyou } from '@/classes/datas/mi-re-kyou'
import { UpdateMiRequest } from '@/classes/api/req_res/update-mi-request'
import { UpdateMiReKyouRequest } from '@/classes/api/req_res/update-mi-re-kyou-request'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import { new_reload_batch, refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import type { KyouChange } from '@/classes/kyou-change-bus'
import { useKyouChangeSubscriber } from '@/classes/use-kyou-change-subscriber'
import { useRegisteredKyouLocalInsert } from '@/classes/use-registered-kyou-local-insert'
import { useRegisteredTagColumnFilter } from '@/classes/use-registered-tag-column-filter'
import { take_reload_needed_messages } from '@/classes/reload-needed-notice'
import { tag_exists_in_tag_struct } from '@/classes/tag-struct'
import { apply_mi_projection, has_mi_sort_key, insert_kyou_sorted, reload_query_of, remove_kyou_from_list_by_id, to_refreshed_row } from '@/classes/kyou-local-insert'
import type { OpenedRykvDialog, RykvDialogKind, RykvDialogPayload } from '@/pages/views/rykv-dialog-kind'
import type { ComponentRef } from '@/classes/component-ref'
import { MI_ALL_BOARD_KEY } from '@/classes/mi-board-names'
import { collect_all_tag_names, reconcile_saved_column_tags } from '@/classes/saved-column-tag-reconcile'
import { replace_unusable_semantic_text } from '@/classes/semantic-text-fallback'
import type { Text } from '@/classes/datas/text'
import type { Notification } from '@/classes/datas/notification'

// ドラッグ&ドロップで受け取ったJSONからMiにコピーしてよいフィールド。
// 内容は Mi.clone() が複製しているフィールドと同じ
const MI_DROP_ALLOWED_KEYS = new Set([
    "is_deleted", "id", "rep_name", "related_time", "data_type",
    "create_time", "create_app", "create_device", "create_user",
    "update_time", "update_app", "update_user", "update_device",
    "title", "is_checked", "board_name",
    "limit_time", "estimate_start_time", "estimate_end_time",
])

// MiReKyou用。MiReKyouはtitleを持たず、代わりにtarget_idを持つ
const MI_REKYOU_DROP_ALLOWED_KEYS = new Set([
    "is_deleted", "id", "rep_name", "related_time", "data_type",
    "create_time", "create_app", "create_device", "create_user",
    "update_time", "update_app", "update_user", "update_device",
    "target_id", "is_checked", "board_name",
    "limit_time", "estimate_start_time", "estimate_end_time",
])

// DataTransferのJSONは外部由来なので、許可したフィールド以外は捨てる
function parse_dropped_task<T extends object>(json: unknown, instance: T, allowed_keys: Set<string>): T {
    if (json === null || typeof json !== 'object') {
        return instance
    }
    // 許可キーだけをコピーする。値の型までは分からないので、
    // 書き込む所だけを Record<string, unknown> として扱う（any は使わない）
    const source = json as Record<string, unknown>
    const target = instance as unknown as Record<string, unknown>
    for (const key of Object.keys(source)) {
        if (!allowed_keys.has(key)) {
            continue
        }
        target[key] = source[key]

        // 時刻はDate型に変換
        const value = target[key]
        if (key.endsWith("time") && value) {
            target[key] = new Date(value as string | number | Date)
        }
    }
    return instance
}

/**
 * mi（タスク画面）の列の処理。
 *
 * **どのモードで使われているかを判定しない。** 普段使う mi（`mi-view.vue` + `use-mi-view.ts`）と
 * HTML 出力（`exported-mi-view.vue`）の2つの外側のビューが同じ列の子をホストし、
 * 「何ができるか」を props のリテラルで渡す（`mi-columns-view-props.ts`）。
 * **この中で「出力かどうか」を判定してはいけない。**
 *
 * 共有ページは列の処理を一切使わないので、別実装（`shared-mi-view.vue` +
 * `use-shared-mi-view.ts`）になっている。
 *
 * rykv の対になる実装は `use-rykv-columns.ts`（コピー由来の対称実装。
 * **修正は必ず両方へ**）。経緯と却下案は
 * documents/adr/0418-split-rykv-views-by-mode.md と
 * documents/adr/0420-split-mi-views-by-mode.md。
 */
// バーの切り替えボタンを「…」にまとめる画面幅（これより狭いとき）
const COMPACT_APP_BAR_WIDTH = 600
// 記録1件の幅と、KyouListView がその外側に足す幅（縦のスクロールバーのぶん）。
// 合計の 408 は、画像だけの一覧を2列で出したときの幅（200 × 2 + 8）と同じ
const COLUMN_WIDTH = 400
const COLUMN_SCROLLBAR_WIDTH = 8

export function useMiColumns(options: {
    props: MiColumnsViewProps,
    emits: MiColumnsViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const mi_root = ref<HTMLElement | null>(null)
    const query_editor_sidebar = ref<ComponentRef | null>(null)
    // 列ごとに1つ。v-for の ref なので配列で来る
    const kyou_list_views = ref<Array<ComponentRef> | null>(null)

    // ── State refs ──
    const opened_dialogs: Ref<Array<OpenedRykvDialog>> = ref([])
    // ボードのドラッグ&ドロップ移動が進行中か
    const is_moving_board_task = ref(false)

    const querys: Ref<Array<FindKyouQuery>> = ref([new FindKyouQuery()])
    const querys_backup: Ref<Array<FindKyouQuery>> = ref(new Array<FindKyouQuery>()) // 更新検知用バックアップ
    const match_kyous_list: Ref<Array<Array<Kyou>>> = ref(new Array<Array<Kyou>>())
    const match_kyous_list_top_list: Ref<Array<number>> = ref(new Array<number>())
    const focused_query: Ref<FindKyouQuery> = ref(new FindKyouQuery())
    const focused_column_index: Ref<number> = ref(0)
    const focused_kyous_list: Ref<Array<Kyou>> = ref(new Array<Kyou>())
    const focused_kyou: Ref<Kyou | null> = ref(null)
    const focused_time: Ref<Date> = ref(moment().toDate())
    const is_show_kyou_detail_view: Ref<boolean> = ref(false)
    const is_show_kyou_count_calendar: Ref<boolean> = ref(false)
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
    const is_loading: Ref<boolean> = ref(true)
    // 読み込み中オーバーレイの幅。このビューはポート(rudbeckia)のフローティングダイアログの中でも描かれ、
    // そこでは基準が画面ではなくダイアログの箱なので 100vw は使えない。props から作る（rykv の use-rykv-columns.ts と対）
    const overlay_target_min_width_px = computed(() => is_loading.value ? `${props.app_content_width.valueOf()}px` : '0px')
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

    // ── Computed ──
    const kyou_list_view_height = computed(() => props.app_content_height)

    // サイドバーのキーワード欄に出す、フォーカス列の未作成の件数
    const focused_semantic_pending_count = computed(() =>
        semantic_pending_counts.value.get(querys.value[focused_column_index.value]?.query_id) ?? 0)

    // 「操作してよい状態」をE2Eが決定論的に待つための信号。
    // 画面の表示/非表示には一切使わない(使うと初期検索を待たなくした意味がなくなる)
    const is_view_ready = computed(() =>
        inited.value && !is_restoring_columns.value && running_search_count.value === 0)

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

    // ── Lifecycle ──
    onBeforeUnmount(() => {
        // 実行中の検索を止める。ポート(rudbeckia)ではこのビューごと閉じられるので、
        // 放っておくと閉じたウィンドウぶんの数十万件の取得が最後まで走る
        for (const abort_controller of abort_controllers.values()) {
            abort_controller.abort()
        }
        abort_controllers.clear()
    })

    // ── Watchers ──
    watch(() => is_show_kyou_count_calendar.value, () => {
        if (is_show_kyou_count_calendar.value) {
            update_focused_kyous_list(focused_column_index.value)
        }
    })

    watch(() => focused_time.value, () => {
        // 初期化前は初期クエリのquery_idが空文字のままなので、
        // 「列が無い」判定はquery_idの真偽値ではなく列の存在で行う
        const focused_column_query = querys.value[focused_column_index.value]
        if (!focused_column_query) {
            return
        }
        const kyou_list_view = get_kyou_list_view(focused_column_query.query_id)
        if (!kyou_list_view) {
            return
        }
        let target_kyou: Kyou | null = null
        for (let i = 0; i < focused_kyous_list.value.length; i++) {
            const kyou = focused_kyous_list.value[i]
            // 並び順の日時が未設定の行は related_time が作成日時なので、押した日の行とは見なさない
            // （use-kyou-list-view.ts の scroll_to_time と同じ判定）
            if (!has_mi_sort_key(kyou, focused_column_query.mi_sort_type)) {
                continue
            }
            if (kyou.related_time.getTime() >= focused_time.value.getTime()) {
                target_kyou = kyou
                break
            }
        }
        // 押した日より後の記録が無ければ、列の位置を変えない
        if (inited.value && target_kyou) {
            kyou_list_view.scroll_to_kyou(target_kyou)
        }
    })

    // ── Internal helpers ──
    function update_focused_kyous_list(column_index: number): void {
        if (!match_kyous_list.value || match_kyous_list.value.length === 0) {
            return
        }
        focused_kyous_list.value = match_kyous_list.value[column_index]
    }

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

    function remove_kyou_from_multi_column_lists(lists: Array<Array<Kyou>>, deleted_id: string): void {
        for (let i = 0; i < lists.length; i++) {
            remove_kyou_from_list_by_id(lists[i], deleted_id)
        }
    }

    function is_target_mi_kyou(kyou: Kyou, mi_id: string): boolean {
        return kyou.typed_mi?.id === mi_id || kyou.typed_mirekyou?.id === mi_id || kyou.id === mi_id
    }

    function find_kyou_instances_by_mi_id(mi_id: string): Array<{ column_index: number, row_index: number, kyou: Kyou }> {
        const instances: Array<{ column_index: number, row_index: number, kyou: Kyou }> = []
        for (let column_index = 0; column_index < match_kyous_list.value.length; column_index++) {
            const column = match_kyous_list.value[column_index]
            for (let row_index = 0; row_index < column.length; row_index++) {
                const kyou = column[row_index]
                if (is_target_mi_kyou(kyou, mi_id)) {
                    instances.push({ column_index, row_index, kyou })
                }
            }
        }
        return instances
    }

    function remove_kyou_from_column_by_id(column_index: number, kyou_id: string): void {
        const column = match_kyous_list.value[column_index]
        if (!column) {
            return
        }
        for (let i = column.length - 1; i >= 0; i--) {
            if (column[i].id === kyou_id) {
                column.splice(i, 1)
            }
        }
    }

    // 移動先の列へ、その列の並び替え規則に従って挿入する。
    // 移動元の行の related_time / data_type は「移動元の列の mi_sort_type」で計算されており、
    // 移動先と一致するとは限らないので、行の種類を計算し直してから入れる
    function insert_kyou_into_column_if_absent(column_index: number, kyou: Kyou): void {
        const column = match_kyous_list.value[column_index]
        const column_query = querys.value[column_index]
        if (!column || !column_query) {
            return
        }
        const inserting_kyou = kyou.clone()
        apply_mi_projection(inserting_kyou, column_query.mi_sort_type)
        insert_kyou_sorted(column, inserting_kyou, column_query)
    }

    function patch_kyou_mi_board_name(kyou: Kyou, updated_mi: Mi | MiReKyou): void {
        // MiReKyouのKyouにはtyped_mirekyouが載っているのでそちらを更新する
        const target = (updated_mi instanceof MiReKyou || kyou.typed_mirekyou)
            ? (kyou.typed_mirekyou ??= new MiReKyou())
            : (kyou.typed_mi ??= new Mi())
        target.id = updated_mi.id
        target.board_name = updated_mi.board_name
        target.update_app = updated_mi.update_app
        target.update_device = updated_mi.update_device
        target.update_user = updated_mi.update_user
        target.update_time = updated_mi.update_time
    }

    function apply_board_move_locally(mi_id: string, before_board: string, after_board: string, updated_mi: Mi | MiReKyou): void {
        const instances = find_kyou_instances_by_mi_id(mi_id)
        if (instances.length === 0) {
            return
        }

        // 既存インスタンスにボード更新を反映
        for (let i = 0; i < instances.length; i++) {
            patch_kyou_mi_board_name(instances[i].kyou, updated_mi)
        }
        const target_kyou = instances[0].kyou

        for (let i = 0; i < querys.value.length; i++) {
            const query = querys.value[i]
            if (query.mi_board_name !== null && query.mi_board_name === before_board) {
                remove_kyou_from_column_by_id(i, target_kyou.id)
            }
            if (query.mi_board_name !== null && query.mi_board_name === after_board) {
                insert_kyou_into_column_if_absent(i, target_kyou)
            }
        }

        if (focused_kyou.value && is_target_mi_kyou(focused_kyou.value, mi_id)) {
            patch_kyou_mi_board_name(focused_kyou.value, updated_mi)
        }
        if (is_show_kyou_count_calendar.value) {
            update_focused_kyous_list(focused_column_index.value)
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
    // 列を総当たりして最初に見つかったものを使う。
    //
    // rykv の対になる関数も同じ形。ただし mi の列は for_mi なので、再取得のときに列の並び順の日時へ
    // 直される（Kyou.reload）。rykv の列は行の種類ごとに組み立て直す（replace_kyou_rows）。
    //
    // スキャンは元の配列に対して行う。match_kyous_list は deep なリアクティブ ref なので、
    // そのまま `.some()` すると1要素ごとに track と Proxy 生成が走る
    // （ダイアログを開くたび・取り直すたびにすべての列を調べるので影響が大きい）。
    function find_column_query_for(kyou_id: string): FindKyouQuery | undefined {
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
     * @param requested_at_arg 再取得を1回にまとめるためのキー。ポートの変更通知から呼ぶときは
     *   **発生元が作った値**を渡す。渡さないとここで新しい値になり、
     *   kyou-reload.ts で1回にまとめられず画面の枚数ぶん通信する
     */
    async function reload_kyou(kyou: Kyou, requested_at_arg?: number): Promise<void> {
        // 列・focused・開いているダイアログは同じ更新を受けて独立に取り直す。
        // 同じ値を渡して1回の通信にまとめる(渡さないと系統ごとに通信が増える)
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
                const reload_column = async (): Promise<void> => {
                    await refresh_kyou_in_list(target_list, kyou, {
                        requested_at: requested_at,
                        column_query: column_query,
                    })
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

    async function update_check_kyous(_kyou: Array<Kyou>, _is_checked: boolean): Promise<void> {
        throw new Error('Not implemented')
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
        onColumnMutated: (query_id: string) => {
            const column_index = querys.value.findIndex(query => query.query_id === query_id)
            if (column_index === -1 || column_index !== focused_column_index.value) {
                return
            }
            if (is_show_kyou_count_calendar.value) {
                update_focused_kyous_list(column_index)
            }
        },
    })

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
        props.gkill_api.set_saved_mi_find_kyou_querys(querys.value, props.column_state_instance_key)
        props.gkill_api.set_saved_column_known_tag_names('mi', collect_all_tag_names(props.application_config.tag_struct), props.column_state_instance_key)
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
            const wait_promises = new Array<Promise<void>>()
            try {
                // スクロール位置の復元
                match_kyous_list_top_list.value = props.gkill_api.get_saved_mi_scroll_indexs(props.column_state_instance_key)

                // 前回開いていた列があれば復元する
                const saved_querys = props.gkill_api.get_saved_mi_find_kyou_querys(props.column_state_instance_key)
                // 意味検索のモデルを外した後に残った「意味」の条件は、ワード検索に読み替える（use-rykv-columns.ts と対）
                saved_querys.forEach(query => replace_unusable_semantic_text(query, props.application_config))
                // 保存した後に増えたタグ（他の端末・MCP・メモ帳で作ったもの）を列の条件へ足す。
                // 足さないと、タグが無い時期に作った列が ["no tags"] のまま凍り、タグの付いた記録が出ない
                // （saved-column-tag-reconcile.ts。use-rykv-columns.ts と対）
                const reconciled_saved_tags = reconcile_saved_column_tags(saved_querys,
                    props.gkill_api.get_saved_column_known_tag_names('mi', props.column_state_instance_key),
                    props.application_config.tag_struct)
                if (saved_querys.length.valueOf() === 0) {
                    const default_query = sidebar.get_default_query()!.clone()
                    default_query.query_id = props.gkill_api.generate_uuid()
                    saved_querys.push(default_query)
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
                    props.gkill_api.set_saved_mi_find_kyou_querys(querys.value, props.column_state_instance_key)
                }
                props.gkill_api.set_saved_column_known_tag_names('mi', collect_all_tag_names(props.application_config.tag_struct), props.column_state_instance_key)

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
                // サイドバーを出さない画面(HTML出力で含めなかったとき)では閉じたままにする。
                // **外枠の v-navigation-drawer を消してはいけない** ―― init() は
                // サイドバーの template ref が無いと列を1本も作らずに戻る(ADR-0415)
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
                            // 新しい検索のスピナーを消してしまう（use-rykv-columns.ts と対）
                            wait_promises.push(search(i, saved_querys[i], true, false, true))
                        })
                    }
                }
            } finally {
                Promise.all(wait_promises).then(() => {
                    is_restoring_columns.value = false
                })
            }
        })
    }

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

            querys.value[column_index] = query
            // バックアップは複製で持つ。同じ参照だと後からの変更が両方に反映されて差分を検知できなくなる
            querys_backup.value[column_index] = query.clone()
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

            // 前の検索処理を中断する
            abort_controllers.get(query_id)?.abort()
            semantic_pending_counts.value.delete(query_id)
            semantic_locations.delete(query_id)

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

            const wait_promises = new Array<Promise<unknown>>()

            const req = new GetKyousRequest()
            abort_controllers.set(query_id, req.abort_controller)
            req.query = query.clone()
            req.query.parse_words_and_not_words()
            if (update_cache) {
                wait_promises.push(delete_gkill_kyou_cache(null))
                req.query.update_cache = true
            } else {
                wait_promises.push(props.gkill_api.delete_updated_gkill_caches())
            }

            let res = new GetKyousResponse()
            wait_promises.push(props.gkill_api.get_kyous(req).then(response => res = response))

            await Promise.all(wait_promises)

            // 待っている間に同じ列で新しい検索が始まっていたら、この結果は捨てる。
            // スピナーは新しい検索が所有しているので触らない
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
                const query = querys.value[i]
                if (query.query_id === query_id) {
                    column_index = i
                    break
                }
            }

            if (column_index === -1) {
                return
            }

            match_kyous_list.value[column_index] = res.kyous
            semantic_pending_counts.value.set(query_id, res.semantic_pending_count ?? 0)
            semantic_locations.set(query_id, res.semantic_locations ?? {})
            // フォーカス列以外の検索完了でfocused_kyous_list(カレンダー)を書き換えない
            if (column_index === focused_column_index.value && is_show_kyou_count_calendar.value) {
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
            // focused_queryを差し替える下のnextTick内だけ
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
            }

            match_kyous_list.value.splice(column_index, 1)
            match_kyous_list_top_list.value.splice(column_index, 1)

            save_column_querys()
            props.gkill_api.set_saved_mi_scroll_indexs(match_kyous_list_top_list.value, props.column_state_instance_key)
            nextTick(() => {
                // 閉じた列の最近傍の列へフォーカスを移す
                const next_focused_index = Math.max(0, Math.min(
                    focused_index_before_close > column_index ? focused_index_before_close - 1 : focused_index_before_close,
                    querys.value.length - 1,
                ))
                run_with_sidebar_search_suppressed(() => {
                    focused_column_index.value = next_focused_index
                    focused_query.value = querys.value[next_focused_index]
                })
                if (is_show_kyou_count_calendar.value) {
                    update_focused_kyous_list(next_focused_index)
                }
            })
        })
    }

    function add_list_view(query?: FindKyouQuery): void {
        match_kyous_list.value.push(new Array<Kyou>())
        match_kyous_list_top_list.value.push(0)
        // 初期化されていないときはDefaultQueryがない。
        // その場合は初期値のFindKyouQueryをわたして初期化してもらう
        const default_query = query_editor_sidebar.value?.get_default_query()?.clone()
        if (query) {
            querys.value.push(query)
            focused_query.value = query
        } else if (default_query) {
            default_query.query_id = props.gkill_api.generate_uuid()
            querys.value.push(default_query)
            focused_query.value = default_query
        } else {
            const query = new FindKyouQuery()
            query.query_id = props.gkill_api.generate_uuid()
            querys.value.push(query)
            focused_query.value = query
        }
        if (inited.value) {
            focused_column_index.value = querys.value.length - 1
        }
        save_column_querys()
        props.gkill_api.set_saved_mi_scroll_indexs(match_kyous_list_top_list.value, props.column_state_instance_key)
    }

    function open_or_focus_board(board_name: string): void {
        // 「すべて」の判定用の特別な値はサイドバーのgenerate_queryが比較に使うキーと揃える。
        // ロケール非依存の MI_ALL_BOARD_KEY（＝ツリーのノードが持つkey）であること
        const all_board_sentinel = MI_ALL_BOARD_KEY
        if (board_name === "") {
            board_name = all_board_sentinel
        }
        const is_all_board = board_name === all_board_sentinel

        let opened = false
        for (let i = 0; i < querys.value.length; i++) {
            const query = querys.value[i]
            // 「すべて」列は mi_board_name === null で表す。
            // ボード名の文字列一致だけだと null(すべて)列を見つけられないので null 判定で分ける
            const is_match = is_all_board
                ? query.mi_board_name === null
                : (query.mi_board_name !== null && query.mi_board_name === board_name)
            if (is_match) {
                // フォーカス切り替えの他経路と同様、機械的なサイドバー更新を1回分抑止する
                run_with_sidebar_search_suppressed(() => {
                    focused_query.value = querys.value[i]
                    focused_kyous_list.value = match_kyous_list.value[i] ?? []
                    focused_column_index.value = i
                })
                opened = true
                break
            }
        }
        if (opened) {
            return
        }
        // 列を増やせない画面（HTML出力）では、開いているボードへフォーカスを移すだけで終わる。
        // 増やすと埋め込んでいない query_id の列ができ、get_kyous が空を返して
        // **空のボードが開く**（エラーも警告も出ない）
        if (!props.enable_open_board_column) {
            return
        }

        const query = query_editor_sidebar.value!.get_default_query()!.clone()
        query.query_id = props.gkill_api.generate_uuid()
        query.mi_board_name = is_all_board ? null : board_name

        // add_list_viewはfocused_queryを差し替えるので抑止で包む
        run_with_sidebar_search_suppressed(() => {
            add_list_view(query)
        })
        if (props.application_config.rykv_hot_reload) {
            search(querys.value.length - 1, query, true)
        }
    }

    // ダイアログの中でフォーカスが動いたときに列も合わせる。
    // rykv の同名のハンドラ一式（use-rykv-view.ts の subViewFocusHandlers）と対。
    // 列のクリック（clicked_kyou_in_list_view）と違って列番号が無いので、
    // フォーカス列の付け替えはしない
    function onFocusedKyouFromSubView(kyou: Kyou): void {
        focused_kyou.value = kyou
        if (!inited.value || !kyou_list_views.value) {
            return
        }
        for (let i = 0; i < querys.value.length; i++) {
            if (querys.value[i].is_focus_kyou_in_list_view) {
                get_kyou_list_view(querys.value[i].query_id)?.scroll_to_time(kyou.related_time)
            }
        }
    }

    const subViewFocusHandlers = {
        'focused_kyou': (kyou: Kyou) => onFocusedKyouFromSubView(kyou),
        'clicked_kyou': (kyou: Kyou) => onFocusedKyouFromSubView(kyou),
    }

    // 列の中のダイアログで追加した記録を取得できなかったとき（追加の処理で失敗したときに来る所）。
    // 再検索せず再読込を促す（ADR-0424）。列の再読込ボタンは requested_search で別の経路。
    // rykv の同名の関数と対
    function onColumnRequestedReloadList(_index: number): void {
        notify_reload_needed()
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
            if (inited.value) {
                get_kyou_list_view(querys.value[target_column_index].query_id)?.scroll_to_time(kyou.related_time)
            }
        }
    }

    // ドロップはボードの移動をそのままサーバへ書き込む。前の移動が終わる前に
    // 次をドロップされると、同じタスクに対する更新が重なるので1件ずつ順に処理する
    async function onDropBoardTask(e: DragEvent, find_kyou_query: FindKyouQuery) {
        if (!props.enable_board_drag_drop) {
            return
        }
        if (is_moving_board_task.value) {
            return
        }
        is_moving_board_task.value = true
        try {
            await move_board_task(e, find_kyou_query)
        } finally {
            is_moving_board_task.value = false
        }
    }

    async function move_board_task(e: DragEvent, find_kyou_query: FindKyouQuery) {
        // 書き込みを止める判定は2か所に置く。テンプレートの @drop / @dragover / :draggable を
        // 1つ付け忘れるだけで書き込みが通ってしまうので、関数側でも止める
        if (!props.enable_board_drag_drop) {
            return
        }
        // MiとMiReKyouのどちらがドロップされたか判定する
        const mi_json = e.dataTransfer!.getData("gkill_mi")
        const mirekyou_json = e.dataTransfer!.getData("gkill_mi_re_kyou")
        let task: Mi | MiReKyou
        try {
            if (mirekyou_json !== "") {
                task = parse_dropped_task(JSON.parse(mirekyou_json), new MiReKyou(), MI_REKYOU_DROP_ALLOWED_KEYS)
            } else if (mi_json !== "") {
                task = parse_dropped_task(JSON.parse(mi_json), new Mi(), MI_DROP_ALLOWED_KEYS)
            } else {
                return
            }
        } catch (e: unknown) {
            // 他アプリからの D&D では日常的に起きる（Mi の JSON ではないものがドロップされる）。
            console.warn('[mi] dropped data is not a task', e)
            return
        }

        if (!task.id || task.id == "") {
            return
        }

        e!.preventDefault()
        e!.stopPropagation()

        const before_board_name = task.board_name
        const after_board_name = find_kyou_query.mi_board_name
        // 「すべて」列(mi_board_name === null)へのドロップは移動先のボードが定まらないので何もしない
        if (after_board_name === null || before_board_name === after_board_name) {
            return
        }

        // 新しいボード名の確認はここでは行わない。移動先の列はボードツリー由来なので、
        // ツリーを基準にする判定では必ず既存扱いになり、確認が発火しないため
        task.board_name = after_board_name
        task.update_app = "gkill"
        task.update_device = props.application_config.device
        task.update_time = new Date(Date.now())
        task.update_user = props.application_config.user_id

        let updated_task: Mi | MiReKyou = task
        let updated_kyou: Kyou | null = null
        if (task instanceof MiReKyou) {
            const req = new UpdateMiReKyouRequest()
            req.mirekyou = task
            req.want_response_kyou = true
            const res = await props.gkill_api.update_mirekyou(req)
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return
            }
            if (res.messages && res.messages.length !== 0) {
                emits('received_messages', res.messages)
            }
            if (res.updated_mirekyou && res.updated_mirekyou.id !== "") {
                updated_task = res.updated_mirekyou
            }
            updated_kyou = res.updated_kyou
        } else {
            const req = new UpdateMiRequest()
            req.mi = task
            req.want_response_kyou = true
            const res = await props.gkill_api.update_mi(req)
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return
            }
            if (res.messages && res.messages.length !== 0) {
                emits('received_messages', res.messages)
            }
            if (res.updated_mi && res.updated_mi.id !== "") {
                updated_task = res.updated_mi
            }
            updated_kyou = res.updated_kyou
        }

        apply_board_move_locally(task.id, before_board_name, after_board_name, updated_task)

        if (updated_kyou) {
            emits('updated_kyou', updated_kyou)
        }
    }

    function onDragoverBoardTask(e: DragEvent, _find_kyou_query: FindKyouQuery) {
        e!.dataTransfer!.dropEffect = "move"
        e!.preventDefault()
        e!.stopPropagation()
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

    // ── Template event handlers (extracted from inline) ──

    function toggle_drawer(): void {
        if (inited.value) { drawer.value = !drawer.value }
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
        props.gkill_api.set_saved_mi_scroll_indexs(match_kyous_list_top_list.value, props.column_state_instance_key)
    }

    function onColumnClickedListView(index: number): void {
        run_with_sidebar_search_suppressed(() => {
            focused_column_index.value = index
            focused_query.value = querys.value[index]
        })
        if (is_show_kyou_count_calendar.value) {
            update_focused_kyous_list(index)
        }
    }

    function onColumnClickedKyou(index: number, kyou: Kyou): void {
        run_with_sidebar_search_suppressed(() => {
            focused_column_index.value = index
            focused_query.value = querys.value[index]
        })
        clicked_kyou_in_list_view(index, kyou)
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
            focused_kyous_list.value = match_kyous_list.value[index]
            const query = querys.value[index].clone()
            query.is_image_only = is_image_only
            querys.value.splice(index, 1, query)
            querys_backup.value.splice(index, 1, query.clone())
        })
        reload_list(index)
    }

    function onRequestedFocusTime(time: Date): void {
        focused_time.value = time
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

    // ── Dialog requests ──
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
            // emit 先(use-mi-page.ts)の check_tag_update がタグツリーへ足したあとでは、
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
    useScopedEnterForKFTL(mi_root, request_kftl_dialog, enable_enter_shortcut)
    useScopedCtrlVForClipboard(mi_root, request_save_clipboard_to_file_dialog, enable_enter_shortcut)

    // ── Return ──
    return {
        // Template refs
        mi_root,
        query_editor_sidebar,
        kyou_list_views,

        // State
        opened_dialogs,
        querys,
        match_kyous_list,
        semantic_locations,
        focused_query,
        focused_column_index,
        focused_kyous_list,
        focused_kyou,
        is_show_kyou_detail_view,
        is_show_kyou_count_calendar,
        drawer,
        drawer_mode_is_mobile,
        is_compact_app_bar,
        column_width,
        is_loading,
        overlay_target_min_width_px,
        inited,
        is_restoring_columns,

        // Computed
        kyou_list_view_height,
        is_view_ready,
        focused_semantic_pending_count,

        // Template event handlers
        toggle_drawer,
        onSidebarRequestedSearch,
        onSidebarUpdatedQuery,
        onColumnScrollList,
        onColumnClickedListView,
        onColumnClickedKyou,
        onColumnRequestedChangeFocusKyou,
        onColumnRequestedSearch,
        onColumnRequestedChangeImageOnlyView,
        onRequestedFocusTime,
        onCalendarRequestedScrollToKyou,
        onDropBoardTask,
        onDragoverBoardTask,
        close_list_view,
        open_or_focus_board,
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
        onColumnRequestedReloadList,
        rykvDialogRelayHandlers,
    }
}
