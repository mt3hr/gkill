// 編集前に読む: .claude/skills/gkill-client-columns/SKILL.md（この領域で必ず守る条件の定義元）
'use strict'

// 判定できない条件を判定できると宣言しないこと。却下案と経緯:
// documents/adr/0402-insert-registered-kyou-locally.md

import { toRaw } from 'vue'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { Kyou } from '@/classes/datas/kyou'
import type { Mi } from '@/classes/datas/mi'
import type { MiReKyou } from '@/classes/datas/mi-re-kyou'
import { MiCheckState } from '@/classes/api/find_query/mi-check-state'
import { MiSortType } from '@/classes/api/find_query/mi-sort-type'
import { effective_kyou_sort_type, KyouSortType } from '@/classes/api/find_query/kyou-sort-type'
import { has_combination, hide_tags_in_any, list_conditions_with_negation, positive_condition } from '@/classes/api/find_query/find-query-tree'
import { compare_kyous } from '@/classes/kyou-sort'

/**
 * 追加・更新されたKyouを、列を再検索せずに正しい位置へ入れるための判定と整列。
 *
 * `/api/get_kyou` はIDでの取得だけでFindQueryを受けないので、
 * 「その列の絞り込みに一致するか」はクライアントで判定するしかない。
 * 判定できるフィルタだけを判定し、判定できないフィルタを使っている列は
 * `undecidable` を返して呼び出し元に従来どおりの再検索をさせる。
 *
 * 並び順・絞り込みの動作は `src/server/gkill/api/find_filter.go` と同じものを書いているので、
 * あちらを変えたらこちらも変えること。対になるテストは
 * `__tests__/unit/classes/kyou-local-insert-mi-parity.test.ts`。
 */

// 「タグ無し」を表す判定用の特別な値。Go側 find_filter.go の NoTags と同値
const no_tags_sentinel = 'no tags'

// ── Types ──

export type LocalInsertDecision =
    | { kind: 'insert', rows: Array<Kyou> }
    /** 判定できて「この列には入らない」。再検索も不要 */
    | { kind: 'skip' }
    /** 判定しきれない。呼び出し元がこの列だけ再検索すること */
    | { kind: 'undecidable', reason: string }

export type LocalDecidability = { ok: true } | { ok: false, reason: string }

// ── Data type helpers ──

/** mirekyou_* は "mi" で始まるので、Mi判定より必ず先に判定すること */
function is_mi_re_kyou_data_type(data_type: string): boolean {
    return data_type.startsWith('mirekyou')
}

function is_mi_data_type(data_type: string): boolean {
    return is_mi_re_kyou_data_type(data_type) || data_type.startsWith('mi')
}

/** for_mi列の並び替え対象。MiとMiReKyouは同じ規則に従う */
function get_typed_task(kyou: Kyou): Mi | MiReKyou | null {
    if (is_mi_re_kyou_data_type(kyou.data_type)) {
        return kyou.typed_mirekyou
    }
    return kyou.typed_mi
}

// ── Query gate ──

/**
 * キーワードの条件が、記録を絞り込むか。
 * 「キーワード」にチェックだけ入れて文字を入れていないとき、words は [] になる。サーバは語が1つも無ければ絞り込まないので、
 * 条件なしと同じに扱う。画面が持つ条件では、入力した文字は keywords だけに入っていて words は [] のままなので、keywords も見る
 */
function has_word_condition(query: FindKyouQuery): boolean {
    if (query.words === null && query.not_words === null) {
        return false
    }
    return (query.words ?? []).length !== 0 || (query.not_words ?? []).length !== 0 || query.keywords.trim() !== ''
}

/**
 * rep_typesがクライアントで無視して良い形か。
 * クライアントには rep_name からサーバのrep_typeを引く対応表が存在しない
 * (`ApplicationConfig.get_rep_type_from_rep_name()` が返すのはdvnfのプレフィックスという別のもの)。
 * ただし for_mi 列はそもそもMi系repしか見ないので ['mi'] はno-opと証明できる。
 */
function is_rep_types_no_op(query: FindKyouQuery): boolean {
    if (query.rep_types === null) {
        return true
    }
    return query.for_mi && query.rep_types.length === 1 && query.rep_types[0] === 'mi'
}

/**
 * その列の検索条件をクライアントだけで判定しきれるか。
 * 判定できないものは、いずれもKyou単体には無い情報
 * (本文・DB全体のTimeIs区間・GPSログ・rep_typeの対応表)を要求する。
 */
export function can_decide_query_locally(query: FindKyouQuery): LocalDecidability {
    if (has_combination(query)) {
        // 判定できない条件が混ざっていても、ほかの条件だけで決まることがあるので、記録ごとに判定する（decide_combined_rows）。
        // for_mi の列は、画面では組み合わせられない
        return query.for_mi ? { ok: false, reason: 'combination' } : { ok: true }
    }
    // 本文検索はrepごとの内容カラムのLIKEと、別系統のTextリポジトリ検索の2経路。
    // Kyouは本文フィールドを持たない
    if (has_word_condition(query)) {
        return { ok: false, reason: 'words' }
    }
    // 意味検索は、記録の文と、検索文や元になる記録との近さをサーバで計算しないと入るかどうか決まらない
    if (query.semantic_text !== null) {
        return { ok: false, reason: 'semantic_text' }
    }
    if (query.similar_kyou_id !== null) {
        return { ok: false, reason: 'similar_kyou_id' }
    }
    // TimeIs絞り込みはDB全体のTimeIs区間集合が要る。
    // attached_timeis_kyou は別条件(playing)で取得したものなので代用にならない。
    // timeis_words は空配列でも「任意のTimeIsに覆われたKyou」という有効な指定
    if (query.timeis_words !== null || query.timeis_not_words !== null) {
        return { ok: false, reason: 'timeis' }
    }
    // 地図は3値そろって有効
    if (query.map_latitude !== null && query.map_longitude !== null && query.map_radius !== null) {
        return { ok: false, reason: 'map' }
    }
    if (query.playing_time !== null) {
        return { ok: false, reason: 'playing_time' }
    }
    // 画像絞り込みが見る is_image / is_video はGoのKyouにはあるがTSのKyouには無く、
    // clone() で消えるので判定できない
    if (query.is_image_only) {
        return { ok: false, reason: 'is_image_only' }
    }
    if (!is_rep_types_no_op(query)) {
        return { ok: false, reason: 'rep_types' }
    }
    return { ok: true }
}

/**
 * そのKyouが何行で出るかをクライアントで決められるか。
 *
 * 非mi列では、Mi/MiReKyouはどの種類の行で出るかが列の条件で変わり、TimeIsは include_end_timeis 次第で2行になる。
 * Mi/MiReKyouは型付きデータ(typed_mi / typed_mirekyou)が読めていれば、サーバと同じ規則で代表の1行を選べる
 * (`pick_mi_row_for_non_mi_column`)。TimeIsも、読めていれば開始と終了の2行を組み立てられる(`build_timeis_rows`)。
 * for_mi列に載るのはMi/MiReKyouだけなので、そちらは常に1行。
 */
export function can_decide_kyou_locally(kyou: Kyou, query: FindKyouQuery): LocalDecidability {
    if (query.for_mi) {
        return { ok: true }
    }
    // 非mi列のMiは、リポジトリからは種類ごとの行(作成・チェックは常に、期限・開始予定・終了予定は時刻があるとき)で出て、
    // find_filter.go の replaceLatestKyouInfos が代表の1行にまとめる。どの種類の行が残るかは列の条件(カレンダー・時間帯)で変わり、
    // 行の種類ごとの表示時刻は型付きデータにあるので、読めていなければ選べない
    if (is_mi_data_type(kyou.data_type)) {
        if (!get_typed_task(kyou)) {
            return { ok: false, reason: 'mi_multi_projection' }
        }
        return { ok: true }
    }
    if (kyou.data_type.startsWith('timeis')) {
        return can_decide_timeis_locally(kyou, query)
    }
    return { ok: true }
}

/**
 * TimeIs が何行で出るかを決められるか。
 *
 * サーバは開始の行（`timeis_start`、表示時刻は開始時刻）を必ず出し、終了の行（`timeis_end`、表示時刻は終了時刻）は
 * 列が include_end_timeis で、かつ終了時刻があるときだけ出す
 * (time_is_repository_*_impl.go の FindKyous の `sqlWhereFilterEndTimeIs`)。
 * `/api/get_kyou` が返すのは開始の行なので、終了の行は型付きデータの終了時刻から組み立てる
 * (`build_timeis_rows`)。
 */
function can_decide_timeis_locally(kyou: Kyou, query: FindKyouQuery): LocalDecidability {
    if (kyou.data_type !== 'timeis_start') {
        return { ok: false, reason: 'timeis_multi_projection' }
    }
    // 終了の行も出す列では、型付きデータが読めていないと終了時刻の有無が分からない
    if (query.include_end_timeis && !kyou.typed_timeis) {
        return { ok: false, reason: 'timeis_multi_projection' }
    }
    return { ok: true }
}

/** その列に出る打刻の行。開始の行と、（終了の行も出す列で、終了時刻があれば）終了の行 */
function build_timeis_rows(kyou: Kyou, query: FindKyouQuery): Array<Kyou> {
    const end_time = kyou.typed_timeis?.end_time ?? null
    if (!query.include_end_timeis || end_time === null) {
        return [kyou]
    }
    const end_row = kyou.clone()
    end_row.data_type = 'timeis_end'
    end_row.related_time = end_time
    return [kyou, end_row]
}

// ── Mi projection ──

/**
 * for_mi列の表示用に related_time / data_type を書き換える。
 * `find_filter.go` の overrideKyous と同一規則で、
 * ソート基準の時刻が未設定なら作成日時へ切り替え、_create の行として扱う。
 * 引数のKyouを書き換えるので、呼び出し元はクローンを渡すこと。
 */
export function apply_mi_projection(kyou: Kyou, mi_sort_type: MiSortType): void {
    const task = get_typed_task(kyou)
    if (!task) {
        return
    }
    const prefix = is_mi_re_kyou_data_type(kyou.data_type) ? 'mirekyou' : 'mi'
    let projected_time: Date | null = null
    let suffix: string | null = null
    switch (mi_sort_type) {
        case MiSortType.estimate_start_time:
            projected_time = task.estimate_start_time
            suffix = '_start'
            break
        case MiSortType.estimate_end_time:
            projected_time = task.estimate_end_time
            suffix = '_end'
            break
        case MiSortType.limit_time:
            projected_time = task.limit_time
            suffix = '_limit'
            break
        default:
            break
    }
    if (suffix !== null && projected_time) {
        kyou.related_time = projected_time
        kyou.data_type = prefix + suffix
        return
    }
    kyou.related_time = kyou.create_time
    kyou.data_type = prefix + '_create'
}

// ── Match predicate ──

function matches_reps(kyou: Kyou, query: FindKyouQuery): boolean {
    // null=絞り込み未使用 / 非nullの空配列=0件
    if (query.reps === null) {
        return true
    }
    return query.reps.includes(kyou.rep_name)
}

function equals_ignore_case(left: string, right: string): boolean {
    return left.toLowerCase() === right.toLowerCase()
}

function has_tag_name(kyou: Kyou, tag_name: string): boolean {
    // タグ名の比較は完全一致・大小無視(SQLの LOWER()= と同じ)。部分一致ではない
    return kyou.attached_tags.some(attached_tag => equals_ignore_case(attached_tag.tag, tag_name))
}

/**
 * 非表示タグ。`tags` の指定有無と独立に適用される（単独有効化。ADR-0109。
 * 以前は tags が null のとき適用しない仕様で、サーバ側 find_filter.go と対で変更した）。
 * 「hide_tags に載っている(大小無視)が query.tags には無い(大小区別)」タグを持つと除外される。
 * この大小の非対称は find_filter.go の実装そのままで、
 * hide_tags 側は GetTagsByTagName の比較、query.tags 側は getMatchHideTagsWhenUnchecked の完全一致による。
 * tags が null のときは「チェック済みのタグは無い」= 全 hide_tags が有効。
 */
function is_hidden_by_hide_tags(kyou: Kyou, query: FindKyouQuery): boolean {
    if (query.hide_tags.length === 0) {
        return false
    }
    const checked_tag_names = query.tags ?? []
    return kyou.attached_tags.some(attached_tag => {
        const is_hide_tag = query.hide_tags.some(hide_tag_name => equals_ignore_case(hide_tag_name, attached_tag.tag))
        if (!is_hide_tag) {
            return false
        }
        return !checked_tag_names.includes(attached_tag.tag)
    })
}

function matches_tags(kyou: Kyou, query: FindKyouQuery): boolean {
    if (query.tags === null) {
        // タグ絞り込みなし。hide_tags はタグ絞り込みと独立に適用される
        // （単独有効化。ADR-0109。サーバ側は filterHideTagsKyous が独立ステップ）
        return !is_hidden_by_hide_tags(kyou, query)
    }
    // タグで絞る指定なのに1つもチェックされていない場合は0件
    if (query.tags.length === 0) {
        return false
    }
    const has_no_tags = kyou.attached_tags.length === 0
    let matched = false
    if (query.tags_and) {
        // 「no tags」も仮想タグとして交差に参加する。
        // 存在しないタグ名が指定されていればANDは成立しない
        matched = query.tags.every(query_tag_name => {
            if (query_tag_name === no_tags_sentinel) {
                return has_no_tags
            }
            return has_tag_name(kyou, query_tag_name)
        })
    } else {
        matched = query.tags.some(query_tag_name => {
            if (query_tag_name === no_tags_sentinel) {
                return has_no_tags
            }
            return has_tag_name(kyou, query_tag_name)
        })
    }
    if (!matched) {
        return false
    }
    return !is_hidden_by_hide_tags(kyou, query)
}

/** カレンダーは両端を含む。タイムゾーン変換はせず瞬間で比べる */
function matches_calendar(time: Date, query: FindKyouQuery): boolean {
    const time_milli_seconds = time.getTime()
    if (query.calendar_start_time !== null && time_milli_seconds < query.calendar_start_time.getTime()) {
        return false
    }
    if (query.calendar_end_time !== null && time_milli_seconds > query.calendar_end_time.getTime()) {
        return false
    }
    return true
}

function to_second_of_day(time: Date): number {
    return time.getHours() * 3600 + time.getMinutes() * 60 + time.getSeconds()
}

/**
 * 時間帯。3値のいずれかが非nullで有効になる。
 * week_of_days は null=曜日制限なし / 非nullの空=0件 / 全7曜日=制限なし。
 * nil を len===0 や len!==7 の分岐へ進めると全件が消えるので、必ずnullを先に外すこと。
 */
function matches_period_of_time(time: Date, query: FindKyouQuery): boolean {
    const has_period_start = query.period_of_time_start_time_second !== null
    const has_period_end = query.period_of_time_end_time_second !== null
    const has_week_of_days = query.period_of_time_week_of_days !== null
    if (!has_period_start && !has_period_end && !has_week_of_days) {
        return true
    }

    const week_of_days = query.period_of_time_week_of_days
    const filter_weekdays = week_of_days !== null && week_of_days.length !== 7
    if (filter_weekdays && !week_of_days.includes(time.getDay())) {
        return false
    }

    const time_second = to_second_of_day(time)
    // 秒指定はUnix秒で持っているのでローカル時刻の時分秒へ直す
    const start_time_second = query.period_of_time_start_time_second
    const end_time_second = query.period_of_time_end_time_second
    const period_start_second = start_time_second !== null ? to_second_of_day(new Date(start_time_second * 1000)) : 0
    const period_end_second = end_time_second !== null ? to_second_of_day(new Date(end_time_second * 1000)) : 0

    if (has_period_start && has_period_end) {
        if (period_start_second > period_end_second) {
            // 0時をまたぐ時間帯
            return time_second >= period_start_second || time_second <= period_end_second
        }
        return time_second >= period_start_second && time_second <= period_end_second
    }
    if (has_period_start) {
        return time_second >= period_start_second
    }
    if (has_period_end) {
        return time_second <= period_end_second
    }
    return true
}

/** FindMi のUNIONを組み立てる「含める」指定のキー */
type MiIncludeKey = 'include_create_mi' | 'include_check_mi' | 'include_limit_mi' | 'include_start_mi' | 'include_end_mi'

/**
 * Miの5種類の行と、その行が表示に使う時刻。未設定の行は null。
 * 時刻の対応は mi_repository_cached_sqlite3_impl.go のUNIONの SELECT に合わせてある
 * (checkの行だけは UPDATE_TIME_UNIX を表示時刻に使う)。
 */
function collect_mi_projection_times(task: Mi | MiReKyou): Array<{ included_key: MiIncludeKey, time: Date | null }> {
    return [
        { included_key: 'include_create_mi', time: task.create_time },
        { included_key: 'include_check_mi', time: task.update_time },
        { included_key: 'include_limit_mi', time: task.limit_time },
        { included_key: 'include_start_mi', time: task.estimate_start_time },
        { included_key: 'include_end_mi', time: task.estimate_end_time },
    ]
}

/** 行の種類を表すサフィックス。サーバの DATA_TYPE リテラル(`mi_create` / `mirekyou_create` …)の後半 */
const MI_PROJECTION_SUFFIXES: Record<MiIncludeKey, string> = {
    include_create_mi: '_create',
    include_check_mi: '_check',
    include_limit_mi: '_limit',
    include_start_mi: '_start',
    include_end_mi: '_end',
}

/**
 * 非mi列に出るMi/MiReKyouの行の候補を、サーバが返す行と同じ形で組み立てる。
 *
 * リポジトリ(mi_repository_cached_sqlite3_impl.go / mi_re_kyou_sql.go の FindKyous)は、
 * 時刻のある種類ごとに1行を返す(作成・チェックは常に、期限・開始予定・終了予定は設定されているときだけ)。
 * 列に出るのはそのうち1行だけで、選ぶのは `pick_mi_row_for_non_mi_column`。
 * 引数のKyouは書き換えない。
 */
function build_mi_projection_rows(kyou: Kyou): Array<Kyou> {
    const task = get_typed_task(kyou)
    if (!task) {
        return []
    }
    const prefix = is_mi_re_kyou_data_type(kyou.data_type) ? 'mirekyou' : 'mi'
    const rows = new Array<Kyou>()
    for (const projection of collect_mi_projection_times(task)) {
        if (projection.time === null) {
            continue
        }
        const row = kyou.clone()
        row.related_time = projection.time
        row.data_type = prefix + MI_PROJECTION_SUFFIXES[projection.included_key]
        rows.push(row)
    }
    return rows
}

/**
 * 非mi列で、1件のMi/MiReKyouのうち列に出る1行を選ぶ。合う行が無ければ null。
 *
 * サーバは各種類の行をそれぞれの表示時刻でカレンダー・時間帯にかけたあと、
 * find_filter.go の replaceLatestKyouInfos で代表の1行にまとめる(まとめないのは for_mi と打刻だけ)。
 * 代表の選び方は find_filter_helpers.go の compareKyouEntryPriority と同じ:
 * 新しいバージョンが先(新規追加は1バージョンだけなので同じ) → `_start` の行が先 → data_type の辞書順 → 表示時刻の降順。
 * 未完了のタスクを足しただけなら、作成とチェックのうち辞書順で先の `mi_check` が残る。
 * **ここを「合う行をすべて挿入する」にしない。** 再検索した結果より行が増え、同じタスクが2行に見える。
 */
function pick_mi_row_for_non_mi_column(kyou: Kyou, query: FindKyouQuery): Kyou | null {
    let best: Kyou | null = null
    for (const row of build_mi_projection_rows(kyou)) {
        if (!does_kyou_match_query(row, query)) {
            continue
        }
        if (best === null || compare_mi_row_priority(row, best) < 0) {
            best = row
        }
    }
    return best
}

/** find_filter_helpers.go の compareKyouEntryPriority から、バージョンの比較を除いたもの(同じバージョンの行どうしを比べる) */
function compare_mi_row_priority(a: Kyou, b: Kyou): number {
    const a_start = a.data_type.endsWith('_start')
    const b_start = b.data_type.endsWith('_start')
    if (a_start !== b_start) {
        return a_start ? -1 : 1
    }
    // Go の strings.Compare と同じ、コード単位の比較(localeCompare は使わない)
    if (a.data_type !== b.data_type) {
        return a.data_type < b.data_type ? -1 : 1
    }
    return b.related_time.getTime() - a.related_time.getTime()
}

/**
 * for_mi列のMi絞り込み。
 * サーバは2段階で判定し、どちらも通ったものだけが残る。
 *   (A) 5種類の行のどれかがカレンダー+時間帯を通る (sortAndTrimKyousMap がKyou行に適用)
 *   (B) 「含める」指定のある種類の行のどれかが、非nullの時刻でカレンダーを通る (FindMi のUNION)
 */
function matches_mi(kyou: Kyou, query: FindKyouQuery): boolean {
    const task = get_typed_task(kyou)
    if (!task) {
        return false
    }
    // ボード名は完全一致・大小区別(SQLに COLLATE NOCASE が無い)。null は「すべて」
    if (query.mi_board_name !== null && task.board_name !== query.mi_board_name) {
        return false
    }
    // checked / uncheck 以外(all・空文字・未知)は全通し
    if (query.mi_check_state === MiCheckState.checked && !task.is_checked) {
        return false
    }
    if (query.mi_check_state === MiCheckState.uncheck && task.is_checked) {
        return false
    }

    const projections = collect_mi_projection_times(task)
    const passes_trim = projections.some(projection =>
        projection.time !== null
        && matches_calendar(projection.time, query)
        && matches_period_of_time(projection.time, query))
    if (!passes_trim) {
        return false
    }
    const passes_find_mi = projections.some(projection =>
        query[projection.included_key] === true
        && projection.time !== null
        && matches_calendar(projection.time, query))
    return passes_find_mi
}

/**
 * そのKyouがその検索条件に一致するか。
 * ゲート(`can_decide_query_locally` / `can_decide_kyou_locally`)を通したあとにだけ呼ぶこと。
 */
export function does_kyou_match_query(kyou: Kyou, query: FindKyouQuery): boolean {
    if (kyou.is_deleted) {
        return false
    }
    if (has_combination(query)) {
        // 画面側で判定できない条件を理由に外さない（Not の中では、合ったことにすると外れてしまう）
        return match_rows([kyou], query).possible.length !== 0
    }
    if (!matches_reps(kyou, query)) {
        return false
    }
    if (!matches_tags(kyou, query)) {
        return false
    }
    if (query.for_mi) {
        if (!is_mi_data_type(kyou.data_type)) {
            return false
        }
        return matches_mi(kyou, query)
    }
    if (!matches_calendar(kyou.related_time, query)) {
        return false
    }
    return matches_period_of_time(kyou.related_time, query)
}

// ── Position ──

/**
 * その時刻の位置情報が、条件に合うことがあるか。
 *
 * 見るのは期間・時間帯・曜日だけ。ほかの条件は「決められない」と数え、それを理由には外さない
 * （サーバの api/find_filter_position.go と同じ3通りの判定）。
 * 出力した HTML で、閲覧者が条件を変えたときに、埋め込んだ位置情報を減らすのに使う。
 * ignores_calendar は、期間の外の日を地図で選んだときに、条件の期間を見ない指定。
 */
export function can_position_match_query(time: Date, query: FindKyouQuery, ignores_calendar: boolean): boolean {
    const outer = list_conditions_with_negation(query).filter(item => !item.is_negated).map(item => item.condition)
    return match_position(time, query, outer, false, ignores_calendar) >= 0
}

/** 合う＝1、決められない＝0、合わない＝-1 */
function match_position(time: Date, query: FindKyouQuery, outer: Array<FindKyouQuery>, is_negated: boolean, ignores_calendar: boolean): number {
    let result = (ignores_calendar || matches_calendar(time, query)) && matches_period_of_time(time, query) ? 1 : -1
    if (result === 1 && is_negated && (!is_determined_by_time(query, outer) || ignores_calendar && !is_calendar_implied_by_outer(query, outer))) {
        result = 0
    }
    const match_child = (child: FindKyouQuery): number => {
        const matched = match_position(time, child, outer, is_negated || child.not, ignores_calendar)
        return child.not ? -matched : matched
    }
    result = Math.min(result, ...(query.and ?? []).map(match_child))
    return query.or ? Math.min(result, Math.max(...query.or.map(match_child))) : result
}

/** Not の外の条件の期間が、query の期間にすっぽり入っているか（api/find_filter_position.go の isCalendarImpliedByOuter と同じ） */
function is_calendar_implied_by_outer(query: FindKyouQuery, outer: Array<FindKyouQuery>): boolean {
    const { calendar_start_time: start, calendar_end_time: end } = query
    return start === null && end === null || outer.some(condition =>
        (start === null || condition.calendar_start_time !== null && condition.calendar_start_time >= start)
        && (end === null || condition.calendar_end_time !== null && condition.calendar_end_time <= end))
}

/** Not の中の条件が、時刻だけで決まるか。画面で足した条件は、もとの条件のタグと記録保管場所をコピーして持つので、外と同じなら絞っていないとみなす */
function is_determined_by_time(query: FindKyouQuery, outer: Array<FindKyouQuery>): boolean {
    const is_same_as_outer = (names: Array<string> | null, outer_names_of: (condition: FindKyouQuery) => Array<string> | null): boolean =>
        names === null || (outer.length !== 0 && outer.every(condition => {
            const outer_names = outer_names_of(condition)
            return outer_names !== null && outer_names.length !== 0 && outer_names.every(name => names.includes(name))
        }))
    return !has_word_condition(query) && query.semantic_text === null && query.similar_kyou_id === null
        && query.timeis_words === null && query.timeis_not_words === null
        && (query.map_latitude === null || query.map_longitude === null || query.map_radius === null)
        && query.playing_time === null && !query.is_image_only && query.rep_types === null
        && (query.tags === null || !query.tags_and || query.tags.length < 2)
        && is_same_as_outer(query.tags, condition => condition.tags)
        && is_same_as_outer(query.reps, condition => condition.reps)
}

// ── Combination ──

/**
 * 組み合わせた条件に、記録の行のどれが合うか。
 * certain は必ず合う行、possible は画面側で判定できない条件が合ったときに合う行（certain を含む）
 */
type CombinedMatch = { certain: Array<Kyou>, possible: Array<Kyou> }

/** 組み合わせの中の条件に、外側の指定を渡したコピー（Go の ConditionInside のうち、画面側の判定に使うもの） */
function condition_inside(parent: FindKyouQuery, child: FindKyouQuery): FindKyouQuery {
    const inside = child.clone()
    inside.include_end_timeis = parent.include_end_timeis
    inside.is_image_only = parent.is_image_only || child.is_image_only
    return inside
}

function match_rows(rows: ReadonlyArray<Kyou>, query: FindKyouQuery): CombinedMatch {
    const own = query.clone()
    own.and = null
    own.or = null
    // 判定できない条件があっても、期間やタグだけで外れることは分かる
    const possible = rows.filter(row => does_kyou_match_query(row, own))
    const certain = can_decide_query_locally(own).ok ? possible : []
    const matches = new Array<CombinedMatch>()
    // グループ自身が何も絞っていなければ数えない。数えると、Mi の代表の行に、中の条件に合わない行が混ざる
    if (!has_combination(query) || certain.length !== rows.length) {
        matches.push({ certain, possible })
    }
    const all: CombinedMatch = { certain: rows.slice(), possible: rows.slice() }
    for (const condition of (query.and ?? []).filter(condition => !condition.not)) {
        matches.push(match_rows(rows, condition_inside(query, condition)))
    }
    if (query.or !== null) {
        const or_matches = query.or.map(condition => condition.not
            ? exclude_rows(rows, all, query, condition)
            : match_rows(rows, condition_inside(query, condition)))
        matches.push({
            certain: unite_rows(rows, or_matches.map(match => match.certain)),
            possible: unite_rows(rows, or_matches.map(match => match.possible)),
        })
    }
    const positive = matches.length === 0 ? all : {
        certain: intersect_rows(rows, matches.map(match => match.certain)),
        possible: intersect_rows(rows, matches.map(match => match.possible)),
    }
    return (query.and ?? []).filter(condition => condition.not)
        .reduce((match, condition) => exclude_rows(rows, match, query, condition), positive)
}

/** from から、Not を付けた条件に合う行を除く（Go の exclude）。合うかもしれない行は、必ず残るとは言えない */
function exclude_rows(rows: ReadonlyArray<Kyou>, from: CombinedMatch, parent: FindKyouQuery, condition: FindKyouQuery): CombinedMatch {
    const excluded = match_rows(rows, condition_inside(parent, positive_condition(condition)))
    const hide_query = condition.clone()
    hide_query.tags = null
    hide_query.hide_tags = hide_tags_in_any(condition)
    // タスクは記録ごと、打刻は行ごとに除く
    const subtract = (matched: Array<Kyou>, removed: Array<Kyou>): Array<Kyou> => matched.filter(row =>
        !(is_mi_data_type(row.data_type) ? removed.length !== 0 : removed.includes(row)) && !is_hidden_by_hide_tags(row, hide_query))
    return { certain: subtract(from.certain, excluded.possible), possible: subtract(from.possible, excluded.certain) }
}

/** どれかの条件に合った行 */
function unite_rows(rows: ReadonlyArray<Kyou>, matches: ReadonlyArray<ReadonlyArray<Kyou>>): Array<Kyou> {
    return rows.filter(row => matches.some(match => match.includes(row)))
}

/**
 * 全部の条件に合った行。打刻は開始と終了の行ごとに比べる。
 * Mi は1件が1行で出るので、条件ごとに合う行（作成・期限など）が違ってもよく、その中から代表を選ぶ（Go の intersectResults と同じ）
 */
function intersect_rows(rows: ReadonlyArray<Kyou>, matches: ReadonlyArray<ReadonlyArray<Kyou>>): Array<Kyou> {
    if (matches.some(match => match.length === 0)) {
        return []
    }
    if (is_mi_data_type(rows[0].data_type)) {
        return unite_rows(rows, matches.map(pick_mi_row))
    }
    return rows.filter(row => matches.every(match => match.includes(row)))
}

/** 合った Mi の行のうち、代表の1行 */
function pick_mi_row(rows: ReadonlyArray<Kyou>): Array<Kyou> {
    return rows.length === 0 ? [] : [rows.reduce((best, row) => compare_mi_row_priority(row, best) < 0 ? row : best)]
}

/** 条件を組み合わせた列に、その記録のどの行を入れるか。判定できない条件が結果を左右するときだけ undecidable */
function decide_combined_rows(kyou: Kyou, query: FindKyouQuery): LocalInsertDecision {
    const is_mi = is_mi_data_type(kyou.data_type)
    const rows = is_mi
        ? build_mi_projection_rows(kyou)
        : kyou.data_type.startsWith('timeis') ? build_timeis_rows(kyou, query) : [kyou]
    const match = match_rows(rows, query)
    if (match.possible.length === 0) {
        return { kind: 'skip' }
    }
    const certain = is_mi ? pick_mi_row(match.certain) : match.certain
    const possible = is_mi ? pick_mi_row(match.possible) : match.possible
    if (certain.length !== possible.length || certain.some((row, i) => row !== possible[i])) {
        return { kind: 'undecidable', reason: 'combination' }
    }
    if (effective_kyou_sort_type(query) === KyouSortType.semantic_score) {
        // 列に入ることは分かっても、近い順のどこに入るかはサーバでしか決まらない
        return { kind: 'undecidable', reason: 'semantic_score' }
    }
    return { kind: 'insert', rows: certain }
}

// ── Comparator ──

function compare_id(a: Kyou, b: Kyou): number {
    if (a.id < b.id) {
        return -1
    }
    if (a.id > b.id) {
        return 1
    }
    return 0
}

/**
 * for_mi列で、その行がソート基準の時刻を持っているか。
 *
 * overrideKyous は「ソート基準が未設定のときに限って」_create の行にするので、
 * data_type のサフィックスだけで「時刻あり/なし」を復元できる。
 * typed_mi を見てはいけない ―― get_kyous が返した既存行は typed_mi が未ロードで、
 * 比較子が既存行に対して動かなくなる。
 *
 * 並び替え(compare_kyou_for_query)と、mi列の時刻スクロール
 * (use-kyou-list-view.ts の scroll_to_time)の両方が「未設定(末尾)セグメントか」の
 * 判定にこれを使う。判定をコピーして二重管理にしないこと。
 */
export function has_mi_sort_key(kyou: Kyou, mi_sort_type: MiSortType): boolean {
    switch (mi_sort_type) {
        case MiSortType.estimate_start_time:
            return kyou.data_type.endsWith('_start')
        case MiSortType.estimate_end_time:
            return kyou.data_type.endsWith('_end')
        case MiSortType.limit_time:
            return kyou.data_type.endsWith('_limit')
        default:
            // create_time ソートでは常に作成日時が入っている
            return true
    }
}

/**
 * `find_filter.go` の sortResultKyous と同じ順序。負ならaが先。
 *
 * 非mi: RelatedTime降順、同着はID昇順。
 *   **秒への切り捨ては本質** ―― サーバは RelatedTime.Unix() で比べるので、
 *   ミリ秒のまま比べると同一秒内の隣接行に対して位置がずれる。
 * 並び順（sort_type）を選んだ列: 選んだ順（compare_kyous）。mi でも、選んであればそちらが勝つ。
 * mi: ソート基準の時刻を昇順、未設定は末尾へ回して作成日時昇順、同着はID昇順。
 *   miの比較はミリ秒精度(.Unix()ではない)。
 */
export function compare_kyou_for_query(a: Kyou, b: Kyou, query: FindKyouQuery): number {
    const sort_type = effective_kyou_sort_type(query)
    if (sort_type !== KyouSortType.related_time_desc) {
        return compare_kyous(a, b, sort_type)
    }
    if (!query.for_mi) {
        const a_unix = Math.floor(a.related_time.getTime() / 1000)
        const b_unix = Math.floor(b.related_time.getTime() / 1000)
        if (a_unix !== b_unix) {
            return a_unix > b_unix ? -1 : 1
        }
        return compare_id(a, b)
    }

    const a_has_key = has_mi_sort_key(a, query.mi_sort_type)
    const b_has_key = has_mi_sort_key(b, query.mi_sort_type)
    if (a_has_key && !b_has_key) {
        return -1
    }
    if (!a_has_key && b_has_key) {
        return 1
    }
    // 両方あり=行の種類ごとの時刻どうし、両方なし=作成日時どうし。どちらも related_time に入っている
    const a_time = a.related_time.getTime()
    const b_time = b.related_time.getTime()
    if (a_time !== b_time) {
        return a_time < b_time ? -1 : 1
    }
    return compare_id(a, b)
}

// ── Insert ──

/**
 * 整列済みリストの中で、そのKyouが入るべき位置。
 * 列は数十万件に達するので二分探索で求める。
 */
export function find_insert_index(list: Array<Kyou>, kyou: Kyou, query: FindKyouQuery): number {
    let low = 0
    let high = list.length
    while (low < high) {
        const middle = (low + high) >>> 1
        if (compare_kyou_for_query(kyou, list[middle], query) < 0) {
            high = middle
        } else {
            low = middle + 1
        }
    }
    return low
}

/** 1件が1行だけのとき用。動きは `insert_kyou_rows_sorted` と同じ */
export function insert_kyou_sorted(list: Array<Kyou>, kyou: Kyou, query: FindKyouQuery): boolean {
    return insert_kyou_rows_sorted(list, [kyou], query)
}

/**
 * 1件の記録の行（打刻は開始と終了の2行になりうる）を、並び順を保ってリストへ挿入する。挿入したら true。
 * 同じidが既にあれば何もせず false を返す
 * (同じ registered_kyou の2回発火や、await中に再検索が完了していた場合の対策になる)。
 * **`rows` は `decide_local_insert` が返したものをまとめて渡すこと。** 1行ずつ別々に挿入すると、
 * 2行目が「同じidがある」と判定されて挿入されない。
 *
 * **in-placeで splice すること。** copy-on-write にすると
 * `focused_kyous_list`(= match_kyous_list[focused_column_index] へのエイリアス)と縁が切れ、
 * 件数カレンダーやDnoteが更新されなくなる。数十万要素の配列コピーも避けられる。
 */
export function insert_kyou_rows_sorted(list: Array<Kyou>, rows: ReadonlyArray<Kyou>, query: FindKyouQuery): boolean {
    if (rows.length === 0) {
        return false
    }
    // 重複チェックは**線形のまま**にすること。
    // find_insert_index の近傍だけ見る形に狭めると、種類の変わったmi行が
    // リスト内のコピーと違う位置に来るケースを取りこぼし、エラーも出ずに行が重複する。
    //
    // スキャンは元の配列に対して行う。listはdeepなref配下のリアクティブProxyなので、
    // list[i] をそのまま読むと1要素ごとに track と toReactive が走り、
    // 要素ぶんの Proxy と WeakMap エントリを確保する(数十万件の列では影響が大きい)。
    // 読み取りだけならtoRaw越しでも結果は同じ。
    const raw_list = toRaw(list)
    for (let i = 0; i < raw_list.length; i++) {
        if (raw_list[i].id === rows[0].id) {
            return false
        }
    }
    // ★splice は必ずリアクティブな list に対して行うこと。
    //   toRaw した配列へ挿入すると変更が誰にも通知されない。
    for (const row of rows) {
        list.splice(find_insert_index(raw_list, row, query), 0, row)
    }
    return true
}

/**
 * その列へ挿入するべきかの総合判定。
 * for_mi列では related_time / data_type をその列の並び替え規則へ書き換えるので、
 * 呼び出し元はクローンを渡すこと。
 */
export function decide_local_insert(kyou: Kyou, query: FindKyouQuery): LocalInsertDecision {
    const query_gate = can_decide_query_locally(query)
    if (!query_gate.ok) {
        return { kind: 'undecidable', reason: query_gate.reason }
    }
    const kyou_gate = can_decide_kyou_locally(kyou, query)
    if (!kyou_gate.ok) {
        // 何行で出るかは分からなくても、rep とタグで外れることは行の種類によらず決まる
        // (どちらも記録ごとの条件)。外れると分かっているものに再読込を促さない
        if (kyou.is_deleted || !matches_reps(kyou, query) || !matches_tags(kyou, query)) {
            return { kind: 'skip' }
        }
        return { kind: 'undecidable', reason: kyou_gate.reason }
    }
    if (kyou.is_deleted) {
        return { kind: 'skip' }
    }
    if (has_combination(query)) {
        return decide_combined_rows(kyou, query)
    }
    if (query.for_mi) {
        // for_mi列にkmemo等は原理的に入らない。再検索は不要
        if (!is_mi_data_type(kyou.data_type)) {
            return { kind: 'skip' }
        }
        apply_mi_projection(kyou, query.mi_sort_type)
    } else if (is_mi_data_type(kyou.data_type)) {
        // 種類ごとの行を、それぞれの表示時刻でカレンダー・時間帯にかけ、残った中からサーバと同じ代表の1行を選ぶ
        const row = pick_mi_row_for_non_mi_column(kyou, query)
        if (row === null) {
            return { kind: 'skip' }
        }
        return { kind: 'insert', rows: [row] }
    } else if (kyou.data_type.startsWith('timeis')) {
        // 開始の行と終了の行は、それぞれの表示時刻でカレンダー・時間帯にかける（片方だけ残ることがある）
        const rows = build_timeis_rows(kyou, query).filter(row => does_kyou_match_query(row, query))
        return rows.length === 0 ? { kind: 'skip' } : { kind: 'insert', rows: rows }
    }
    if (!does_kyou_match_query(kyou, query)) {
        return { kind: 'skip' }
    }
    return { kind: 'insert', rows: [kyou] }
}

// ── Refresh ──

/**
 * 再取得に使う検索条件。for_mi の列だけが、並び順（`mi_sort_type`）で日時を決めるために使う。
 * ほかの列では渡さない ―― 渡すと `Kyou.reload` が打刻やメモにも Mi の取得を送る。
 */
export function reload_query_of(column_query: FindKyouQuery | undefined): FindKyouQuery | undefined {
    return column_query?.for_mi ? column_query : undefined
}

/** 1件の記録が、種類（打刻の開始・終了、Mi の作成・チェックなど）ごとに違う日時の行で出る種別か */
function has_row_kinds(data_type: string): boolean {
    return is_mi_data_type(data_type) || data_type.startsWith('timeis')
}

/**
 * 取り直した記録を、一覧に出ていた行（row）と同じ種類の行にする。`kyou` を書き換える。
 * その種類の日時が無くなっていたら（終了日時や期限を消したとき）、必ずある種類（打刻は開始、Mi は作成）の行にする。
 * 型付きデータを読めていないときは日時が分からないので、出ていた行の日時を残す。
 */
function align_to_row_kind(kyou: Kyou, row: Kyou): void {
    kyou.data_type = row.data_type
    if (row.data_type.startsWith('timeis')) {
        const timeis = kyou.typed_timeis
        if (!timeis) {
            kyou.related_time = row.related_time
        } else if (row.data_type === 'timeis_end' && timeis.end_time !== null) {
            kyou.related_time = timeis.end_time
        } else {
            kyou.data_type = 'timeis_start'
            kyou.related_time = timeis.start_time
        }
        return
    }
    const task = get_typed_task(kyou)
    if (!task) {
        kyou.related_time = row.related_time
        return
    }
    const projection = collect_mi_projection_times(task)
        .find(candidate => row.data_type.endsWith(MI_PROJECTION_SUFFIXES[candidate.included_key]))
    if (projection && projection.time !== null) {
        kyou.related_time = projection.time
        return
    }
    kyou.data_type = is_mi_re_kyou_data_type(row.data_type) ? 'mirekyou_create' : 'mi_create'
    kyou.related_time = task.create_time
}

/**
 * 取り直した記録が列に出る行を、追加したとき（`decide_local_insert`）と同じ決まりで組み立てる。
 * 組み立てられないときは null。列の条件を画面側で判定できないときと、条件に合わなくなったときがある
 * （どちらも、出ている行を消さずに中身だけ新しくする。ADR-0424）。
 */
function build_column_rows(refreshed: Kyou, column_query: FindKyouQuery | undefined): Array<Kyou> | null {
    if (!column_query) {
        return null
    }
    const kyou = refreshed.clone()
    if (kyou.data_type.startsWith('timeis') && kyou.typed_timeis) {
        // decide_local_insert は開始の行を受け取る。取り直した記録は、もとの行の種類を保っている
        kyou.data_type = 'timeis_start'
        kyou.related_time = kyou.typed_timeis.start_time
    }
    const decision = decide_local_insert(kyou, column_query)
    return decision.kind === 'insert' ? decision.rows : null
}

/** 種類を保ったまま、中身だけ新しくした行 */
function build_aligned_row(refreshed: Kyou, row: Kyou): Kyou {
    const next_row = refreshed.clone()
    align_to_row_kind(next_row, row)
    return next_row
}

/**
 * 一覧に出ている記録（同じ id の行すべて）を、取り直した記録で差し替える。
 * 行の数か位置が変わったら true。行が無ければ何もしない。
 *
 * 打刻と Mi は、終了・予定・更新で行の数と日時が変わるので、`column_query` を渡した一覧では行を組み立て直して
 * 並び順の位置へ入れる。位置が変わらない行は、その場で差し替える。
 * それ以外の記録と、for_mi 列（並び順の日時は `Kyou.reload` が決めている）は、同じ位置で差し替えるだけ。
 *
 * **in-place で splice すること**（理由は `insert_kyou_rows_sorted`）。
 */
export function replace_kyou_rows(list: Array<Kyou>, refreshed: Kyou, column_query?: FindKyouQuery): boolean {
    // スキャンは元の配列に対して行う（理由は insert_kyou_rows_sorted）。書き込みは必ず list に対して行うこと
    const raw_list = toRaw(list)
    const indexes = new Array<number>()
    for (let i = 0; i < raw_list.length; i++) {
        if (raw_list[i].id === refreshed.id) {
            indexes.push(i)
        }
    }
    if (indexes.length === 0) {
        return false
    }
    if (!has_row_kinds(refreshed.data_type) || column_query?.for_mi) {
        // 同じインスタンスを複数の行に置くと、あとの load_typed_datas 等で副作用が出る
        indexes.forEach(index => list.splice(index, 1, refreshed.clone()))
        return false
    }

    const column_rows = build_column_rows(refreshed, column_query)
    if (column_query && column_rows) {
        const next_rows = indexes.map(index => column_rows.find(row =>
            row.data_type === raw_list[index].data_type
            && compare_kyou_for_query(row, raw_list[index], column_query) === 0))
        const stays_in_place = indexes.length === column_rows.length && next_rows.every(row => row !== undefined)
        if (!stays_in_place) {
            remove_kyou_from_list_by_id(list, refreshed.id)
            insert_kyou_rows_sorted(list, column_rows, column_query)
            return true
        }
        next_rows.forEach((row, i) => list.splice(indexes[i], 1, row as Kyou))
        return false
    }

    let is_removed = false
    const has_start_row = indexes.some(index => raw_list[index].data_type === 'timeis_start')
    // 後ろから見るので、取り除いてもまだ見ていない側の位置はずれない
    for (const index of indexes.reverse()) {
        const next_row = build_aligned_row(refreshed, raw_list[index])
        const lost_end_time = raw_list[index].data_type === 'timeis_end' && next_row.data_type === 'timeis_start'
        if (lost_end_time && has_start_row) {
            // 終了日時を消した打刻。開始の行がもう出ているので、開始の行を2つにしない
            list.splice(index, 1)
            is_removed = true
            continue
        }
        list.splice(index, 1, next_row)
    }
    return is_removed
}

/**
 * 一覧の外（詳細・ダイアログ）に出している1行を、取り直した記録で差し替えるときの新しい行。
 * `column_query` には、その行が載っていた列の条件を渡す（分からなければ省く）。
 */
export function to_refreshed_row(refreshed: Kyou, previous: Kyou, column_query?: FindKyouQuery): Kyou {
    if (!has_row_kinds(refreshed.data_type) || column_query?.for_mi) {
        return refreshed
    }
    const column_rows = build_column_rows(refreshed, column_query)
    if (column_rows) {
        return column_rows.find(row => row.data_type === previous.data_type) ?? column_rows[0]
    }
    return build_aligned_row(refreshed, previous)
}

/**
 * リストから id の一致する Kyou を全部取り除く。
 *
 * スキャンは元の配列に対して行う。deepなref配下のリアクティブProxy越しに読むと
 * 1要素ごとに track と toReactive が走り、要素ぶんのProxyを確保する(数十万件の列では影響が大きい)。
 * **splice は必ずリアクティブな `list` に対して行うこと**(でないと誰にも通知されない)。
 * 後ろから調べるので、splice してもまだ調べていない側のインデックスはずれない。
 *
 * 同じ関数が5つのコンポーザブルに複製されていて、この toRaw の最適化は
 * rykv / mi の2本にしか入っていなかった。追加(insert_kyou_sorted)と対になるので
 * ここに置いて全員が同じものを使う。
 */
export function remove_kyou_from_list_by_id(list: Array<Kyou>, deleted_id: string): void {
    const raw_list = toRaw(list)
    for (let i = raw_list.length - 1; i >= 0; i--) {
        if (raw_list[i].id === deleted_id) {
            list.splice(i, 1)
        }
    }
}
