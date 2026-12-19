'use strict'

import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import type { RepStructElementData } from '@/classes/datas/config/rep-struct-element-data'

/**
 * 記録ビュー（simple_record_view）のサイドバーで選べる条件。ワード・記録分類・タグの3つだけ。
 *
 * タグは「選んだタグのどれかが付いた記録」（OR だけ。利用者の判断で AND は付けない）。
 * ワードは空白区切りで「全部を含む」。先頭に `-` を付けた語は除外する（rykv と同じ書き方）。
 * 記録分類は rykv のサイドバーの「記録分類」と同じ意味（チェックした分類の保管場所だけを引く）。
 * `null` は「設定の初期チェックのまま」（rykv のデフォルトの条件と同じ）。プロファイルは選ばせない（rykv のデフォルトのまま）。
 *
 * `use_keywords` / `use_rep_types` / `use_tags` はサイドバーの見出しのチェック。外すとその節では絞らない。
 * **3つともデフォルトは外れている**（開いたときも「クリア」したときも）。ツリーと入力欄の中身は残り、チェックするとそれで絞る。
 */
export interface SimpleRecordViewCondition {
    tags: Array<string>
    keywords: string
    rep_types: Array<string> | null
    use_keywords: boolean
    use_rep_types: boolean
    use_tags: boolean
}

export function new_simple_record_view_condition(): SimpleRecordViewCondition {
    return { tags: [], keywords: '', rep_types: null, use_keywords: false, use_rep_types: false, use_tags: false }
}

/**
 * 記録分類の初期チェック（設定の「初期チェック」= rykv のデフォルトの条件と同じ）。
 * サイドバーの初期表示と「クリア」で使う。元になる条件を作る処理は設定の保管場所ツリーへチェック状態を書くので、複製に対して行う
 */
export function default_simple_record_view_rep_types(application_config: ApplicationConfig): Array<string> {
    return FindKyouQuery.generate_default_query_for_rykv(application_config.clone()).rep_types_in_sidebar.concat()
}

/**
 * タグの初期チェック（タグ構造の「初期チェック」= rykv / mi のデフォルトの条件と同じ）。サイドバーの初期表示と「クリア」で使う
 */
export function default_simple_record_view_tags(application_config: ApplicationConfig): Array<string> {
    return (FindKyouQuery.generate_default_query_for_rykv(application_config.clone()).tags ?? []).concat()
}

// 保管場所ツリーにある全部の記録分類（保管場所の名前の先頭）。見出しの「記録分類」を外したときに使う
function all_rep_types_of(query: FindKyouQuery, application_config: ApplicationConfig): Set<string> {
    const types = new Set<string>()
    let walk = (_rep: RepStructElementData): void => { }
    walk = (rep: RepStructElementData): void => {
        types.add(query.rep_to_struct(rep).type)
        rep.children?.forEach(child => walk(child))
    }
    application_config.rep_struct.children?.forEach(child => walk(child))
    return types
}

/**
 * 記録ビューの検索条件を、サイドバーの条件から毎回組み立てる（保存しない）。
 *
 * 元になるのは rykv のデフォルトの条件（保管場所の選び方と、強制的に隠すタグを設定から読むため）。そこから:
 * - **見出しの「記録分類」を付けていれば、保管場所をチェックした分類で選び直す。** 分類を全部外すと保管場所が0個になり、0件になる（rykv と同じ）。
 *   **外していれば分類では絞らない** ―― 全部の分類で選び直す。ただし記録ビューに出していないプロファイル（初期チェック）と
 *   「rykv で除外」（`ignore_check_rep_rykv`）は元の条件のまま有効にする（`reps = null` にすると、利用者が rykv で隠した保管場所まで出る）
 * - **期間は外す（全期間）。** 紹介した相手や新しい利用者は記録が少なく、サンプルは過去の記録なので、
 *   期間で切ると最初の画面が空になる
 * - **見出しの「タグ」を外していれば、タグで絞らない（`null`）。** 付けていても何も選んでいなければ絞らない。
 *   強制的に隠すタグ（`hide_tags`）は元の条件で適用済みなので、どちらでも有効
 * - **見出しの「キーワード」を外しているか、ワードが空なら絞らない（`null`）。**
 *
 * `query_id` は記録ビューの1列を見分けるための ID。呼び出し側が列を作るときに1回だけ発行したものを渡し、ここでは作らない。
 * TypeScript 側で `undefined` を入れない（gkill-find-query スキル）。
 */
export function build_simple_record_view_query(
    application_config: ApplicationConfig,
    condition: SimpleRecordViewCondition,
    query_id: string,
): FindKyouQuery {
    const query = FindKyouQuery.generate_default_query_for_rykv(application_config)
    query.query_id = query_id

    query.calendar_start_time = null
    query.calendar_end_time = null

    if (!condition.use_rep_types) {
        query.apply_rep_summary_sets_to_detaul(application_config, all_rep_types_of(query, application_config), new Set(query.devices_in_sidebar))
    } else if (condition.rep_types !== null) {
        query.rep_types_in_sidebar = condition.rep_types.concat()
        query.apply_rep_summary_sets_to_detaul(application_config, new Set(query.rep_types_in_sidebar), new Set(query.devices_in_sidebar))
    }

    query.tags = condition.use_tags && condition.tags.length !== 0 ? condition.tags.concat() : null
    query.tags_and = false

    const keywords = condition.use_keywords ? condition.keywords.trim() : ''
    query.keywords = keywords
    query.words_and = true
    if (keywords === '') {
        query.words = null
        query.not_words = null
    } else {
        // parse_words_and_not_words は words / not_words のどちらかが非 null のときだけ動く
        query.words = []
        query.not_words = []
        query.parse_words_and_not_words()
    }
    return query
}
