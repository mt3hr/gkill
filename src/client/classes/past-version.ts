// 編集前に読む: .claude/skills/gkill-client-tags/SKILL.md（この領域で必ず守る条件の定義元）
'use strict'

/**
 * 履歴のうち、先頭（最新版）以外の行に「過去のバージョン」のフラグを付ける。
 * サーバは履歴を新しい順に返す。
 *
 * 編集画面はこのフラグを見て、何も変えていなくても保存できるようにする（前の内容に戻す操作）。
 * 決めた仕様と却下案: documents/adr/0435-restore-past-version-as-is.md
 */
export function mark_past_versions(histories: ReadonlyArray<{ is_past_version: boolean }>): void {
    for (let i = 0; i < histories.length; i++) {
        histories[i].is_past_version = i > 0
    }
}
