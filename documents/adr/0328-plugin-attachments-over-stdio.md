# ADR-0328: プラグインの写真・動画は、本文に埋め込まずに「添付」として渡す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-31 |
| Sources | [ADR-0135](0135-search-images-embedded-in-plugin-contents.md) / [ADR-0602](0602-mcp-inline-plugin-content.md) / [ADR-0606](0606-idf-file-reaches-ai-through-payload.md) / `.claude/skills/gkill-plugin/SKILL.md` / `.claude/skills/gkill-mcp/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/plugin/sdk/attachment.go`（プラグイン側）/ `src/server/gkill/api/gkill_server_api/plugin_attachments.go`（配信と埋め込み）/ `src/client/classes/plugin-attachment.ts`（iframe のスクリプト）/ `src/server/gkill/mcp/plugin_attachments.go`（MCP） |

## Context

プラグインが写真を見せる方法は、本文の HTML に `data:` で埋め込むことだけだった。

- MCP は本文をテキストに変えて渡すので、**AI には写真があることも伝わらない**
- 本文は1回の応答（1行 32MiB まで。コードの定数）に収める必要があり、大きな写真と動画は出せない
- 折りたたんで見ない写真も、本文と一緒に毎回受け取る

本文に `<img src="/…">` と gkill の URL を書いても表示できない。本文は `allow-same-origin` の無い sandbox の iframe で表示していて、
ログインの Cookie は `SameSite=Lax` なので、この中からの要求には Cookie が付かない。

## Decision

**プラグインとの通信に、添付の一覧と中身を渡す方法を足す。** 画面・MCP・HTML 出力・意味検索が同じ仕組みを使う。

- `get_content_html` の応答に、本文が使う添付の一覧（`attachments`）を入れる。中身は `get_attachment` で、位置と大きさを指定して分けて受け取る（4MiB ずつ。コードの定数）
- 本文には `<img data-gkill-attachment="キー">` か `<video data-gkill-attachment="キー">` と書く
- 本体は `GET /plugin_attachments/` で配信する。認証はセッションの Cookie だけで、共有 ID では見せない。形式は中身の先頭で決め、画面に出す画像・動画でなければダウンロード扱いにする
- 画面は、iframe から**キーだけ**を受け取り、今表示している記録の添付を Cookie 付きで取って `postMessage` で中へ渡す。写真は見える位置に来たとき、動画は再生を押したときに読む
- HTML 出力のように、本文だけを受け取る使い方では、サーバが写真を `data:` に置き換える。意味検索も初めは同じ方法（`inline_attachments`）だったが、大きな写真が抜けるので、1枚ずつ受け取る形に変えた（[ADR-0329](0329-plugin-attachments-use-idf-thumbnails.md)）
- MCP は `include_plugin_content` に一覧（`content_attachments`）を付け、中身は `gkill_get_plugin_attachment` で1つずつ返す
- `data:` を埋め込むプラグインも、添付に対応しないプラグインも、そのまま動く。manifest に足す項目は無い

**渡されたキーは、プラグインがその記録の一覧から探すだけに使う。** ファイルや ZIP の中のパスとして使うと、見せるつもりの無いファイルまで読める。

## Rejected alternatives

- **MCP が本文の HTML から `data:` の画像を取り出す** — 変更は小さいが、大きな写真と動画は本文に入らないままで、画面は何も良くならない

- **期限付きの URL を本文に書く** — Cookie が無くても読めるが、本文はブラウザの Service Worker にも残るので、期限が切れた後に写真が出なくなる。URL を知っていれば誰でも読める期間もできる

- **sandbox に `allow-same-origin` を足す** — `<img src="/…">` で済むが、プラグインの本文がログイン情報を読み、利用者として API を呼び出せるようになる

- **プラグインに待ち受けポートを開かせ、直接配信させる** — 認証をプラグインごとに書くことになり、書き忘れたプラグインの写真が誰からも見える

- **中身を1回の応答で全部渡す** — 1行の上限を超えるものを出せない。受け取り終わるまで、同じプラグインへの検索も待たされる

- **添付の一覧を返すコマンドを本文と別に作る** — 本文を1件読むたびに問い合わせが2回になり、ZIP から読むプラグインは同じ ZIP を2回開く

## Consequences

- **添付を使うプラグインを古い gkill で使うと、写真の代わりに名前が出る。** 同梱の Twitter プラグインは `min_gkill_version` を上げた。本体とプラグインは一緒に更新する
- 動画は全部を受け取ってから再生するので、大きいものは待つ。1つの上限は 256MiB（コードの定数）
- 写真は本文と別に読むので、通信できないときに本文だけが出ることがある
- MCP では動画の本体を返さない（AI が見られる形ではない）。静止画は、[ADR-0329](0329-plugin-attachments-use-idf-thumbnails.md) で取れるようにした

## Evidence

実測なし — sandbox の iframe に Cookie が付かないことは、`SameSite=Lax` と、オリジンの無い文書の決まりによる。
外側から渡した写真が表示されることは、実際のブラウザで確かめた（下の `plugin-attachment.spec.ts`）。
大きな動画の待ち時間は測っていない。

## Related tests

- `src/server/gkill/plugin/sdk/attachment_test.go` — 分けて読む範囲、一覧に無いキー、対応していないプラグイン
- `src/server/gkill/api/gkill_server_api/plugin_attachments_test.go` — 分けた中身のつなぎ合わせ、認証、形式の判定、途中の失敗、本文への埋め込み、HTML 出力
- `src/server/gkill/mcp/plugin_attachments_test.go` — 一覧、写真の返し方、動画・大きすぎるもの・無いキーの断り方
- `src/client/__tests__/unit/composables/plugin-html-view.test.ts` — 今表示している記録の添付だけを渡すこと
- `src/client/__tests__/e2e/plugin-attachment.spec.ts` — sandbox の iframe で、一覧とダイアログの両方に写真が出ること
- `src/plugins/gkill_plugin_twitter/render_test.go` — 同じ ZIP の別のファイルを、キーで読めないこと
