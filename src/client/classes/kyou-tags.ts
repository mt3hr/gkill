// 編集前に読む: .claude/skills/gkill-client-tags/SKILL.md（この領域で必ず守る条件の定義元）
'use strict'

// add_tag（tx なら commit_tx）の完了前に registered_kyou を emit してはいけない理由:
// documents/adr/0403-add-tag-before-registered-kyou.md
// 複数書き込みの操作を tx_id でまとめて commit_tx で確定する理由と却下案:
// documents/adr/0410-bundle-multi-write-operations-in-tx.md

import type { GkillAPI } from '@/classes/api/gkill-api'
import type { GkillError } from '@/classes/api/gkill-error'
import { GkillMessage } from '@/classes/api/gkill-message'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import { Tag } from '@/classes/datas/tag'
import { AddTagRequest } from '@/classes/api/req_res/add-tag-request'
import { GetTagsByTargetIDRequest } from '@/classes/api/req_res/get-tags-by-target-id-request'
import { UpdateTagRequest } from '@/classes/api/req_res/update-tag-request'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'
import { i18n } from '@/i18n'

/**
 * Kyouに紐づくタグの追加・論理削除。
 *
 * 同じ処理が add-tag-view / KFTL / 12本のコンテキストメニュー / 削除確認ビューへ
 * 同じ処理がコピーされていたので、ここ1つにまとめる。
 *
 * **Kyou 本体と一緒に保存する画面（追加7・編集10・ReKyou 作成）は `tx_id` を渡す。**
 * tx 中のタグは一時リポジトリにしか無いので `add_tag` / `update_tag` は応答にタグの中身を
 * 載せられない（`handle_add_tag.go` の doc コメント）。サーバは渡した内容をそのまま書くので、
 * ここではクライアントで組み立てた Tag を `added_tags` / `removed_tags` に積み、
 * 呼び出し元は commit_tx が通ってから `registered_tag` / `deleted_tag` を emit する。
 * commit_tx は1つの SQLite トランザクション（`dao/reps/commit_tx.go`）なので、
 * 本体とタグは「全部書くか、何も書かないか」になる。
 * タグだけを足す単発の操作（コンテキストメニュー等）は `tx_id` 無しで従来どおり直接書く。
 */

/**
 * タグ名の区切りとして受け付ける文字。読点「、」・半角「,」・全角「，」。
 * サーバのメモ帳（`kftl_tag_statement_line.go` の `splitTagNames`）も同じ3文字で区切るので、
 * どちらに書いても同じに分かれる。片方だけ変えないこと。KFTLのタグプレフィックス「。」(句点)とは別物。
 * 中国語の「、」は日本語と同じ文字（U+3001）。
 */
export const tag_name_separators: ReadonlyArray<string> = ["、", ",", "，"]

const tag_name_separator_pattern = new RegExp(`[${tag_name_separators.join("")}]`)

/**
 * タグ名をつないで1行に書くときの区切り（入力欄・タグ履歴）。
 * 日本語と中国語は「、」、ほかの言語は「, 」。どちらで書いても `parse_tag_names` が読める。
 */
export function tag_name_join_separator(): string {
    const locale = String(i18n.global.locale)
    return locale === "ja" || locale === "zh" ? "、" : ", "
}

export interface AddTagsResult {
    added_tags: Array<Tag>
    errors: Array<GkillError>
    messages: Array<GkillMessage>
}

export interface RemoveTagsResult {
    removed_tags: Array<Tag>
    errors: Array<GkillError>
    messages: Array<GkillMessage>
}

export interface ApplyTagChangesResult {
    added_tags: Array<Tag>
    removed_tags: Array<Tag>
    errors: Array<GkillError>
    messages: Array<GkillMessage>
}

/**
 * 「、」「,」「，」区切りの1行テキストをタグ名の配列にする。
 *
 * trim・空除去・重複除去（大小無視）まで行う。
 * サーバの重複チェックはタグIDだけを見る（`usecase/tag.go`）ので、
 * 同じ名前を2回送れば2件できてしまう。タグ欄の重複はここで取り除く
 * （メモ帳はサーバの `kftl_request.go` の `AddTag` が同じ決まりで取り除く）。
 */
export function parse_tag_names(text: string): Array<string> {
    const parsed = new Array<string>()
    const seen = new Set<string>()
    for (const raw of text.split(tag_name_separator_pattern)) {
        const tag_name = raw.trim()
        if (tag_name === "") {
            continue
        }
        const key = tag_name.toLowerCase()
        if (seen.has(key)) {
            continue
        }
        seen.add(key)
        parsed.push(tag_name)
    }
    return parsed
}

/**
 * タグを1件ずつ追加する。
 *
 * 呼び出し元は返った `added_tags` を `registered_tag` として emit すること
 * （上げないと ApplicationConfig のタグツリーに新しいタグが載らず、
 * サイドバーの絞り込みに出てこない）。
 *
 * 1件失敗しても残りは投げる。エラーは集約して返す
 * （途中で打ち切ると「3個書いたのに1個だけ付いた」理由が利用者に見えない）。
 */
export async function add_tags_to_target(
    gkill_api: GkillAPI,
    application_config: ApplicationConfig,
    target_id: string,
    tag_names: Array<string>,
    tx_id?: string,
): Promise<AddTagsResult> {
    const result: AddTagsResult = {
        added_tags: new Array<Tag>(),
        errors: new Array<GkillError>(),
        messages: new Array<GkillMessage>(),
    }
    if (tag_names.length === 0) {
        return result
    }

    for (let i = 0; i < tag_names.length; i++) {
        const now = new Date(Date.now())
        const new_tag = new Tag()
        new_tag.tag = tag_names[i]
        new_tag.id = gkill_api.generate_uuid()
        new_tag.is_deleted = false
        new_tag.target_id = target_id
        new_tag.related_time = now
        new_tag.create_app = "gkill"
        new_tag.create_device = application_config.device
        new_tag.create_time = now
        new_tag.create_user = application_config.user_id
        new_tag.update_app = "gkill"
        new_tag.update_device = application_config.device
        new_tag.update_time = now
        new_tag.update_user = application_config.user_id

        await delete_gkill_kyou_cache(new_tag.id)
        await delete_gkill_kyou_cache(new_tag.target_id)
        const req = new AddTagRequest()
        req.tag = new_tag
        req.tx_id = tx_id ?? null
        const res = await gkill_api.add_tag(req)
        if (res.errors && res.errors.length !== 0) {
            result.errors.push(...res.errors)
            continue
        }
        if (res.messages && res.messages.length !== 0) {
            result.messages.push(...res.messages)
        }
        // tx 中は added_tag が返らない（一時リポジトリにしか無い）ので、送った Tag をそのまま積む
        result.added_tags.push(tx_id ? new_tag : res.added_tag)
    }

    // 履歴は実際に付いたものだけ。1つも付かなかったのに履歴が動くと
    // 次回の履歴チップが「付けられなかったタグ」で埋まる。
    // tx 中はまだ付いていない（commit で決まる）ので、呼び出し元が commit 後に record_added_tag_history を呼ぶ
    if (!tx_id && result.added_tags.length !== 0) {
        record_added_tag_history(gkill_api, tag_names)
    }
    return result
}

/**
 * すでにある記録へ、まだ付いていないタグだけを付ける（タグの追加画面と、右クリックメニューの「履歴のタグ」）。
 *
 * サーバの重複チェックはタグの ID だけを見るので、除かないと同じ名前のタグが2つ付く。大文字と小文字は区別しない
 * （`parse_tag_names` と同じ）。付いているタグは毎回取得する —— 一覧の行の `attached_tags` は読み込まれていないことがある。
 * 全部付いていたら何も足さず、付いていることを `messages` で返す。
 */
export async function add_unattached_tags_to_target(
    gkill_api: GkillAPI,
    application_config: ApplicationConfig,
    target_id: string,
    tag_names: Array<string>,
): Promise<AddTagsResult> {
    const req = new GetTagsByTargetIDRequest()
    req.target_id = target_id
    const res = await gkill_api.get_tags_by_target_id(req)
    if (res.errors && res.errors.length !== 0) {
        return { added_tags: [], errors: res.errors, messages: [] }
    }
    const attached_names = new Set((res.tags ?? []).map(tag => tag.tag.toLowerCase()))
    const unattached_names = tag_names.filter(tag_name => !attached_names.has(tag_name.toLowerCase()))
    if (tag_names.length !== 0 && unattached_names.length === 0) {
        const message = new GkillMessage()
        message.message_code = GkillMessageCodes.tag_is_already_attached
        message.message = i18n.global.t("TAG_IS_ALREADY_ATTACHED_MESSAGE", { tags: tag_names.join(tag_name_join_separator()) })
        return { added_tags: [], errors: [], messages: [message] }
    }
    return add_tags_to_target(gkill_api, application_config, target_id, unattached_names)
}

/**
 * 付けたタグ名をタグ履歴（前回のタグ・履歴チップ）へ積む。
 * tx でまとめた画面は commit_tx が通ってから呼ぶこと（先に履歴へ追加してから失敗すると履歴だけが動く）。
 */
export function record_added_tag_history(gkill_api: GkillAPI, tag_names: Array<string>): void {
    if (tag_names.length === 0) {
        return
    }
    const history_value = tag_names.join(tag_name_join_separator())
    gkill_api.set_saved_last_added_tag(history_value)
    gkill_api.push_tag_to_history(history_value)
}

/**
 * 付いているタグを論理削除する。
 *
 * gkillのリポジトリは追記のみなので、削除は `is_deleted = true` のバージョンを足すこと
 * （`use-confirm-delete-tag-view.ts` と同じ）。
 * 呼び出し元は返った `removed_tags` を `deleted_tag` として emit すること。
 */
export async function remove_attached_tags(
    gkill_api: GkillAPI,
    application_config: ApplicationConfig,
    tags: Array<Tag>,
    tx_id?: string,
): Promise<RemoveTagsResult> {
    const result: RemoveTagsResult = {
        removed_tags: new Array<Tag>(),
        errors: new Array<GkillError>(),
        messages: new Array<GkillMessage>(),
    }
    if (tags.length === 0) {
        return result
    }

    for (let i = 0; i < tags.length; i++) {
        const updated_tag = tags[i].clone()
        updated_tag.is_deleted = true
        updated_tag.update_app = "gkill"
        updated_tag.update_device = application_config.device
        updated_tag.update_time = new Date(Date.now())
        updated_tag.update_user = application_config.user_id

        await delete_gkill_kyou_cache(updated_tag.id)
        await delete_gkill_kyou_cache(updated_tag.target_id)
        const req = new UpdateTagRequest()
        req.tag = updated_tag
        req.tx_id = tx_id ?? null
        const res = await gkill_api.update_tag(req)
        if (res.errors && res.errors.length !== 0) {
            result.errors.push(...res.errors)
            continue
        }
        if (res.messages && res.messages.length !== 0) {
            result.messages.push(...res.messages)
        }
        // tx 中の updated_tag は実リポジトリを読み直した**古いバージョン**なので、送った Tag をそのまま履歴へ追加する
        result.removed_tags.push(tx_id ? updated_tag : res.updated_tag)
    }
    return result
}

/**
 * 編集画面のタグ欄の変更（足したもの・外したもの）をまとめて反映する。
 *
 * 呼び出し元は返った `added_tags` / `removed_tags` をそれぞれ
 * `registered_tag` / `deleted_tag` として emit すること。
 *
 * 追加を先にやるのは、追加が失敗したときに削除まで進めないようにするため。
 * 片方だけ反映された中途半端な状態より、元のタグが残っているほうが安全。
 */
export async function apply_kyou_tag_changes(
    gkill_api: GkillAPI,
    application_config: ApplicationConfig,
    target_id: string,
    tag_names: Array<string>,
    tags_to_remove: Array<Tag>,
    tx_id?: string,
): Promise<ApplyTagChangesResult> {
    const added = await add_tags_to_target(gkill_api, application_config, target_id, tag_names, tx_id)
    if (added.errors.length !== 0) {
        return {
            added_tags: added.added_tags,
            removed_tags: new Array<Tag>(),
            errors: added.errors,
            messages: added.messages,
        }
    }
    const removed = await remove_attached_tags(gkill_api, application_config, tags_to_remove, tx_id)
    return {
        added_tags: added.added_tags,
        removed_tags: removed.removed_tags,
        errors: removed.errors,
        messages: added.messages.concat(removed.messages),
    }
}
