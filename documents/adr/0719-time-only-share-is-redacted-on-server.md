# ADR-0719: 時間のみの共有は、サーバでタスクの日時だけを取り出して返す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「時間のみの共有は、サーバでタスクの日時だけにする」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/shared_task_times.go` / `src/server/gkill/api/gkill_server_api/handle_get_shared_kyous.go` / `src/client/classes/share-include-options.ts` |

## Context

共有の設定「タスク時間のみ共有に含める」は、保存するだけで読む処理が無かった。オンにして共有しても、
題名も本文も相手に届いていた。設定した人は日時だけを見せているつもりなので、気づけない。

`/api/get_shared_kyous` は共有 ID だけで誰でも呼べる。共有ページで表示しなくても、応答に入っていれば読める。

## Decision

オンの共有では、サーバがタスク（Mi と MiReKyou）の日時だけを持つ応答を作る。

- 題名とボード名は、見る人の言語の「予定あり」にする。
- ほかの種類の記録・タグ・テキスト・通知・打刻・位置情報は、チェックが入っていても返さない。
- リポストタスクは、ふつうのタスクの形に変えて返す。参照先の記録の ID を出さないため。
- 済みかどうかは返さない。済ませた日時の行は、作成日時の行にする。
- 保管場所・利用者・端末・アプリの名前は空にする。過去のバージョンも返さない（直す前の日時が入っている）。
- **元の値から消すのではなく、返してよい欄だけを新しい値へ入れる。** 欄が増えたときに、増えた欄が漏れないようにする。
- ファイルの配信（`/files/`）は、時間のみの共有では1つも許可しない。
- 画面では、オンの間ほかの「含める」を外して押せなくする。

## Rejected alternatives

- **共有ページで隠す** — 応答には入っているので、API を直接呼べば読める。
- **設定を無くす** — 予定が入っている時間だけを知らせる使い方は実際にある。文言のとおりに動かすほうを選んだ。
- **打刻やメモの日時も出す** — 文言は「タスク時間」で、どこで何をしていたかが時刻から分かる記録まで出すことになる。
- **題名を空にする** — 一覧とカレンダーで、何も無い行と見分けが付かない。
- **応答に「時間のみ」のフラグを足して画面で表示を分ける** — Mi の形のまま返せば、画面を変えずに済む。

## Consequences

- オンのまま作ってあった共有は、このバージョンから日時だけになる。それまで見えていた内容は見えなくなる。
- Mi に新しい欄を足して、時間のみの共有でも見せたいときは、`redactBundleToTaskTimes` に足す必要がある。

## Evidence

実装の前に `TestHandleGetSharedKyous_TimeOnlyReturnsOnlyTaskTimes` を実行し、題名・ボード名・ほかの記録・タグが
応答に入ること、キャッシュの有無と共有画面タイプのどの組み合わせでも同じことを確かめた（テスト）。

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_get_shared_kyous_time_only_test.go`
- `src/client/__tests__/unit/classes/share-options-and-scope.test.ts`
