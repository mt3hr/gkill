# ADR-0511: タスクの予定日時は日付だけでも保存でき、開始は 0:00、終了と期限は 23:59 にする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | `src/server/gkill/api/kftl/README.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/kftl/kftl_related_time_statement_line.go` / `src/client/classes/mi-schedule-date-time.ts` |

## Context

タスクの開始・終了・期限は、画面では日付と時刻の両方を入れないと保存できず、メモ帳では日付だけを書くと 0:00 になっていた。
期限を「12月25日」とだけ書くと、その日の 0:00 が期限になり、当日の朝にはもう期限切れと表示される。

## Decision

- 画面（追加・編集・リポストタスク）もメモ帳も、日付だけなら開始は 0:00、終了と期限は 23:59 にする。
  メモ帳は時計と MCP からの送信も同じ処理を通るので、そろって同じになる。
- 時刻だけ（日付が空）は今までどおり保存しない。エラー文で「日付も入れてください（日付だけなら 0:00／23:59 になります）」と案内する。
- 打刻やメモの日時（日付だけなら 0:00）と、保存済みの記録は変えない。

## Rejected alternatives

- **終了と期限も 0:00 のまま** — 期限の日の朝に期限切れになる。終わる日を書いた人の意図と合わない。
- **翌日の 0:00 にする** — 一覧とカレンダーで翌日の予定に見える。
- **日付だけのときは「時刻なし」として保存する** — 保存形式と、時刻を前提にした検索・並べ替え・通知を全部変えることになる。

## Consequences

- 23:59 の 1 分間だけは、日付だけの期限が「期限前」のまま残る。日をまたぐ判定はこれで足りる。

## Evidence

実測なし — 日時の補い方だけの変更のため。

## Related tests

- `src/server/gkill/api/kftl/kftl_schedule_field_time_test.go`
- `src/server/gkill/api/kftl/kftl_mirekyou_test.go`
- `src/client/__tests__/unit/classes/mi-schedule-date-time.test.ts`
