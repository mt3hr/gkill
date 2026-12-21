# ADR-0429: 追加・編集のダイアログは、入力した内容があるまま閉じるときに確認する。変わったかは入力欄の値で比べる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | `src/client/classes/README.md`（`use-discard-changes-guard.ts`） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/use-discard-changes-guard.ts` / `src/client/classes/form-snapshot.ts` / `src/client/classes/use-dialog-history-stack.ts` / `src/client/pages/dialogs/confirm-discard-changes-dialog.vue` |

## Context

記録の追加・編集のダイアログ（23画面）は、× や Escape、ブラウザの戻るで、確認なしに閉じていた。
長いメモや予定を書いている途中で Escape を押すと、書いたものがエラーも出ずに消える。

## Decision

- 23画面に共通の仕組み（`useDiscardChangesGuard`）を足す。× / Escape / 戻るで閉じようとしたとき、入力した内容が変わっていれば
  「保存していない変更があります」の確認を出し、「保存せずに閉じる」を選んだときだけ閉じる。
- 「変わったか」は、利用者が最初にダイアログの中を押したかキーを打った時点の入力欄の値と、閉じようとした時点の値を比べて決める
  （`take_form_snapshot`。入力欄・チェック・タグのチップ）。開いた直後の読み込みで値が入っても変更にしない。
- 戻ると Escape は `useDialogHistoryStack` の `interceptClose` で止める。止めるのはそのダイアログが最前面のときだけ。
- 保存して閉じるとき（`requested_close_dialog`）は確認しない。

## Rejected alternatives

- **画面ごとに「元の値」と「今の値」を持って比べる** — 23画面それぞれに欄の一覧を書くことになり、欄を足すたびに直し忘れが起きる。
- **入力のイベントが来たら変更ありにする** — 打って元に戻しただけでも確認が出る。ピッカーやメニューで選んだ値はイベントが来ない。
- **`canClose` を使う** — 積まれているダイアログのどれかが閉じられないと、手前の確認ダイアログまで戻るや Escape で閉じなくなる。
- **ブラウザの `confirm()` を出す** — Android の WebView では受け手が無いと常に「いいえ」になり、閉じられなくなる。

## Consequences

- 長押しで一度に何段も戻ったときは確認しない（どのダイアログで止めるかが決められない）。
- E2E の片付け（`dismissFloatingDialogs`）は確認が出たら「保存せずに閉じる」を押す。

## Evidence

実測なし — 閉じ方を変えただけで、保存される値は変わらないため。

## Related tests

- `src/client/__tests__/unit/composables/discard-changes-guard.test.ts`
- `src/client/__tests__/unit/classes/dialog-history-intercept-close.test.ts`
