# ADR-0432: 一覧の行では、Markdown のリンクの上でダブルクリックしても、その行の記録を開く

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-29 |
| Sources | `src/client/classes/use-idf-kyou-view.ts` の `onMarkdownContentClick`・`onMarkdownContentDblclick` / `src/client/pages/views/idf-kyou-view.vue` の `.idf_markdown_content--list` |
| Supersedes | [ADR-0428](0428-single-click-opens-markdown-links.md) |
| Superseded-by | なし |
| Anchors | `src/client/classes/use-idf-kyou-view.ts` の `onMarkdownContentClick` の処理コメント |

## Context

ADR-0428 は「一覧の行では、今までどおりダブルクリックでリンク先を開く」と決め、マニュアルにもそう書いた。
しかし、行の本文には Markdown の表示を作ったときから `pointer-events: none` が付いていて、マウスの操作はリンクに届かない。
実際には、リンクの上でダブルクリックすると、行のほかの場所と同じく、その行の記録が開いていた。
単体テストは処理の関数を直接呼んでいたので、この食い違いに気づけなかった。

## Decision

- **一覧の行（`is_image_request_to_thumb_size`）では、マウスでリンク先を開かない。** クリックは行を選び、ダブルクリックは行の記録を開く。
  今の画面の動きをそのまま決まりにし、マニュアルを合わせる
- 詳細画面では、1クリックで開く。ダブルクリックの2回目（`detail` が2以上）は無視し、二重に開かない（ADR-0428 から変わらない）
- Enter キーで押したとき（`detail` が 0）は、行でも詳細画面でもリンク先を開く（ADR-0428 から変わらない）
- 修飾キーを押しながらのクリックは、ブラウザの動作に任せる（ADR-0428 から変わらない）

## Rejected alternatives

- **行の中のリンクだけがマウスの操作を受けるようにして、ダブルクリックでリンク先を開く** — ADR-0428 のとおりになるが、行の同じ本文の中で、押す場所によって開く記録が変わる。縮小した本文ではリンクの位置が見分けにくい。
- **行のリンクを Enter でも開かなくする** — キーボードで開けていた操作が無くなる。

## Consequences

- リンク先を開くには、行を選んで詳細画面を出すか、行のリンクを選んで Enter キーを押す
- 行の中でリンク先を開くための、使われていなかった処理を取り除いた

## Evidence

E2E（合成データ）で、行のリンクの上のダブルクリックが行の記録を開き、Enter がリンク先の記録を開くことを確かめた。

## Related tests

- `src/client/__tests__/unit/composables/idf-kyou-view.test.ts`（詳細画面は1クリック、行はマウスで開かない、Enter キー、二重に開かないこと）
- `src/client/__tests__/e2e/record-link-click.spec.ts`（行のダブルクリックと Enter で、どの記録が開くか）
