'use strict'

/**
 * タスク（Mi）とリポストタスク（MiReKyou）のチェックボックスが、続けて押されても正しい値を保存するための関数。
 *
 * 保存した後の記録は、一覧の取り直しが終わってから props に届く。それまでの間は、自分が保存した内容のほうが新しい。
 * props だけを見ると、次の2つが起きる。
 * - 取り直しの前にもう一度押すと、「更新されていません」と出て保存されない
 * - 前の保存の取り直しが遅れて届くと、切り替えた後の表示が古い値に戻り、次に押したときに逆の値を保存する
 */

export interface TaskVersion {
    id: string
    is_checked: boolean
    update_time: Date
}

/** 一覧から届いた記録と、自分が最後に保存した記録のうち、新しいほうを返す */
export function newer_task_version<T extends TaskVersion>(current: T, saved: T | null): T {
    // 仮想スクロールで、行が別の記録に使い回されていることがある
    if (!saved || saved.id !== current.id) {
        return current
    }
    return saved.update_time.getTime() > current.update_time.getTime() ? saved : current
}

/**
 * 現在のバージョンより必ず後になる更新日時を返す。
 *
 * 更新日時は秒単位で保存される。同じ秒に2回保存すると、どちらが最新版か決まらず、開き直したときに古いほうが出ることがある。
 * MCP の nextUpdateTime・削除の cascadeDeleteUpdateTime と同じ決まり。
 */
export function next_update_time(current: Date): Date {
    const now = Date.now()
    const current_second = Math.floor(current.getTime() / 1000)
    if (Math.floor(now / 1000) > current_second) {
        return new Date(now)
    }
    return new Date((current_second + 1) * 1000)
}
