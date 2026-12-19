'use strict'

// /api/get_kyous_mcp の応答 DTO（Go の req_res/kyou_mcp_dto.go と同じ形）。
// Web クライアントで使うのはカレンダー表示だけで、表示に要る欄だけを型に載せている
// （サーバはこれ以外の欄も返すが、読まないので書かない）。
//
// **このファイルは型と純関数だけにする。** gkill-api.ts から import されるので、
// データクラスや i18n を（型だけでなく）値として import すると gkill-api.ts との循環 import になり、
// 単一チャンクへまとめる出力ビルドで評価順が変わる（ADR-0903）。Kyou は `import type` で受ける。

import type { Kyou } from '@/classes/datas/kyou'

/** 型別ペイロード。`kind` で分岐する。時刻は JSON のまま（文字列）で来る */
export interface KyouMCPPayloadDTO {
    kind: string
    title?: string
    content?: string
    url?: string
    shop?: string
    amount?: number | string
    num_value?: number | string
    mood?: number
    is_checked?: boolean
    board_name?: string
    create_time?: string
    start_time?: string
    end_time?: string | null
    limit_time?: string | null
    estimate_start_time?: string | null
    estimate_end_time?: string | null
    target_id?: string
    file_name?: string
    is_image?: boolean
    commit_message?: string
    plugin_name?: string
}

export interface KyouMCPDTO {
    id: string
    data_type: string
    rep_name: string
    related_time: string
    update_time: string
    payload?: KyouMCPPayloadDTO | null
}

function to_iso(date: Date | null | undefined): string | null {
    if (!date) {
        return null
    }
    const time = new Date(date).getTime()
    return Number.isNaN(time) ? null : new Date(time).toISOString()
}

/**
 * 型付きデータを読み込み済みの Kyou から DTO を組み立てる。
 *
 * 通信しない派生（共有・HTML 出力）の `get_typed_kyou_dtos` が使う。手元に埋め込まれた
 * 型付きデータを1件ずつ読んでから、サーバと同じ形に変換する。読み込めなかった Kyou は payload を持たない
 */
export function kyou_mcp_dto_from_typed_kyou(kyou: Kyou): KyouMCPDTO {
    const dto: KyouMCPDTO = {
        id: kyou.id,
        data_type: kyou.data_type,
        rep_name: kyou.rep_name,
        related_time: to_iso(kyou.related_time) ?? '',
        update_time: to_iso(kyou.update_time) ?? '',
        payload: null,
    }
    if (kyou.typed_timeis) {
        dto.payload = {
            kind: 'timeis',
            title: kyou.typed_timeis.title,
            start_time: to_iso(kyou.typed_timeis.start_time) ?? undefined,
            end_time: to_iso(kyou.typed_timeis.end_time),
        }
    } else if (kyou.typed_mirekyou) {
        dto.payload = {
            kind: 'mirekyou',
            target_id: kyou.typed_mirekyou.target_id,
            is_checked: kyou.typed_mirekyou.is_checked,
            board_name: kyou.typed_mirekyou.board_name,
            create_time: to_iso(kyou.typed_mirekyou.create_time) ?? undefined,
            limit_time: to_iso(kyou.typed_mirekyou.limit_time),
            estimate_start_time: to_iso(kyou.typed_mirekyou.estimate_start_time),
            estimate_end_time: to_iso(kyou.typed_mirekyou.estimate_end_time),
        }
    } else if (kyou.typed_mi) {
        dto.payload = {
            kind: 'mi',
            title: kyou.typed_mi.title,
            is_checked: kyou.typed_mi.is_checked,
            board_name: kyou.typed_mi.board_name,
            create_time: to_iso(kyou.typed_mi.create_time) ?? undefined,
            limit_time: to_iso(kyou.typed_mi.limit_time),
            estimate_start_time: to_iso(kyou.typed_mi.estimate_start_time),
            estimate_end_time: to_iso(kyou.typed_mi.estimate_end_time),
        }
    } else if (kyou.typed_kmemo) {
        dto.payload = { kind: 'kmemo', content: kyou.typed_kmemo.content }
    } else if (kyou.typed_kc) {
        dto.payload = { kind: 'kc', title: kyou.typed_kc.title, num_value: Number(kyou.typed_kc.num_value) }
    } else if (kyou.typed_urlog) {
        dto.payload = { kind: 'urlog', title: kyou.typed_urlog.title, url: kyou.typed_urlog.url }
    } else if (kyou.typed_nlog) {
        dto.payload = {
            kind: 'nlog', title: kyou.typed_nlog.title, shop: kyou.typed_nlog.shop,
            amount: Number(kyou.typed_nlog.amount),
        }
    } else if (kyou.typed_lantana) {
        dto.payload = { kind: 'lantana', mood: kyou.typed_lantana.mood }
    } else if (kyou.typed_idf_kyou) {
        dto.payload = {
            kind: 'idf', file_name: kyou.typed_idf_kyou.file_name,
            is_image: kyou.typed_idf_kyou.is_image,
        }
    } else if (kyou.typed_git_commit_log) {
        dto.payload = { kind: 'git_commit_log', commit_message: kyou.typed_git_commit_log.commit_message }
    } else if (kyou.typed_rekyou) {
        dto.payload = { kind: 'rekyou', target_id: kyou.typed_rekyou.target_id }
    } else if (kyou.typed_plugin) {
        dto.payload = { kind: 'plugin' }
    }
    return dto
}
