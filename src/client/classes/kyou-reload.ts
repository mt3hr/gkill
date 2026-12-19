// 編集前に読む: .claude/skills/gkill-client-foundation/SKILL.md（この領域で必ず守る条件の定義元）
'use strict'

import { reactive, toRaw } from 'vue'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { Kyou } from '@/classes/datas/kyou'
import { MiSortType } from '@/classes/api/find_query/mi-sort-type'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'

/**
 * Kyou 1件を最新化する唯一の手順。
 *
 * 以前は rykv / mi / playing / shared-mi / upload-file / kyou-list-view-dialog の
 * 6箇所に手書きでコピーされていて、手順が完全に一致していたのは rykv の列ループだけだった。
 * 特に `load_all` の `force_attached` を付け忘れた実装では、
 * `Kyou.clone()` が `is_attached_tags_loaded` を引き継ぐせいで
 * `InfoBase.load_attached_tags(false)` が早期 return し、
 * **添付タグを一度も取り直さない**（タグを追加しても表示が変わらない）。
 *
 * 正しい手順は次の4つで、1つでも欠けると再取得に失敗する。
 *   1. ServiceWorker のPOSTキャッシュを捨てる
 *   2. `reload(true, query)` で最新のメタ情報を取る
 *   3. `is_typed_data_loaded` を false にする（clone が引き継ぐため）
 *   4. `load_all(query, true)` で種別データと添付データを強制的に取り直す
 */

// ── Query resolution ──

export type KyouReloadQuery = FindKyouQuery | undefined

/**
 * 再取得に使うクエリ。
 * rykv だけは「列のクエリ × リスト要素の data_type」から導出する必要があるので、
 * 値ではなく関数も受け取れるようにしている。
 */
export type KyouReloadQueryResolver = KyouReloadQuery | ((kyou_in_list: Kyou) => KyouReloadQuery)

export interface RefreshKyouInListOptions {
    query?: KyouReloadQueryResolver
    /**
     * 取り直した Kyou をリストへ書き戻す方法。
     *
     * 省略時は元の配列を in-place で splice する。
     * `KyouListViewDialog` / `UploadFileView` は `model_value` が親の配列そのものなので
     * in-place でないと親と縁が切れる。
     * 逆に rykv / mi / playing / shared-mi は `Ref<Array<...>>` への copy-on-write で
     * リアクティブな更新を使っていないので、そちらは `replace` を渡すこと。
     */
    replace?: (next_list: Array<Kyou>) => void
    /**
     * 同じ更新から発生した再取得をまとめるための時刻。`new_reload_batch()` の戻り値。
     * 1回の更新で列・focused・開いているダイアログが独立に取り直すので、
     * それらに同じ値を渡すと1回の通信にまとまる。
     */
    requested_at?: number
}

/**
 * Mi の並び順はクエリの `mi_sort_type` で決まるので、再取得にも同じ条件を渡す必要がある。
 * mi 以外の data_type では undefined を返す（クエリなしで引く）。
 */
export function build_mi_reload_query(base_query: FindKyouQuery, data_type: string): FindKyouQuery | undefined {
    if (!data_type.startsWith("mi")) {
        return undefined
    }
    const query = base_query.clone()
    query.for_mi = true
    // MiReKyouはmirekyou_*で来るのでプレフィックスを外して同じ扱いにする
    const suffix = data_type.startsWith("mirekyou_") ? data_type.slice("mirekyou_".length) : data_type.slice("mi_".length)
    switch (suffix) {
        case "start": query.mi_sort_type = MiSortType.estimate_start_time; break
        case "end": query.mi_sort_type = MiSortType.estimate_end_time; break
        case "limit": query.mi_sort_type = MiSortType.limit_time; break
        default: query.mi_sort_type = MiSortType.create_time; break
    }
    return query
}

function resolve_query(resolver: KyouReloadQueryResolver | undefined, kyou_in_list: Kyou): KyouReloadQuery {
    if (typeof resolver === 'function') {
        return resolver(kyou_in_list)
    }
    return resolver
}

// ── In-flight coalescing ──

/**
 * 同じ Kyou に対する再取得を1回にまとめる。
 *
 * 1回のタグ追加で「ダイアログ内のリスト」「ページの列」「focused_kyou」「開いているダイアログ」が
 * 独立にリフレッシュを始めるため、まとめないと同一 Kyou に対して
 * 1リフレッシュあたり約5回 × 4系統 = 20回のリクエストが送られる。
 *
 * デバウンス（時間待ち）ではなく、実行中の再取得の結果を共有するので、最速のリクエストの結果を全員が受け取る。
 * レイテンシは増えない。終わったら即座にマップから消す
 * （キャッシュではないのでTTLは持たない。持つと「更新直後に別経路で更新→古い結果が返る」が起きる）。
 *
 * ただしまとめてよいのは「同じ更新から発生した再取得」だけ。無条件にまとめていたころは、
 * ダイアログを開いたときの再取得（当時は `open_rykv_dialog` が毎回投げていた。今は投げない）が
 * まだ実行中のうちに保存すると、その結果を使って更新前の Kyou を返し、表示を古い内容で上書きしていた。
 * 開いた時の再取得は無くなったが、連続保存など「前の更新の再取得の実行中に次の更新が来る」形は
 * 同じなので、この判定は残す。
 * 同じ更新から発生したことは呼び出し元しか知らないので、`requested_at` を渡してもらって
 * 「その時刻より後に始まった再取得だけ結果を共有してよい」と判定する。
 */
interface InFlightReload {
    promise: Promise<Kyou | null>
    /**
     * 再取得を始めた時刻。実際の通信を始めるより前に取るので、
     * `started_at >= requested_at` なら、その要求より前に終わった書き込みが必ず反映されている。
     */
    started_at: number
}

/**
 * 同じ更新から発生した再取得に共通で渡す時刻。`performance.now()` を1回だけ取って使い回す。
 * これを渡さないと呼び出し時刻が使われ、実行中の再取得の結果は使わない（古い内容を使わない側になる）。
 */
export function new_reload_batch(): number {
    return performance.now()
}

const in_flight_reloads = new Map<string, InFlightReload>()

// ── Reloading registry ──

/**
 * いまどの Kyou を取り直している最中か（id ごとの実行中件数）。
 *
 * KyouView は id が同じなら再マウントされず props が差し替わるだけなので、
 * 「再取得中」をコンポーネントローカルに持つと再取得の完了時に消せない。
 * 表示側（use-kyou-view.ts）は id で変更を監視する。
 */
const reloading_counts = reactive(new Map<string, number>())

/** その Kyou を取り直している最中か。Kyou 単位のスピナーの表示条件に使う */
export function is_kyou_reloading(id: string): boolean {
    return (reloading_counts.get(id) ?? 0) > 0
}

function begin_reloading(id: string): void {
    reloading_counts.set(id, (reloading_counts.get(id) ?? 0) + 1)
}

function end_reloading(id: string): void {
    const rest = (reloading_counts.get(id) ?? 0) - 1
    if (rest <= 0) {
        reloading_counts.delete(id)
        return
    }
    reloading_counts.set(id, rest)
}

/**
 * `FindKyouQuery` 全体をキーにすると `query_id` の UUID で毎回別キーになるので、
 * 再取得の結果に影響するフィールドだけを見る。
 */
function build_reload_key(id: string, query?: FindKyouQuery): string {
    if (!query) {
        return `${id}|`
    }
    return `${id}|${query.for_mi ? '1' : '0'}|${query.mi_sort_type}`
}

// ── Refresh ──

/** 再取得1回ぶん。失敗は投げる */
async function fetch_refreshed_kyou(kyou: Kyou, query?: FindKyouQuery): Promise<Kyou> {
    const refreshed = kyou.clone()
    // 再取得は呼び出し元のダイアログや行より長く続ける。
    // 呼び出し元の AbortController を引き継ぐと、KyouView の onUnmounted abort で
    // 「保存してダイアログを閉じた直後の再取得」まで一緒に中断される。
    // 今は clone() が abort_controller をコピーしないので実質そうなっているが、
    // clone() に1行足されただけでこの前提が崩れるため、ここで明示的に切り離しておく
    refreshed.abort_controller = new AbortController()
    try {
        await delete_gkill_kyou_cache(kyou.id)
    } catch (_e) {
        // Cache API が利用できない環境ではスキップ
    }
    await refreshed.reload(true, query)
    // clone() が is_typed_data_loaded を引き継ぐので、false に戻さないと load_typed_datas が
    // 早期returnして種別データが古いまま残る
    refreshed.is_typed_data_loaded = false
    // force_attached=true でないと is_attached_*_loaded が立っている Kyou の
    // 添付データ（タグ/テキスト/通知）を取り直せない。
    //
    // 実行中TimeIsだけは、発生元が読んでいたときにしか取り直さない。
    // 付随データの中で唯一「検索」（/api/get_kyous、SWキャッシュ対象外）で、一覧の行は
    // 表示しない（show_attached_timeis=false）のに、以前は行の再取得のたびに送っていた。
    // 読んでいなければ is_attached_timeis_loaded は false のまま返り、表示する側
    // （詳細ペイン・ダイアログの KyouView）の遅延読み込みが必要になったときに取る
    await refreshed.load_all(query, true, { include_timeis: kyou.is_attached_timeis_loaded })
    return refreshed
}

/** 失敗したら1回だけ取り直す。それでも駄目なら null（呼び出し元はリストを触らない） */
const refresh_attempt_limit = 2

async function do_refresh_kyou(kyou: Kyou, query?: FindKyouQuery): Promise<Kyou | null> {
    let last_error: unknown = null
    for (let attempt = 0; attempt < refresh_attempt_limit; attempt++) {
        try {
            return await fetch_refreshed_kyou(kyou, query)
        } catch (err: unknown) {
            // 一時的な失敗で更新が反映されないまま古い表示が残り続けるのを避ける
            last_error = err
        }
    }
    // 半分だけ読めた Kyou で表示を差し替えるより、古いまま残すほうが安全。
    // ただし何も出さずにあきらめると画面上は「再読み込みされない」としか見えないので、
    // どの Kyou で失敗したかまで必ずログに残す
    console.error(`failed to refresh kyou: id=${kyou.id}`, last_error)
    return null
}

/**
 * Kyou 1件を最新化した新しいインスタンスを返す。引数の `kyou` は変更しない。
 * 失敗したときは null を返す（呼び出し元はリストを触らないこと）。
 *
 * `requested_at` には、同じ更新から発生した再取得全部に `new_reload_batch()` の
 * 同じ値を渡す。省略すると呼び出し時刻になり、実行中の再取得の結果は使わない。
 */
export async function refresh_kyou(kyou: Kyou, query?: FindKyouQuery, requested_at: number = performance.now()): Promise<Kyou | null> {
    const key = build_reload_key(kyou.id, query)
    begin_reloading(kyou.id)
    try {
        const in_flight = in_flight_reloads.get(key)
        // 結果を共有してよいのは requested_at より後に始まった再取得だけ。
        // requested_at より前に始まったものは、その更新をまだ見ていない可能性がある。
        // 無条件にまとめていたころは、先に実行中だった再取得（当時はダイアログを開くたびに
        // 送っていた）の結果を保存後の再取得が使い、更新前の Kyou を受け取って
        // 列・focused・ダイアログを一斉に古い内容へ戻していた
        if (in_flight && in_flight.started_at >= requested_at) {
            const shared = await in_flight.promise
            // 同一インスタンスを複数のリストに置くとあとの load_typed_datas 等で副作用が出る
            return shared ? shared.clone() : null
        }

        const started_at = performance.now()
        const entry: InFlightReload = { promise: do_refresh_kyou(kyou, query), started_at }
        in_flight_reloads.set(key, entry)
        try {
            const refreshed = await entry.promise
            return refreshed ? refreshed.clone() : null
        } finally {
            // 待っている間に後発の再取得へ差し替わっていたら、そちらを消してはいけない
            if (in_flight_reloads.get(key) === entry) {
                in_flight_reloads.delete(key)
            }
        }
    } finally {
        end_reloading(kyou.id)
    }
}

/**
 * リスト内の同じ id の Kyou を最新化して差し替える。
 * id が一致する要素が無ければ何もしない（リクエストも飛ばさない）。
 */
export async function refresh_kyou_in_list(list: Array<Kyou>, kyou: Kyou, options?: RefreshKyouInListOptions): Promise<void> {
    // スキャンは元の配列に対して行う。listはdeepなref配下のリアクティブProxyなので、
    // list[i] をそのまま読むと1要素ごとに track と toReactive が走り、
    // 要素ぶんのProxyを確保する(数十万件の列では影響が大きい)。読み取りだけなので結果は同じ。
    // ★書き戻し(splice)は必ずリアクティブな list に対して行うこと。
    const raw_list = toRaw(list)
    let first_index = -1
    for (let i = 0; i < raw_list.length; i++) {
        if (raw_list[i].id === kyou.id) {
            first_index = i
            break
        }
    }
    if (first_index === -1) {
        return
    }

    const query = resolve_query(options?.query, raw_list[first_index])
    const refreshed = await refresh_kyou(kyou, query, options?.requested_at)
    if (!refreshed) {
        return
    }

    // 書き戻す位置は**awaitのあとに取り直す**。
    // 待っている間に1件だけの挿入や削除でリストが動きうるので、
    // 待つ前のインデックスで splice すると別の行を上書きする。idで取り直せばずれない。
    const raw_list_after_await = toRaw(list)
    // 同一インスタンスを複数行に置くとあとのload_typed_datas等で副作用が出るのでクローンする
    let used_refreshed = false
    const next_kyou_for = (): Kyou => {
        if (used_refreshed) {
            return refreshed.clone()
        }
        used_refreshed = true
        return refreshed
    }

    if (options?.replace) {
        const next_list = [...list]
        for (let i = 0; i < next_list.length; i++) {
            if (next_list[i].id === kyou.id) {
                next_list[i] = next_kyou_for()
            }
        }
        options.replace(next_list)
        return
    }

    for (let i = 0; i < raw_list_after_await.length; i++) {
        if (raw_list_after_await[i].id === kyou.id) {
            list.splice(i, 1, next_kyou_for())
        }
    }
}
