'use strict'

// 「HTML で出力」したファイルへ埋め込まれた JSON を、通信をしない GkillAPI に読み込ませる。
//
// 埋め込みは `<script type="application/json" id="gkill-export-data">` に入っていて、
// サーバ（export_html_render.go）が1行を丸ごと置き換えて作る。
// JSON.parse の結果はただのオブジェクトでメソッドを持たないので、
// hydrate_all でデータクラスへ詰め替える（日時のキーは Date に戻る）。
//
// **サーバへ取りに行くフォールバックを足してはいけない。** 読めないものは除外して、
// 画面側は「記録が含まれていません」を出して終わる。

import { GkillAPIForExportedKyou } from '@/classes/api/gkill-api'
import { hydrate, hydrate_all } from '@/classes/api/hydrate'
import { base64_to_bytes } from '@/classes/file-base64'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { can_position_match_query, does_kyou_match_query } from '@/classes/kyou-local-insert'
import { effective_kyou_sort_type } from '@/classes/api/find_query/kyou-sort-type'
import { to_sorted_kyous } from '@/classes/kyou-sort'
import { deep_equals } from '@/classes/deep-equals'
import { list_conditions, without_tag_conditions } from '@/classes/api/find_query/find-query-tree'
import { pick_typed_data_version } from '@/classes/typed-data-version'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { Kyou } from '@/classes/datas/kyou'
import { Kmemo } from '@/classes/datas/kmemo'
import { KC } from '@/classes/datas/kc'
import { TimeIs } from '@/classes/datas/time-is'
import { Mi } from '@/classes/datas/mi'
import { Nlog } from '@/classes/datas/nlog'
import { Lantana } from '@/classes/datas/lantana'
import { URLog } from '@/classes/datas/ur-log'
import { IDFKyou } from '@/classes/datas/idf-kyou'
import { ReKyou } from '@/classes/datas/re-kyou'
import { MiReKyou } from '@/classes/datas/mi-re-kyou'
import { GitCommitLog } from '@/classes/datas/git-commit-log'
import { GPSLog } from '@/classes/datas/gps-log'
import { hydrate_gps_log_ranges } from '@/classes/datas/gps-log-range'
import { narrow_gps_logs_by_ranges } from '@/classes/gps-log-condition'
import { Tag } from '@/classes/datas/tag'
import { Text } from '@/classes/datas/text'
import { Notification } from '@/classes/datas/notification'

/** 出力できる画面。埋め込みデータのフラグと、出力の要求に載せる値 */
export type ExportedScreen = 'rykv' | 'mi'

/** デフォルトの画面。フラグが無い古い出力はこれとして読む */
export const exported_screen_default: ExportedScreen = 'rykv'

function as_screen(value: unknown): ExportedScreen {
    return value === 'mi' ? 'mi' : exported_screen_default
}

/** 埋め込み JSON の形。欠けているキーは空として扱う（古い出力でもエラーにならない） */
export interface ExportedKyouPayload {
    schema_version: number
    /**
     * どの画面として出力したか。**出力ページがマウント先を選ぶのはこれ1つだけ**で、
     * ビューの中へモードのフラグを戻さない（ADR-0418 / ADR-0420）。
     *
     * 未定義の値と欠損は `rykv` として扱う。フラグを足す前の出力はこのキーを持たないので、
     * **これだけのために schema_version を上げる必要は無い**。
     */
    screen: ExportedScreen
    title: string
    locale_name: string
    with_dnote: boolean
    with_map: boolean
    with_sidebar: boolean
    /** 記録に付いたタグを含めたか。この項目が無い出力は、含めたものとして扱う */
    with_tags: boolean
}

/** いま読める埋め込みの形式のバージョン。サーバ側（export_html_render.go）と対 */
export const exported_payload_schema_version = 1

function as_record(value: unknown): Record<string, unknown> {
    if (!value || typeof value !== 'object') {
        return {}
    }
    return value as Record<string, unknown>
}

function as_array(value: unknown): Array<unknown> {
    return Array.isArray(value) ? value : []
}

function as_string(value: unknown, fallback: string): string {
    return typeof value === 'string' ? value : fallback
}

function is_with_tags(source: Record<string, unknown>): boolean {
    return source.with_tags !== false
}

/** 同じキーのものをまとめる */
function group_by<T>(items: ReadonlyArray<T>, key_of: (item: T) => string): Map<string, Array<T>> {
    const groups = new Map<string, Array<T>>()
    for (const item of items) {
        const key = key_of(item)
        const group = groups.get(key)
        if (group) {
            group.push(item)
        } else {
            groups.set(key, [item])
        }
    }
    return groups
}

/** 一覧の行1つを表すキー。サーバ側（export_bundle_merge.go の kyouRowKey）と同じく、行の種類まで見る */
function kyou_row_key(id: string, data_type: string): string {
    return `${id}\u0000${data_type}`
}

/**
 * 埋め込み JSON から「出力の説明」だけを読む。
 *
 * `schema_version` が数値でなければ null を返す。データの入っていない template.html を直接開くと
 * 中身が `{}` なのでここに来る。
 */
export function parse_exported_payload(raw: unknown): ExportedKyouPayload | null {
    if (!raw || typeof raw !== 'object') {
        return null
    }
    const source = raw as Record<string, unknown>
    if (typeof source.schema_version !== 'number') {
        return null
    }
    return {
        schema_version: source.schema_version,
        screen: as_screen(source.screen),
        title: as_string(source.title, ''),
        locale_name: as_string(source.locale_name, 'ja'),
        with_dnote: source.with_dnote === true,
        with_map: source.with_map === true,
        with_sidebar: source.with_sidebar === true,
        with_tags: is_with_tags(source),
    }
}

/**
 * 埋め込み JSON を GkillAPIForExportedKyou に読み込ませ、そのインスタンスを返す。
 *
 * 列は `kyou_refs`（ID と行の種類）の参照で持つ（列をまたいで同じ記録が出るのは普通で、
 * 列ごとに本体を持つとそのぶん大きくなる）。ここで参照から本体へ解決する。
 */
export function build_exported_api(raw: unknown): GkillAPIForExportedKyou {
    const source = as_record(raw)
    const api = GkillAPIForExportedKyou.get_instance_for_exported_kyou()

    api.kyous = hydrate_all(source.kyous, () => new Kyou())
    api.kmemos = hydrate_all(source.kmemos, () => new Kmemo())
    api.kcs = hydrate_all(source.kcs, () => new KC())
    api.timeiss = hydrate_all(source.timeiss, () => new TimeIs())
    api.mis = hydrate_all(source.mis, () => new Mi())
    api.nlogs = hydrate_all(source.nlogs, () => new Nlog())
    api.lantanas = hydrate_all(source.lantanas, () => new Lantana())
    api.urlogs = hydrate_all(source.urlogs, () => new URLog())
    api.idf_kyous = hydrate_all(source.idf_kyous, () => new IDFKyou())
    api.rekyous = hydrate_all(source.rekyous, () => new ReKyou())
    api.mirekyous = hydrate_all(source.mirekyous, () => new MiReKyou())
    api.git_commit_logs = hydrate_all(source.git_commit_logs, () => new GitCommitLog())
    api.gps_logs = hydrate_all(source.gps_logs, () => new GPSLog())
    api.attached_tags = hydrate_all(source.attached_tags, () => new Tag())
    api.attached_texts = hydrate_all(source.attached_texts, () => new Text())
    api.attached_notifications = hydrate_all(source.attached_notifications, () => new Notification())
    api.attached_timeiss = hydrate_all(source.attached_timeiss, () => new TimeIs())
    api.attached_timeis_kyous = hydrate_all(source.attached_timeis_kyous, () => new Kyou())

    // 設定（集計 Dnote の定義 dnote_json_data もここ）。
    // google_map_api_key は埋め込まれていない（サーバが空にする）
    api.exported_application_config = hydrate(new ApplicationConfig(), source.application_config)
    // 埋め込んだ設定は定義上「読み込み済み」。rykv の init() は
    // application_config.is_loaded の watch で起動するので、false のままだと
    // 列が1本も作られず**読み込み中オーバーレイが消えない**（埋め込み側の値には頼らない）
    api.exported_application_config.is_loaded = true
    api.exported_application_config.for_export_kyou = true
    const with_tags = is_with_tags(source)
    api.exported_application_config.is_export_without_tags = !with_tags
    // 出力では列の「検索」は埋め込んだ配列を読むだけなので、必ず初期検索を実行する。
    // 利用者の設定が false のまま埋め込まれると、init() が検索を1回も実行せず
    // **列の枠だけが出て中身が空のまま**になる（検索ボタンを押すまで気づけない）
    api.exported_application_config.rykv_hot_reload = true

    // プラグインの本文。キーは rep 名と Kyou の ID の対
    api.plugin_html = new Map()
    const plugin_html = as_record(source.plugin_html)
    for (const key in plugin_html) {
        const html = plugin_html[key]
        if (typeof html === 'string') {
            api.plugin_html.set(key, html)
        }
    }

    // メディア。キーは build_media_url が組み立てた URL（クエリ込み）
    api.media = new Map()
    api.dropped_media = new Set()
    const media = as_record(source.media)
    for (const key in media) {
        const entry = as_record(media[key])
        // サイズの上限に収まらなかったもの。中身は無いが、キーは残っている
        if (entry.kind === 'dropped') {
            api.dropped_media.add(key)
            continue
        }
        if (typeof entry.src === 'string' && entry.src !== '') {
            api.media.set(key, entry.src)
        }
    }

    // IDF のテキスト本文。**バイト列のまま**持つ（文字コードの判定は
    // detect_and_decode_text が唯一の判定者で、サーバ側に書くと2実装になって必ずずれる）
    api.idf_text_bytes = new Map()
    const idf_text_contents = as_record(source.idf_text_contents)
    for (const key in idf_text_contents) {
        const entry = as_record(idf_text_contents[key])
        if (typeof entry.bytes_base64 !== 'string') {
            continue
        }
        try {
            api.idf_text_bytes.set(key, base64_to_bytes(entry.bytes_base64))
        } catch {
            // 不正な base64 は読み飛ばす。その記録の本文が出ないだけで、画面は出す
        }
    }

    // タグは埋め込みから**先に埋める**。遅延ロード（load_attached_tags）待ちのまま
    // 絞り込むと、「まだ読んでいないので持っていない」と判定してタグ条件で全部除外される
    //
    // タスクの中身も同じ理由で先に付ける。タスクの列は、ボード・チェック状態・期間を中身で判定するので、
    // 付いていないと条件を1つ変えただけで全部除外される。中身は全バージョンが埋め込まれているので、
    // 画面の遅延ロードと同じ選び方をする。is_typed_data_loaded は立てない（残りの読み込みは画面に任せる）
    const tags_by_target = group_by(api.attached_tags, tag => tag.target_id)
    const mis_by_id = group_by(api.mis, mi => mi.id)
    const mirekyous_by_id = group_by(api.mirekyous, mirekyou => mirekyou.id)
    for (const kyou of api.kyous) {
        kyou.attached_tags = tags_by_target.get(kyou.id) ?? []
        kyou.is_attached_tags_loaded = true
        kyou.typed_mi = pick_typed_data_version(mis_by_id.get(kyou.id) ?? [], kyou.update_time)
        kyou.typed_mirekyou = pick_typed_data_version(mirekyous_by_id.get(kyou.id) ?? [], kyou.update_time)
    }

    // 出力先サイドバーの絞り込み。
    //
    // **埋め込んだ配列から減らすことしかしない。** どんな条件を入れても、
    // 埋め込まれていない記録が現れることはない（これが共有する範囲の境界）。
    //
    // 判定は kyou-local-insert.ts の does_kyou_match_query をそのまま使う。
    // これは find_filter.go と同じ判定をする処理として既にあるもので、
    // 出力のためにもう1つ書くと3実装目になってドリフトする。
    // ワード・TimeIs・地図・playing は見ない（Kyou 単体では判定できない条件。
    // can_decide_query_locally が同じ線引きを持っている）ので、
    // それらを理由に記録が除外されることはない。
    api.narrow_column_kyous = (column, query) => {
        // 出力した時点の条件そのままなら、埋め込んだ配列をそのまま返す。
        // 絞り込まないと、サーバが本文一致で入れた記録を
        // 「この条件では一致しない」と判定して**出力直後の画面が欠ける**
        // 並び順だけを変えたときも絞り込まない（アイコンで並べ替えただけで記録が欠ける）
        // タグを含めずに出力したときは、どちらの条件からもタグの条件を外して比べる（記録側にタグが無い）
        const decidable = (source_query: FindKyouQuery): FindKyouQuery =>
            with_tags ? source_query.clone() : without_tag_conditions(source_query)
        const comparable_query = decidable(query)
        comparable_query.sort_type = column.query.sort_type
        comparable_query.is_sort_type_selected = column.query.is_sort_type_selected
        const kyous = deep_equals(comparable_query, decidable(column.query))
            ? column.kyous
            : column.kyous.filter(kyou => does_kyou_match_query(kyou, comparable_query))
        // 画面は受け取った配列をその場で並べ替えるので、埋め込んだ配列そのものではなくコピーを返す
        const sort_type = effective_kyou_sort_type(query)
        return sort_type === effective_kyou_sort_type(column.query)
            ? kyous.slice()
            : to_sorted_kyous(kyous, sort_type, column.semantic_scores)
    }

    // 地図の位置情報。列ごとの範囲は、出力したときにサーバが条件（状況・場所も含む）で決めたもの。
    // 閲覧者が条件を変えたときは、そこからさらに期間・時間帯・曜日で減らす
    api.narrow_gps_logs = (column, query, gps_logs, ignores_calendar) => narrow_gps_logs_by_ranges(
        gps_logs, column.matched_gps_ranges ?? [],
        deep_equals(query, column.query) ? null : time => can_position_match_query(time, query, ignores_calendar),
        list_conditions(query).some(condition => condition.period_of_time_start_time_second !== null
            || condition.period_of_time_end_time_second !== null || condition.period_of_time_week_of_days !== null),
    )

    // 列。kyou_refs から本体へ解決する。
    // **ID だけで引かない。** 終了した打刻は同じ ID の「開始」と「終了」の2行になり、
    // タスクも「作成」「期限」などの行に分かれるので、どの行も同じ種類で出てしまう
    const kyou_by_row_key = new Map<string, Kyou>()
    for (const kyou of api.kyous) {
        kyou_by_row_key.set(kyou_row_key(kyou.id, kyou.data_type), kyou)
    }
    api.columns = as_array(source.columns).map((raw_column) => {
        const column = as_record(raw_column)
        const query = FindKyouQuery.parse_find_kyou_query(column.query ?? {})
        const kyous: Array<Kyou> = []
        for (const raw_ref of as_array(column.kyou_refs)) {
            const ref = as_record(raw_ref)
            const kyou = kyou_by_row_key.get(kyou_row_key(as_string(ref.id, ''), as_string(ref.data_type, '')))
            if (kyou) {
                kyous.push(kyou)
            }
        }
        return {
            query, kyous, semantic_scores: as_record(column.semantic_scores) as Record<string, number>,
            matched_gps_ranges: hydrate_gps_log_ranges(column.matched_gps_ranges),
        }
    })

    return api
}
