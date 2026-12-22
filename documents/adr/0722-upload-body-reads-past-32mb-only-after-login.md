# ADR-0722: アップロードの本文は、32MB を超える分をログインを確かめてから読む

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | ユーザーレビュー（ログイン前でも最大 1GB の本文を読む指摘） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/auth_middleware.go`（`wrapUploadCapped` / `readUploadBody` / `uploadSessionHeader`）/ `src/server/gkill/mcp/gkill_client.go`（`uploadPaths`） |

## Context

アップロードの3経路（`/api/upload_files`・`/api/upload_gpslog_files`・`/api/upload_skill`）は認証ミドルウェアを通らず、
ハンドラが本文の `session_id` でログインを確かめる。本文は base64 のファイルを含むので上限を 1GB にしてあり、
ハンドラへ渡す前に全部をメモリへ読んでいた。つまり、ログインしていない人でも、1回の要求でサーバに 1GB を確保させられた。
認証の付いたほかの経路は、確かめる前に読むのを 32MB（`maxAuthBodyBytes`）までにしている。

## Decision

**32MB までは今までどおり読んでハンドラへ渡す。続きがあるときは、ログインを確かめてから 1GB まで読む。** 確かめられなければ続きを読まずに
ログインのエラー（`ERR000013`）で返す。

- セッション ID は、ヘッダ `X-Gkill-Session-ID` か、読んだ 32MB の JSON の**最上位の** `session_id` から取る。
- 画面（`gkill-api.ts`）は `GkillAPIRequest` のコンストラクタが `session_id` を最初に作るので、本文の先頭に並ぶ。送り方は変えない。
- MCP（`GkillClient.CallApi`）は `session_id` を本文の末尾に足すので、アップロードの経路にだけヘッダを付ける。
- ハンドラは今までどおり本文の `session_id` でもう一度確かめる。ヘッダと本文のセッションが違っても、本文のセッションで決まる。

## Rejected alternatives

- **アップロードを認証ミドルウェアの経路へ移す**: ミドルウェアは本文全体を読んでから `session_id` を取り出すので、上限を 1GB にすると同じことになる。
- **全部の送り手にヘッダを必須にする**: Service Worker のキャッシュに残った古い画面からの 32MB 以下のアップロードまで断ることになる。32MB 以下は今までどおり受ける。
- **本文から `"session_id":"` を文字列で探す**: ファイル名などに同じ文字列があると、他人のセッション ID を書いた本文で確かめを通せる。JSON の最上位のキーだけを見る。

## Consequences

- ログインしていない人が確保させられるメモリは、1回の要求あたり 32MB までになる。
- 32MB を超えるアップロードを新しく作る送り手は、`session_id` を本文の先頭に置くか、ヘッダを付ける必要がある。

## Evidence

- 変更前は `wrapNoAuthCapped(rt.Handler, maxUploadBodyBytes, ...)` で、ログインの確認より前に `io.ReadAll` していた。

## Related tests

- `src/server/gkill/api/gkill_server_api/auth_middleware_upload_test.go` — 小さい本文はそのまま渡る、大きい本文はログインできないと断る（セッションが無い・知らない・先頭に無い）、ヘッダか先頭のセッションなら読む、全体の上限は 413、最上位のキーだけを見る
- `src/server/gkill/mcp/upload_session_header_test.go` — MCP はアップロードの経路にだけセッションのヘッダを付ける
- `src/client/__tests__/unit/api/upload-request-session-first.test.ts` — 画面の要求では `session_id` がファイルの中身より前に並ぶ
