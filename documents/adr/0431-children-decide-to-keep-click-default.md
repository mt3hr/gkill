# ADR-0431: 記録の中のクリックは、ブラウザの動作が要る子だけが「止めない」と決める

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-29 |
| Sources | `.claude/skills/gkill-client-foundation/SKILL.md` の「UI 実装の共通規約」 / `src/client/classes/click-default-action.ts` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/click-default-action.ts` の先頭コメント |

## Context

記録の親（`kyou-view.vue` と `kyou-list-view.vue`）は、クリックを `@click.prevent` で受けて行と列を選んでいた。
タスクとリポストタスクのチェックボックスを押すと、アイコン・打ち消し線・保存した値は新しくなるのに、`input` の `checked` だけが古いまま残った。
読み上げソフトに伝わる状態は `checked` から決まるので、完了と未完了が逆に伝わる。

起きる順序は次のとおり。

1. ブラウザが `checked` を仮に反転する
2. チェックボックスの `@click` が、表示の元になる値を反転する
3. 次の親のリスナーへ進む前に Vue が描き直し、`checked` に新しい値を書く。仮の反転と同じ値なので何も変わらない
4. 親が `preventDefault()` を呼ぶ
5. ブラウザが `checked` を押す前の値へ戻す。`input` / `change` も出さないので、Vuetify がそろえ直す処理も動かない
6. Vue から見た値は変わっていないので、このあと記録を取り直しても `checked` は書き直されない

同じ理由で、Markdown の本文の外部リンク、Ctrl＋クリック（ADR-0432 はブラウザに任せると決めている）、
HTML 出力に埋め込んだファイルの保存も、押しても何も起きなかった。

## Decision

- 親は `prevent_click_default(e)` を呼ぶ。止めるのがデフォルトで、行と列の選択は今までどおり行う
- ブラウザの動作が要る子だけが、同じクリックに `keep_click_default(e)` を呼ぶ。チェックボックスは、何もしない場合（読み取り専用・保存中）も呼ぶ
- Markdown の本文の外部リンクは ADR-0432 と同じ規則で開く（詳細画面は1クリック、一覧の行ではマウスで開かない、Enter はどちらでも開く、ダブルクリックの2回目は無視）

## Rejected alternatives

- **チェックボックスに `@click.stop` を付ける** — `checked` は直るが、チェックしても行と列が選ばれなくなる。タスクの画面では、次に追加するタスクのボード名が選んでいる列から決まるので、影響が見えにくい所に出る。
- **`@click.stop` に加えて、手動の反転をやめて `update:modelValue` だけで切り替える** — 上の欠点に加えて、`input` の外側の余白を押しても反応しなくなる。
- **親の `.prevent` を外す** — ファイル名とブックマークの URL は、`href` を持ちながら自分で `window.open` も呼ぶ。同じリンクが2つ開く。
- **保存のあとで `checked` を書き直す** — 原因が残り、いつ書き直すかに結果が左右される。ブラウザが値を戻すのは全部のリスナーが終わった後なので、早すぎると上書きされる。
- **`aria-checked` を足す** — `checked` の食い違いは残る。ネイティブのチェックボックスでは `checked` が優先される。
- **親が、押された要素の種類やクラス名を見て決める** — Vuetify のクラス名に依存し、記録の種類が増えるたびに親を直すことになる。

## Consequences

- **記録の中に、ブラウザの動作が要る部品（入力欄・リンク・ダウンロード）を足すときは、`keep_click_default(e)` を呼ぶ。** 呼び忘れてもエラーは出ない。見た目は動いているのに `checked` だけが古い、または押しても何も起きない、という形で現れる
- `keep_click_default(e)` は `await` より前に呼ぶ。後だと、親のリスナーがもう終わっている
- 自分で `window.open` するリンクでは呼ばない。呼ぶと2つ開く
- チェックボックスの上では `input` / `change` が親へ伝わるようになる。今は、一覧の外側でこれを受ける処理は無い
- 要素の `click()` を呼ぶだけのテストでは、この不具合は再現しない。リスナーの間で描き直しが起きないため、食い違いが起きる前にすべて終わる

## Evidence

- 直す前の画面で `src/client/__tests__/e2e/task-checkbox-state.spec.ts` を実行すると、タスクとリポストタスクの両方で、一覧・ダイアログ・Mi 画面、マウス・Space のどれでも `checked` の確認が失敗した（テスト由来）
- 上の案のうち `@click.stop` の2つと `.prevent` を外す案は、同じ入れ子の小さなページを Chromium で動かして、行の選択・余白・リンクの数の違いを確かめた。`checked` を書き直す案は試していない

## Related tests

- `src/client/__tests__/e2e/task-checkbox-state.spec.ts`（アイコン・打ち消し線・`checked` の一致。直後・保存後・開き直した後）
- `src/client/__tests__/e2e/record-link-click.spec.ts`（リンクがちょうど1つ開くこと）
- `src/client/__tests__/e2e/mi-board-columns.spec.ts`（チェックするとその列が選ばれること）
- `src/client/__tests__/e2e/kyou-export-html.spec.ts`（埋め込んだファイルが保存されること）
- `src/client/__tests__/unit/classes/click-default-action.test.ts`
- `src/client/__tests__/unit/classes/convention-source-scan.test.ts`（親が `@click.prevent` に戻っていないこと）
