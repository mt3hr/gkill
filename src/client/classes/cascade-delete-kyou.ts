'use strict'

import { i18n } from '@/i18n'
import { GkillError } from '@/classes/api/gkill-error'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'
import type { GkillAPI } from '@/classes/api/gkill-api'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import { Kyou } from '@/classes/datas/kyou'
import { DeleteKyouCascadeRequest } from '@/classes/api/req_res/delete-kyou-cascade-request'
import { GetDeleteKyouCascadeTargetsRequest } from '@/classes/api/req_res/get-delete-kyou-cascade-targets-request'
import type { DeleteTargetRecord } from '@/classes/api/req_res/get-delete-kyou-cascade-targets-response'
import type { GkillMessage } from '@/classes/api/gkill-message'
import delete_gkill_kyou_cache from '@/classes/delete-gkill-cache'

export interface CascadeDeleteKyouOptions {
    kyou: Kyou
    gkill_api: GkillAPI
    application_config: ApplicationConfig
}

export interface CascadeDeleteKyouResult {
    // 画面から取り除くべきKyouのid。削除対象のKyou自身と、それを参照していたReKyou/MiReKyouのid
    deleted_ids: Array<string>
    // 「削除しました」などの完了の表示。失敗したときは空
    messages: Array<GkillMessage>
    errors: Array<GkillError>
}

// 画面から取り除く行になる種別（付随データのタグ・テキスト・通知は行ではない）
const deleted_row_data_types = new Set(["kmemo", "kc", "urlog", "nlog", "timeis", "mi", "mirekyou", "lantana", "idf", "rekyou"])

/**
 * Kyouと、それにくっついているTag/Text/Notification、それを参照しているReKyou/MiReKyouを
 * まとめて論理削除する。
 *
 * 探索と削除はサーバの1実装（/api/delete_kyou_cascade → usecase.DeleteKyouCascade）が行う。MCP の gkill_delete_kyou も
 * 同じ実装を使うので、画面と MCP で消える範囲が食い違わない（以前はこの TypeScript が探索と tx の組み立てを持っていて、
 * MCP は対象1件だけを消していた）。サーバは全件を1つのトランザクションで確定するので、**全部消えるか、何も消えないか**の
 * どちらかになる。
 * 経緯と却下案: documents/adr/0636-cascade-delete-on-the-server.md / documents/adr/0410-bundle-multi-write-operations-in-tx.md
 */
export async function cascade_delete_kyou(options: CascadeDeleteKyouOptions): Promise<CascadeDeleteKyouResult> {
    const { kyou, gkill_api, application_config } = options

    // 共有画面はdeviceもuser_idも空なので、削除自体を行わない
    if (application_config.for_share_kyou) {
        return { deleted_ids: [], messages: [], errors: [] }
    }

    const req = new DeleteKyouCascadeRequest()
    req.target_id = kyou.id
    req.data_type = kyou.data_type
    req.update_app = "gkill"
    const res = await gkill_api.delete_kyou_cascade(req)
    // 成功時の errors が null で来る組み合わせ（古い SW キャッシュ・古いサーバ）でも展開しない
    const errors = res.errors ?? []
    if (errors.length !== 0) {
        // 1つのトランザクションなので、失敗したときは何も消えていない。行はすべて画面に残す
        return { deleted_ids: [], messages: [], errors: errors }
    }

    const deleted = res.deleted ?? []
    // 消した全idのService Workerキャッシュを消す（付随データの target_id 単位のキャッシュも含めて取り直させる）
    await Promise.all(deleted.map(record => delete_gkill_kyou_cache(record.id)))
    return {
        deleted_ids: deleted.filter(record => deleted_row_data_types.has(record.data_type)).map(record => record.id),
        messages: res.messages ?? [],
        errors: [],
    }
}

/**
 * この記録を削除するといっしょに消えるもの（タグ・テキスト・通知・リポスト・リポストタスク）を調べる。何も消さない。
 *
 * 範囲を決めるのは削除と同じサーバの1実装なので、画面側で付随データや参照元をたどらない（ADR-0636 / ADR-0721）。
 * 調べられなかったときは null を返す（呼び出し元は「確認できなかった」と見せる。削除そのものは止めない）。
 */
export async function find_cascade_delete_targets(options: CascadeDeleteKyouOptions): Promise<Array<DeleteTargetRecord> | null> {
    const { kyou, gkill_api, application_config } = options
    if (application_config.for_share_kyou) {
        return []
    }
    const req = new GetDeleteKyouCascadeTargetsRequest()
    req.target_id = kyou.id
    req.data_type = kyou.data_type
    try {
        const res = await gkill_api.get_delete_kyou_cascade_targets(req)
        if (res.errors && res.errors.length !== 0) {
            return null
        }
        return res.targets ?? []
    } catch (err: unknown) {
        console.error(err)
        return null
    }
}

// 種類の並び順と見出し。利用者が別に作った記録（タスク・リポスト）を先に見せる
const delete_target_kinds: Array<{ data_type: string, title_key: string }> = [
    { data_type: 'mirekyou', title_key: 'MI_REKYOU_TITLE' },
    { data_type: 'rekyou', title_key: 'REKYOU_TITLE' },
    { data_type: 'tag', title_key: 'TAG_TITLE' },
    { data_type: 'text', title_key: 'TEXT_TITLE' },
    { data_type: 'notification', title_key: 'NOTIFICATION_TITLE' },
]
const max_delete_target_labels = 3
const max_delete_target_label_length = 20

/**
 * いっしょに消えるものを、種類ごとに1行の文にする（例: 「タグ 2件（TagA、TagB）」）。無い種類の行は作らない。
 */
export function build_delete_target_lines(targets: Array<DeleteTargetRecord>): Array<string> {
    const lines: Array<string> = []
    for (const kind of delete_target_kinds) {
        const matched = targets.filter(target => target.data_type === kind.data_type)
        if (matched.length === 0) {
            continue
        }
        const count = i18n.global.t('DELETE_KYOU_TARGET_COUNT_MESSAGE', { title: i18n.global.t(kind.title_key), count: matched.length })
        // 同じ名前（本体とリポストの両方に付いた同じタグなど）は1回だけ見せる
        const labels = Array.from(new Set(matched.map(target => shorten_label(target.label)).filter(label => label !== '')))
        if (labels.length === 0) {
            lines.push(count)
            continue
        }
        const shown = labels.slice(0, max_delete_target_labels).join(', ')
        lines.push(`${count} (${shown}${labels.length > max_delete_target_labels ? ', …' : ''})`)
    }
    return lines
}

function shorten_label(label: string): string {
    const one_line = label.trim().replace(/\s+/g, ' ')
    const characters = Array.from(one_line)
    return characters.length > max_delete_target_label_length
        ? characters.slice(0, max_delete_target_label_length).join('') + '…'
        : one_line
}

/**
 * 画面から取り除くためだけのKyou。消費側は id しか見ないので中身は詰めない。
 */
export function build_deleted_kyou_stub(id: string): Kyou {
    const kyou = new Kyou()
    kyou.id = id
    kyou.is_deleted = true
    return kyou
}

/**
 * 連鎖削除が想定外に失敗したときのエラー。呼び出し元の catch でも使う。
 * 削除は1つのトランザクションなので、失敗したときは何も消えていない。文言もそう言う。
 */
export function build_cascade_delete_failed_error(): GkillError {
    const error = new GkillError()
    error.error_code = GkillErrorCodes.cascade_delete_failed
    error.error_message = i18n.global.t('FAILED_DELETE_KYOU_NOTHING_DELETED_MESSAGE')
    return error
}
