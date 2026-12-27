# ADR-0639: OAuth トークンが持つ gkill のセッションが切れたら、HTTP の MCP は 401 invalid_token で認可のやり直しを求める

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-14 |
| Sources | [ADR-0601](0601-mcp-request-context-immutable.md) / [ADR-0617](0617-oauth-scope-is-one-value-per-server-kind.md) / [ADR-0631](0631-mcp-lives-in-gkill-server.md) / 利用者の報告（claude.ai の readwrite のコネクタから「繋がらない」と言われ、調べた） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/mcp/caller_session.go`（`WithCallerSessionWatch` / `markCallerSessionRejected`）/ `src/server/gkill/mcp/http_transport.go`（`rejectExpiredGkillSession`）/ `src/server/gkill/mcp/oauth_store.go`（`RevokeGkillSession`）/ `src/server/gkill/mcp/gkill_client.go`（`CallApi` / `FetchFile`） |

## Context

HTTP の MCP は、OAuth の認可（ログイン画面）で gkill にログインし、そのセッション ID をアクセストークンと更新トークンの中に保存する。
gkill のセッションはログインから30日で切れる（`handle_login.go`）。一方、更新トークンは使うたびに30日延び、延びるときも中のセッションは元のまま引き継がれる。
したがって、認可から30日を過ぎると、OAuth の上では「認証済み」のまま、すべてのツールが gkill から ERR000373（セッションの期限切れ）を受ける。

MCP は、呼び出し側（OAuth の利用者）のセッションが切れても、設定の資格情報でログインし直さない（`CallApi` の説明。入り直すと別アカウントのデータを読み書きしうる）。
これ自体は正しい。ただし、失敗をツールの結果（HTTP 200 の `isError`）で返していたので、クライアントは認証が切れたことを知る手段を持たなかった。
claude.ai は再ログインを求めず、利用者からは「繋がらない」としか見えなかった。`gkill_status` も `gkill_reachable:false` を返すだけだった。

## Decision

**HTTP の MCP は、呼び出し側のセッションを gkill が拒んだら、そのリクエストに 401 `invalid_token`（`WWW-Authenticate: Bearer error="invalid_token"`）を返し、同じ gkill のセッションを持つアクセストークンと更新トークンを全部破棄する。**
クライアントの更新は `invalid_grant` で断られるので、認可（ログイン画面）からやり直すことになる。

- **拒んだと判定する条件**: `CallApi` が呼び出し側のセッションで送り、応答に `AuthErrorCodes`（ERR000002 / ERR000013 / ERR000238 / ERR000373）が載ったとき。`FetchFile` が呼び出し側のセッションで HTTP 401 を受けたとき。クライアント自身がログインして得たセッション（stdio）は今までどおり1回だけ入り直し、フラグを付けない
- **フラグの渡し方**: 1リクエストに1つのオブジェクト（`CallerSessionWatch`）を Go の context に載せる。`RequestContext` は変更できない値として引数で渡す約束（ADR-0601）なので、あとから書き込む欄を足さない。オブジェクトが無い経路（stdio・テスト・ゴールデン）ではフラグを付けても何も起きない
- **範囲**: read / write / readwrite の3サーバの HTTP の受信処理（`HttpTransport.handlePost`）。バッチの一部だけが拒まれても全体を 401 にする（同じトークンの他の要求も同じセッションで、次の要求で必ず同じことが起きる）。`gkill_status` も例外にしない

## Rejected alternatives

- **呼び出し側のセッションが切れたら、設定の資格情報でログインし直す** — 12月の変更より前はこの動きだった。OAuth の利用者の要求が、設定の `GKILL_USER` のアカウントへすり替わる。エラーも警告も出ないので気づけない
- **更新トークンで延ばすときに、gkill のセッションの残りを確かめる（期限切れなら `invalid_grant`）** — 判定が先回りになり、ツールが1回失敗する前に再認可へ進める。ただし OAuth サーバから gkill への通信が増えるうえ、ツールの呼び出しで切れを見つけたときの扱いは別に要る（更新はアクセストークンが切れるまで起きない）。破棄で同じ結果になるので、検出する場所を1つにした
- **認可から30日で更新トークンの延長を打ち切る（gkill のセッション期間を OAuth 側にも書く）** — gkill のセッション期間のコピーを MCP に持つことになり、片方だけ変えると気づかないうちにずれる。管理者がセッションを消した場合（期限前の失効）にも対応できない
- **ツールの結果に「接続し直せ」と書くだけにする** — AI は読めても、クライアントの認可の画面は出ない。利用者が自分でコネクタを繋ぎ直すまで直らない

## Consequences

**gkill のセッションが切れると、claude.ai などは再ログインの画面を出す。** 利用者は gkill のログイン画面でもう一度入れば直る。30日ごとに1回起きる。

**401 を受けたあとの動きはクライアント次第。** 仕様どおりのクライアントは更新を試み、`invalid_grant` を受けて認可からやり直す。401 を「エラー」と表示するだけのクライアントでも、コネクタを繋ぎ直せば直る（以前はそもそも何が起きたか分からなかった）。

**トークンの破棄はプロセスのメモリと状態ファイル（`mcp_oauth_<kind>_state.json`）の両方に及ぶ。** 同じセッションで発行した別のトークン（複数のクライアントが同じログインで認可した場合など）もまとめて消える。

**`/files/{token}` の公開ファイル配信には影響しない。** Bearer を使わない経路で、リンクの期限（デフォルト1時間）がある。セッションが切れていれば gkill の 401 がそのまま失敗になる。

**気づきにくい不具合**: 新しい経路で gkill を呼ぶときに `CallApi` / `FetchFile` を通さず自前で HTTP を呼び出すと、フラグが付かず、切れたセッションのトークンが 200 の失敗を返し続ける状態に戻る。gkill への要求は必ず `GkillClient` を通すこと。

## Evidence

本番の HTTP の readwrite で、`gkill_status` が `gkill_reachable:false`・ERR000373 を返し、同じ時点の read は通っていた。両方の更新トークンが延び続けている一方、readwrite は認可から gkill のセッション期間を過ぎていた（観測の日付は書かない）。
修正は、テスト用の gkill（`sess-expired` だけを ERR000373 で断る）に実ポートの HTTP トランスポートをつないで、3サーバとも 401 になり、更新が `invalid_grant` で断られ、別のセッションのトークンが残ることを確かめた。

## Related tests

- `src/server/gkill/mcp/caller_session_test.go` — 3サーバの HTTP の受信処理が、期限切れのセッションのトークンに 401 invalid_token を返すこと、同じセッションのアクセストークンと更新トークンが消えて更新が `invalid_grant` になること、別のセッションのトークンは残ること、読み取りツールでも同じになること、`CallApi` / `FetchFile` が呼び出し側のセッションのときだけフラグを付けること、オブジェクトが無ければ何も起きないこと、`RevokeGkillSession` が指定のセッションだけを消すこと
- `src/server/gkill/api/gkill_server_api/handle_file_serve_test.go` — 実際の `/files/` が、無効・期限切れのセッションに 401 を返し、`FetchFile` がそれをセッション切れとして扱うこと（以前は 403 を返していて、ファイルの取得だけでは認可のやり直しにつながらなかった）
- `src/server/gkill/mcp/http_transport_test.go` — Bearer の無いリクエストが今までどおり 401（`resource_metadata` だけを返す）であること
