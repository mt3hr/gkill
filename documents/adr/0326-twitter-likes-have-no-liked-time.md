# ADR-0326: Twitter の「いいね」は、投稿の日時に置き、デフォルトでは取り込まない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-30 |
| Sources | [ADR-0310](0310-chat-export-plugins-read-zip.md) / [ADR-0315](0315-chat-plugins-render-through-sdk-chatview.md) / [ADR-0317](0317-plugin-mixed-typed-kinds-and-playing-time.md) / [ADR-0135](0135-search-images-embedded-in-plugin-contents.md) / `src/plugins/gkill_plugin_twitter/README.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/plugins/gkill_plugin_twitter/loader.go`（`loadLikes` / `tweetTime`）/ `src/plugins/gkill_plugin_twitter/kyous.go`（`maxResponseBytes`）/ `src/plugins/gkill_plugin_twitter/render.go`（`mediaBlocks`）/ `src/plugins/gkill_plugin_twitter/source.go`（`dataFilePattern`） |

## Context

X（Twitter）の「データのアーカイブ」の ZIP には、自分の投稿・「いいね」・Grok との会話・DM が入っている。
gkill の記録は「いつのことか」で並ぶが、**「いいね」には、いいねした日時が書き出されない。** 分かるのは、相手の投稿の ID から計算できる投稿の日時だけ。

「いいね」は数万件になることがあり、投稿よりずっと多い。同じ ZIP には、メールアドレス・電話番号・IP の履歴・広告の記録も入っている。
写真には、いきなり表示したくないものが混ざりうる。

## Decision

- **「いいね」は、相手が投稿した日時に置き、デフォルトでは取り込まない**（`include_likes: false`）。説明の先頭に、いいねした日時ではないことを書く
- 「いいね」は標準のブックマーク（URLog）で返す。投稿・Grok・DM は、このプラグインが本文を描く（SDK の chatview）
- **読むファイルを名前で決め、それ以外は開かない。** オフにした種類のファイルも開かない
- **写真は ZIP から読んで本文に埋め込み、外部（twimg.com）へは取りに行かない。** 動画は本数だけを出す
- **センシティブの印が付いた投稿と、Grok・DM の写真は折りたたむ。** Grok と DM には印の項目が無いので、いつも折りたたむ
- **一覧の応答が 28MiB を超えそうなら、古い「いいね」から省く**（コードの定数）。省いた件数は設定画面に出す。
  gkill は応答1行を 32MiB までしか読まず、超えるとその検索ではこのプラグインの記録が1件も出なくなる
- Kyou の ID は、種類・アカウント ID・元の ID から作る。書き出し直しても、言語を変えても変わらない

## Rejected alternatives

- **「いいね」をデフォルトで取り込む** — 自分がしたことではない日付に数万件が並び、その日の自分の記録が埋もれる
- **「いいね」を書き出した日時に置く** — 1つの日時に全部が並び、書き出すたびに動く
- **「いいね」を取り込まない** — 後から探したい記録ではある。選べるようにすれば足りる
- **本体の 32MiB の上限を上げる** — 全部のプラグインと、本体のメモリに影響する
- **写真をリンクだけで出す** — 投稿を消すと見られなくなり、開くたびに外部と通信する

## Consequences

- 投稿の日時を計算できない古い「いいね」（投稿の ID が今の形になる前のもの）は取り込めない。件数を設定画面に出す
- DM の相手は ID でしか表示できない（書き出しに名前が無い）
- 長文の投稿は、全文が別のファイルに ID なしで入っている。時刻と書き出しの文が合うものを当てはめるので、合うものが無ければ途中で切れたまま出る

## Evidence

実際の書き出し1つで、ファイルごとの項目の名前と型だけを調べた（本文と写真は見ていない）。

- 「いいね」の項目は、投稿の ID・本文・URL だけで、日時は無かった
- 記録のほとんどは「いいね」だった
- DM と長文の投稿は、その書き出しに1件も無かった。公開されている形をもとに作り、合成データだけで確かめた

## Related tests

- `src/plugins/gkill_plugin_twitter/loader_test.go` — 4種類の読み取り、分割されたファイル、複数の書き出し、ID が変わらないこと
- `src/plugins/gkill_plugin_twitter/kyous_test.go` — 「いいね」のオンとオフ、検索の絞り込み、応答の上限
- `src/plugins/gkill_plugin_twitter/render_test.go` — 写真の埋め込みと折りたたみ、大きすぎる写真
