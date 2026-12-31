# ADR-0329: プラグインの大きな写真は、IDF と同じ処理で縮小して渡す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-31 |
| Sources | [ADR-0328](0328-plugin-attachments-over-stdio.md) / [ADR-0135](0135-search-images-embedded-in-plugin-contents.md) / [ADR-0222](0222-thumbnail-prefers-vips-cli-then-native-then-ffmpeg.md) / [ADR-0226](0226-thumbnail-fit-mode-keeps-aspect-ratio.md) / `.claude/skills/gkill-plugin/SKILL.md` |
| Supersedes | なし（意味検索が写真を受け取る方法だけを、前の決定から変える） |
| Superseded-by | なし |
| Anchors | `src/server/gkill/dao/reps/idf_media_frames.go`（`ThumbRequest`）/ `src/server/gkill/api/gkill_server_api/plugin_attachments.go`（`writePluginAttachmentThumb`）/ `src/server/gkill/content_extractor/html.go`（`AttachmentLoader`）/ `src/server/gkill/main/common/generate_semantic_prepare.go`（`pluginAttachmentLoader`） |

## Context

プラグインの写真を「添付」として渡せるようにした（ADR-0328）が、大きな写真は使えない場面が残っていた。

- **意味検索**は、サーバが写真を本文に埋め込んだものを受け取っていた。1枚 4MiB・1件 8MiB（コードの定数）を超える写真は対象から外れた
- **MCP** は、上限（デフォルト 8MB。コードの定数）を超える写真を断るだけで、縮小して受け取る方法が無かった

ファイルの記録（IDF）は、どちらも縮小した JPEG を渡しているので、この問題が無い。

縮小には外部ツールの `vips`・`ffmpeg` を使うことがあるが、どちらも入っていない PC もある。

## Decision

**IDF の縮小処理（`generateThumbJpeg` / `generateVideoThumbJpeg`）を、添付にもそのまま使う。** 外部ツールが無いときの動きも IDF にそろえる。

- `GET /plugin_attachments/` と `gkill_get_plugin_attachment` に、`/files/` と同じ `thumb`・`thumb_mode`・`is_video` を足す
- 意味検索は、本文を埋め込みなしで受け取り、写真を1枚ずつ `/plugin_attachments/` から取って縮小する。上限は ZIP の中の画像と同じ（1枚 64MiB・1件 512MiB・60枚。コードの定数）
- 使う所が無くなった `inline_attachments`（`get_plugin_content_html` の引数）は消す。HTML 出力の埋め込みは、サーバの中の関数を直接使うので残る

**縮小できなかったとき**

| 使う側 | 動き |
|---|---|
| 配信（写真） | 元の写真を返す |
| 配信（動画の静止画） | 500 を返す。動画の本体は返さない |
| MCP | 元の写真が上限以下ならそれを返す（応答に `thumb` を付けない）。超えていれば断り、`install_tools` を案内する |
| 意味検索 | その写真だけを外し、文とほかの写真は登録する |

配信で画像として扱うのは PNG・JPEG・GIF・WebP だけで、どれも Go 自身で読める。外部ツールが要るのは、動く WebP などの Go で読めない写真と、動画だけになる。

**意味検索で写真を受け取れなかったとき**は、理由で分ける。

- 無い・大きすぎる・画像ではない → その写真だけを外す
- 混んでいる・通信できない・セッション切れ → その記録を登録せず、次の実行で試す
- そのほか（500 など） → 同時に動かしたせいかもしれないので1件だけでやり直し（`IsIncomplete`）、それでも失敗したら、その写真だけを外す。読めない写真が1枚あるだけで、文まで探せなくなるのを防ぐ

## Rejected alternatives

- **埋め込みの上限を上げる** — 本文の応答が何百 MB にもなり、サーバと作る側の両方が、全部の写真を一度にメモリーに持つ
- **サーバが縮小してから本文に埋め込む** — 写真の見分け（中身のハッシュ値）が縮小の方法で変わる。`vips` を入れただけで同じ写真が別のものになり、全部を計算し直すことになる
- **縮小したものを保存する**（`/files/` と同じ） — 頼むのは AI が1枚ずつ見るときだけなので、作り直しても困らない。保存すると、使われなくなったキャッシュを消す仕組み（[ADR-0232](0232-remove-unused-caches-after-30-days.md)）に、プラグイン用の判定が要る
- **意味検索の上限を、配信の上限（256MiB。コードの定数）にする** — IDF のファイルは直接読めるが、添付は一時フォルダにコピーするので、写真の多い記録で一時フォルダがいっぱいになる

## Consequences

- 取り出し方が変わったので `PluginExtractorVersion` を上げた。**次に意味検索のデータを作るとき、全部のプラグインの本文を受け取り直す**。計算の結果は中身ごとに保存してあるので、計算が要るのは新しく入る写真だけ
- 縮小できずに意味検索から外れた写真は、後から外部ツールを入れても自動では調べ直さない（ZIP の中の画像と同じ）
- MCP で縮小を頼むたびに、プラグインから元の写真を全部受け取る

## Evidence

実測なし — 大きな写真が入ること、外部ツールが無くても写真を縮小できることは、下のテストで確かめた。受け取りと縮小にかかる時間は測っていない。

## Related tests

- `src/server/gkill/dao/reps/idf_media_frames_test.go` — 外部ツールが無いときの写真・動く WebP・動画
- `src/server/gkill/api/gkill_server_api/plugin_attachments_test.go` — 縮小した大きさ、縮小できないときの動き、一時ファイルが残らないこと
- `src/server/gkill/content_extractor/html_test.go` — 受け取れなかった理由ごとの動き、上限
- `src/server/gkill/main/common/generate_semantic_files_test.go` — 4MiB（コードの定数）を超える写真が縮小されてモデルに渡ること
- `src/server/gkill/mcp/plugin_attachments_test.go` — 引数、縮小できなかったときの案内
