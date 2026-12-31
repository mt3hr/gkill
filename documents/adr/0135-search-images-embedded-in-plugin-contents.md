# ADR-0135: プラグインの本文に埋め込まれた画像も、意味検索の対象にする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-30 |
| Sources | [ADR-0133](0133-search-plugin-contents-as-displayed.md) / [ADR-0125](0125-search-inside-files.md) / [ADR-0326](0326-twitter-likes-have-no-liked-time.md) / `.claude/skills/gkill-go-backend/SKILL.md` / `.claude/skills/gkill-plugin/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/content_extractor/html.go`（画像の取り出し）/ `src/server/gkill/api/semantic_search/files.go`（`FileKindPlugin` の探す対象）/ `src/server/gkill/plugin/sdk/chatview/images.go`（本文に画像を並べる部品） |

## Context

プラグインの本文は、開いたときに見えている文字だけが意味検索の対象だった（ADR-0133）。
写真つきの投稿のように、本文に画像を埋め込むプラグインを作ると、画面には見えている画像が「画像」の意味検索では見つからない。

ファイルの中の画像（PDF・Office など）は、もう ADR-0125 の仕組みで探せる。

## Decision

**本文の HTML に `data:` で埋め込まれた画像を取り出し、ファイルの中の画像と同じ仕組みで調べる。** プラグイン・SDK・manifest に足す決まりは無い。

- 使うのは `<img src="data:image/…;base64,…">` だけ。`https://` などの画像は無いものとして扱い、**取りに行かない**
- **閉じた `<details>` の中の画像も使う。** 文は、今までどおり `<summary>` だけ
- SVG は使わない（ほかのファイルを読み込む指示を書けるため）
- 画像の数と大きさの上限は、ファイルの中の画像と同じ。上限に達しても、文は最後まで取り出す
- 探す対象は「画像」（`TargetImage`）。種類は増やさない

## Rejected alternatives

- **画像をファイルの記録（IDF）として取り込む** — 記録の種類を本体に足すことになり、同じ投稿が本文と画像の2か所に並ぶ。探せるようにするだけなら、今ある仕組みを広げれば足りる

- **`https://` の画像を取りに行く** — 意味検索のデータを作るだけで、見た画像の一覧が外部のサーバに伝わる。リンク切れにもなる

- **閉じた `<details>` の中の画像を外す** — 文と決まりはそろうが、見たくない画像を折りたたむほど探せなくなる。文を外したのは「なぜ出たのか分からない」ためだったが、画像は開けば確かめられる

- **プラグインが画像の一覧を返すコマンドを足す** — 対応したプラグインしか探せない（ADR-0133 で文について否決した案と同じ）

## Consequences

- 取り出し方が変わったので `PluginExtractorVersion` を上げた。**次に意味検索のデータを作るとき、全部のプラグインの本文を受け取り直す**
- 画像を調べるのは、画像のモデルが入っているときだけ。無ければ文だけを作る
- 本文に画像を埋め込むと、本文の応答（1行 32MiB まで。コードの定数）も大きくなる。大きい画像を並べるプラグインは、自分で上限を決める必要がある
- その後、写真を本文に埋め込まずに渡せるようにした（[ADR-0328](0328-plugin-attachments-over-stdio.md)）。意味検索のデータを作るときは、添付の写真を1枚ずつ受け取って縮小する（[ADR-0329](0329-plugin-attachments-use-idf-thumbnails.md)）

## Evidence

実測なし — 判定は、埋め込まれた画像・折りたたんだ画像・外部の画像を並べた HTML と、テスト用のプラグインで確かめた（下のテスト）。
実際の本文で、画像を何枚取り出すか、どれだけ時間が延びるかは測っていない。

## Related tests

- `src/server/gkill/content_extractor/html_test.go` — 埋め込まれた画像を取り出すこと、折りたたんだ中も使うこと、外部の画像と SVG を無視すること
- `src/server/gkill/api/gkill_server_api/semantic_plugin_test.go` — プラグインの本文の画像が、画像の意味検索で見つかること
- `src/server/gkill/plugin/sdk/chatview/images_test.go` — `data:` 以外の画像を描かないこと、折りたたみ
