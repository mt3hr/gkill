'use strict'

// 既知タグと tags_and の列を触らない理由、および直らない範囲:
// documents/adr/0404-add-unknown-tag-to-column-filter.md
// 条件を足したあと再検索せず、ビューが focused_query と保存を揃える理由:
// documents/adr/0424-do-not-research-columns-on-added-kyou.md

import { nextTick, type Ref } from 'vue'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { list_conditions_for_new_tags } from '@/classes/api/find_query/find-query-tree'
import type { Tag } from '@/classes/datas/tag'

/**
 * 利用者がその場で作った新しいタグを、開いている列の検索条件へ足す。
 *
 * 直している不具合: **タグを付けて追加した記録が、追加した直後に一覧から消える。**
 *
 * デフォルトクエリは「絞らない」を `tags = null` ではなく
 * 「そのときの check_when_inited タグ名の列挙」という具体的な一覧にして保存する
 * (`find-kyou-query.ts` の generate_default_query_for_rykv)。
 * それが localStorage の列状態へ丸ごと保存される一方、全タグの一覧(tag_struct)は
 * 毎回サーバから取り直して増えるので、**列の条件だけが保存時点のまま止まる**。
 * タグが1つも無い時期に作られた列は `tags = ["no tags"]` の1件だけになり、
 * `tags` は非nullなのでフィルタは有効 → タグの付いた記録は1件も通らない。
 * 除外されるのはサーバ検索(find_filter.go)と1件だけの挿入(kyou-local-insert.ts の matches_tags)の両方で、
 * **エラーも警告も出ない**。
 *
 * ここで使ってよい情報は「そのタグがタグツリーに無かった」という**確実に判定できる事実だけ**。
 * 未知だった＝利用者がついさっき作った＝「意図的にチェックを外した」ことは原理的にありえない。
 * 逆に既知のタグは、外れているなら利用者が外したのかもしれないので**変更しない**
 * (「保存後に増えたタグ」と「利用者が外したタグ」は現状の保存データでは区別できない)。
 *
 * **条件を足した列を再検索しない**（ADR-0424）。目当ての記録は、このあと届く `registered_kyou` の
 * 1件だけの挿入で一覧に入る（`add_tag` が終わってから `registered_kyou` を出す順序で、条件を足すほうが先に済む）。
 * 再検索が副作用として担っていた2つ ―― フォーカス列ならサイドバーの `focused_query` を差し替えること、
 * 列の条件を localStorage へ保存すること ―― は `onColumnsPatched` でビューが行う。
 *
 * rykv と mi はコピー由来の対称実装なので、手順はここに1つだけ置く。
 */

// ── Types ──

export type NewTagColumnPatchDecision =
    | { kind: 'patch', tags: Array<string> }
    | { kind: 'skip', reason: 'tags_unused' | 'tags_and' | 'already_included' }

export interface RegisteredTagColumnFilterOptions {
    querys: Ref<Array<FindKyouQuery>>
    querys_backup: Ref<Array<FindKyouQuery>>
    /** そのタグ名が既にタグツリーにあるか。ビューは props.application_config.tag_struct を包んで渡す */
    is_known_tag_name: (tag_name: string) => boolean
    /**
     * 条件を書き換えた列があったとき、書き換えと**同じ抑止の中で**1回だけ呼ぶ。
     * ビューは、書き換えた列がフォーカス列なら `focused_query` をその列の条件へ差し替え、
     * 列の条件を保存する（`set_saved_*_find_kyou_querys`）。**再検索はしない。**
     * 保存を忘れると次回起動時だけ列の条件が古く戻り、`focused_query` の差し替えを忘れると次の検索で
     * サイドバーの古い条件が列を上書きして、足したタグが消える
     */
    onColumnsPatched: (patched_query_ids: Array<string>) => void
    /** focused_query に触れうる書き込みを1tick抑止で包む。ビューの同名関数を渡す */
    run_with_sidebar_search_suppressed: (fn: () => void) => void
}

// ── Pure ──

/**
 * 条件1つぶんの判定（組み合わせていない列では、列の条件そのもの）。
 *
 * **`tags_and === true` の列には足してはいけない。** AND は
 * `query.tags.every(...)`（kyou-local-insert.ts の matches_tags、find_filter.go と一致）なので、
 * `["no tags", "新タグ"]` の積は
 *   - 新タグ付きの記録 … has_no_tags === false で除外される
 *   - タグ無しの記録   … has_tag_name(新タグ) で除外される
 * となり**必ず空**になる。AND 列では足しても目当ての記録は救えず、
 * ほかの記録を含めて列が丸ごと空になるだけ。
 */
export function decide_new_tag_column_patch(
    query: FindKyouQuery,
    new_tag_names: ReadonlyArray<string>,
): NewTagColumnPatchDecision {
    // null = タグで絞っていない。足す必要が無い（記録は元から通る）
    if (query.tags === null) {
        return { kind: 'skip', reason: 'tags_unused' }
    }
    if (query.tags_and) {
        return { kind: 'skip', reason: 'tags_and' }
    }
    const current = query.tags
    const missing = new_tag_names.filter(tag_name => tag_name !== '' && !current.includes(tag_name))
    if (missing.length === 0) {
        // 差分ゼロで取り直すと、意味の無い検索が列の数だけ送られる
        return { kind: 'skip', reason: 'already_included' }
    }
    return { kind: 'patch', tags: current.concat(missing) }
}

// ── Composable ──

export function useRegisteredTagColumnFilter(options: RegisteredTagColumnFilterOptions) {
    const {
        querys,
        querys_backup,
        is_known_tag_name,
        onColumnsPatched,
        run_with_sidebar_search_suppressed,
    } = options

    // 1tick ぶんをためてからまとめて処理する。add_tags_to_target はタグを1件ずつ登録して
    // 1件ずつ emit する(kyou-tags.ts)ので、まとめないと新タグ3つで
    // 列あたり3本 search() が走り、2本が abort されるだけになる
    const pending_new_tag_names = new Set<string>()
    let flush_scheduled = false

    function flush(): void {
        flush_scheduled = false
        const new_tag_names = Array.from(pending_new_tag_names)
        pending_new_tag_names.clear()
        if (new_tag_names.length === 0) {
            return
        }

        // await を挟まないので index は安定している
        const patched_query_ids = new Array<string>()
        run_with_sidebar_search_suppressed(() => {
            for (let i = 0; i < querys.value.length; i++) {
                const query = querys.value[i]
                if (!query) {
                    continue
                }
                // 条件を組み合わせた列では、タグの条件は中の1つずつが持つ
                const next = query.clone()
                let is_patched = false
                for (const condition of list_conditions_for_new_tags(next)) {
                    const decision = decide_new_tag_column_patch(condition, new_tag_names)
                    if (decision.kind === 'patch') {
                        condition.tags = decision.tags
                        is_patched = true
                    }
                }
                if (!is_patched) {
                    continue
                }
                // querys と querys_backup は同じ tick で揃える。
                // backup がずれると、サイドバーの自動で起きる余分なイベントが search() の
                // deep_equals 早期returnで無視されなくなる
                querys.value.splice(i, 1, next)
                // 並びがずれているバックアップは変更しない。埋めに行くと splice が末尾へ足して
                // 並びが狂い、以後どの列でも早期returnが働かなくなる
                const backup = querys_backup.value[i]
                if (backup && backup.query_id === next.query_id) {
                    querys_backup.value.splice(i, 1, next.clone())
                }
                patched_query_ids.push(next.query_id)
            }
            // focused_query の差し替えはサイドバーの props 同期を誘発するので、同じ抑止の中で行う
            if (patched_query_ids.length !== 0) {
                onColumnsPatched(patched_query_ids)
            }
        })
    }

    function note_new_tag_name(tag_name: string): void {
        pending_new_tag_names.add(tag_name)
        if (flush_scheduled) {
            return
        }
        flush_scheduled = true
        void nextTick(flush)
    }

    /**
     * `registered_tag` を親へ emit する**前**に、同期で呼ぶこと。
     *
     * emit 先(use-rykv-page.ts / use-mi-page.ts)の check_tag_update が
     * タグツリーへ足したあとでは、「利用者がついさっき作った」ことを二度と知れない。
     *
     * @returns 未知タグとして受け付けたら true（＝発生元が変更通知を publish してよい合図）
     */
    function onRegisteredTag(tag: Tag): boolean {
        const tag_name = tag.tag
        if (!tag_name || is_known_tag_name(tag_name)) {
            return false
        }
        note_new_tag_name(tag_name)
        return true
    }

    /**
     * メモ帳の保存完了（`saved_kyou_by_kftl`）用。メモ帳はタグを `registered_tag` で出さず、名前だけを渡す。
     * `onRegisteredTag` と同じく、親へ emit する**前**に同期で呼ぶこと。
     *
     * @returns 未知タグとして受け付けた名前（＝発生元が変更通知を publish するもの）
     */
    function onSavedTagNames(tag_names: ReadonlyArray<string>): Array<string> {
        const new_tag_names = Array.from(new Set(tag_names)).filter(tag_name => tag_name !== '' && !is_known_tag_name(tag_name))
        new_tag_names.forEach(note_new_tag_name)
        return new_tag_names
    }

    /**
     * 他画面からの通知用。**既知判定をやり直さない入口。**
     *
     * 受け取る側が判定し直すと必ず取りこぼす ―― ウィンドウA/Bは同じ application_config を共有していて、
     * 通知が届く頃には発生元の check_tag_update がツリーへ足し終えている可能性が高いため。
     */
    function apply_new_tag_names(tag_names: ReadonlyArray<string>): void {
        for (const tag_name of tag_names) {
            if (tag_name) {
                note_new_tag_name(tag_name)
            }
        }
    }

    return {
        onRegisteredTag,
        onSavedTagNames,
        apply_new_tag_names,
    }
}
