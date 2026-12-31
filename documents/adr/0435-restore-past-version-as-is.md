# ADR-0435: 履歴の古い行から保存すると、内容も日時もそのバージョンに戻し、更新日時だけを今にする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-31 |
| Sources | `src/client/classes/past-version.ts` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/past-version.ts` / `src/client/classes/use-kyou-histories-view.ts` / `src/client/classes/use-tag-histories-view.ts` / `src/client/classes/use-edit-kmemo-view.ts` |

## Context

記録の「履歴」は、行を右クリックすると、そのバージョンの中身が入った編集画面を開ける。前の内容に戻すために使う。
ここに2つの問題があった。どちらもエラーは出ない。

- 履歴の一覧は、行の `related_time` を `update_time` に置き換えてから並べていた。その行から開いた編集画面の日時も更新日時になり、
  何も変えずに保存すると、記録の日時が書き換わった（メモ・数値記録・支出・気分・ファイル・リポスト）。
- 置き換えを消すと、編集画面は「開いたときの値と同じ」と判定し、「更新がない」と出して保存しない。
  日時の置き換えの影響を受けないブックマーク・タスク・打刻・リポストタスクと、タグ・テキスト・通知は、もとからこの状態で戻せなかった。

## Decision

- 履歴の一覧で `related_time` を置き換えない。画面に出す更新日時は、もとから `update_time` を使っている。
- 履歴の先頭（最新版）以外の行に、画面用のフラグ `is_past_version` を付ける（`mark_past_versions`）。`clone()` で引き継ぎ、サーバには保存しない。
- `is_past_version` の記録を編集画面で保存するときは、何も変えていなくても「更新あり」として扱う。記録の編集10画面と、タグ・テキスト・通知の編集3画面で同じにする。
- 保存する内容と日時は編集画面の値（＝そのバージョンの値）、更新日時は保存した時刻にする。前のバージョンは消さず、新しいバージョンを1つ足す。
- 過去のバージョンから保存するときは `is_deleted` を false にする。削除したときの行から戻しても、削除されたままにならない。
- タグ・テキストの履歴のダイアログは、一覧から届くイベントを親へ渡していなかったので、行のメニューを押しても何も起きなかった。記録・通知と同じように渡す。
- 最新版の行では、今までどおり、何も変えなければ「更新がない」と出す。

## Rejected alternatives

- **最新版を取り直し、更新日時が違えば「更新あり」にする（フラグを持たない）** — ふつうの一覧の行が古いままのときも当てはまる。その行でタグだけ足すと、ほかの端末で直した新しい内容を、古い内容で上書きする。
- **内容だけ戻し、日時は今の記録のままにする** — 日時を間違えて直したときに、履歴から戻せない。編集画面に出ている日時と、保存される日時も食い違う。
- **「この内容に戻す」ボタンを足す** — 記録・タグ・テキスト・通知の全種類に新しい操作と文言が要る。編集画面から保存する今の手順で足りる。
- **「更新がない」の確認をなくす** — 最新版を開いて保存しただけで、中身の同じバージョンが増える。

## Consequences

- 古い行の編集画面でタグだけ変えて保存しても、本体はそのバージョンに戻る。画面に出ている内容がそのまま保存される。
- `Kyou.reload(true)` は中身を最新版に置き換えるので、フラグも false に戻す。戻さないと、最新版を開いて保存しただけでバージョンが増える。
- すでに日時が変わった記録は自動では直らない。履歴の元のバージョンから保存し直すか、日時を直接直す。

## Evidence

実測なし — 速さや容量に関わる変更ではないため。直す前に単体テストが失敗し、直した後に成功することを確かめた。

## Related tests

- `src/client/__tests__/unit/composables/kyou-histories-view.test.ts`
- `src/client/__tests__/unit/classes/edit-view-no-update-check.test.ts`
- `src/client/__tests__/unit/classes/relay-bundle-source-scan.test.ts`
- `src/client/__tests__/unit/datas/kyou-reload-meta.test.ts`
- `src/client/__tests__/e2e/restore-history.spec.ts`
