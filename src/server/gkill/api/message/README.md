# message - エラーコード・メッセージコード

## 概要

gkill API のエラーコードとメッセージコードの定数定義、およびレスポンス用構造体を提供する。
全 API レスポンスは `GkillMessages`（`messages`）と `GkillErrors`（`errors`）を含み、クライアント側でエラー判定・表示に使用される。
**成功時も `messages` / `errors` は `null` ではなく `[]`**（[ADR-0710](../../../../../documents/adr/0710-error-kind-and-reason-on-the-wire.md)）。

## ファイル一覧（14ファイル）

| ファイル | 説明 |
|---------|------|
| `gkill_error.go` | `GkillError` 構造体 — `ErrorCode` + `ErrorMessage` + `Cause`（JSON には出ない Go の error）。`GkillErrors`（nil を `[]` で出す名前付きスライス）、`EnsureNotEmpty`（失敗したのにエラーが無いときに1件足す）、`ErrorMessage` を伏せて `error_kind` / `reason` を付ける `MarshalJSON` もここ |
| `gkill_error_test.go` | `EnsureNotEmpty`、`MarshalJSON` の伏せ処理、ワイヤの形（`[]` / `error_kind` / `reason` / `Cause` が漏れない）のテスト |
| `error_kind.go` | `KindOf(code)` — エラーコード → `error_kind`（誰の問題か）。デフォルトは HTTP ステータスから、`errorCodeKindOverride` で 500 のうち設定不備を `config` に |
| `error_kind_test.go` | 全コードに kind が決まること、上書き表の実在、個別に指定した割り当て、kind ごとの件数 |
| `error_reason.go` | `ReasonOf(err)` — Go の error → `reason`（何が起きたか）。`Reasoner` インタフェース / `ReasonError`、SQLite 結果コード・context・OS・net の分類、`errorCodeReason`（Cause 無しでコードから決まる理由） |
| `error_reason_test.go` | 分類の表駆動テスト（modernc.org/sqlite が実際に返すエラーで CANTOPEN / NOTADB / READONLY / BUSY を起こす）、コードからのデフォルト、値の一覧 |
| `redact.go` | `RedactEnvironmentSpecific` — レスポンスへ載る自由文からホームのユーザー名・メールアドレスを伏せる（[ADR-0707](../../../../../documents/adr/0707-redact-environment-specific-strings.md)） |
| `redact_test.go` | 伏せ方の表駆動テスト（形は残す・二重適用しない・`@example.` は残す） |
| `gkill_message.go` | `GkillMessage` 構造体 — `MessageCode` + `Message` + `Level`（`info` デフォルト / `warning`）。`GkillMessages`（nil を `[]` で出す） |
| `error_codes.go` | エラーコード定数（443 定数: `ERR000001` 〜 `ERR000484`、欠番 41。うち 37 は存在しないエンドポイント（`get_gkill_info` / `get_kftl_template` / `update_*_struct` 等）のコードを削除した跡。ADR-0709） |
| `message_codes.go` | メッセージコード定数（99 定数: `MSG000001` 〜 `MSG000106`、欠番 7） |
| `http_status.go` | エラーコード → HTTP ステータス対応表（`errorCodeHTTPStatus`、`HTTPStatusOf` / `HTTPStatusForErrors`） |
| `http_status_test.go` | 全エラーコードが対応表に載っていることを `error_codes.go` のソーススキャンで確かめるテスト |
| `message_test.go` | コード形式・空文字チェックのテスト |

## レスポンス構造体

```go
type GkillError struct {
    ErrorCode    string `json:"error_code"`
    ErrorMessage string `json:"error_message"`
    Cause        error  `json:"-"` // if err != nil の中で組み立てるときは必ず Cause: err
}
// ワイヤ: {"error_code":"ERR000023","error_message":"メモ追加に失敗しました","error_kind":"server","reason":"db_busy"}
// error_kind は必ず載る（KindOf）。reason は Cause から分類できたとき、またはコードから決まるときだけ（reasonForError）。

type GkillMessage struct {
    MessageCode string `json:"message_code"`
    Message     string `json:"message"`
    Level       string `json:"level"` // "info"（空なら MarshalJSON が補う）/ "warning"
}
```

### error_kind（誰の問題か）— 9 種

| kind | 由来 | 受け取る側のデフォルトのヒント |
|---|---|---|
| `input` | 400 | 入力・送信内容を確認。画面から操作していて出るなら再読込して最新版で |
| `auth` | 401 | （Web の `check_auth` がログイン画面へ飛ばす） |
| `permission` | 403 | 権限が無い（管理者アカウント） |
| `not_found` | 404 | 別の端末で削除・更新された可能性。一覧を再読込 |
| `conflict` | 409 | 同じ記録が既にある（二重送信）。一覧を再読込 |
| `too_large` | 413 | 送信データを小さく |
| `rate_limit` | 429 | しばらく待つ |
| `config` | 500 のうち `errorCodeKindOverride`（TLS ファイル無し・書き込み rep 未設定） | 設定画面で直す |
| `server` | 500（デフォルト）・未分類のコード | 再試行 → `gkill_error.log` |

### reason（何が起きたか）— 14 種

`ReasonOf` は `errors.Is` / `errors.As` だけで判定する（文字列は見ない）。順序は Reasoner → context → SQLite 結果コード → OS → net。

| reason | 判定 |
|---|---|
| `write_rep_missing` | `reps.CommitTxWriteRepMissingError` / コード `WriteRepMissingError` |
| `storage_unavailable` | `SQLITE_CANTOPEN` / `fs.ErrNotExist` |
| `storage_corrupted` | `SQLITE_CORRUPT` / `SQLITE_NOTADB` |
| `storage_readonly` | `SQLITE_READONLY` / `fs.ErrPermission` |
| `storage_full` | `SQLITE_FULL` / `syscall.ENOSPC` |
| `storage_io_error` | `SQLITE_IOERR` |
| `db_busy` | `SQLITE_BUSY` / `SQLITE_LOCKED` |
| `timeout` | `context.DeadlineExceeded` / `net.Error.Timeout()` |
| `canceled` | `context.Canceled`（Web は表示しない。ログも Debug） |
| `plugin_busy` | `reps.ErrPluginBusy` |
| `plugin_error` | `reps.ErrPluginReturnedErrors` |
| `external_fetch_failed` | `*url.Error` / `net.Error` |
| `local_only_access` | コード `LocalOnlyAccessDeniedError` |
| `tls_files_missing` | コード `NotFoundTLSCertFileError` / `NotFoundTLSKeyFileError` |

値の一覧は `reasonTokens` / `errorKinds` の1つのスライスにまとめてあり、Web 側の表（`src/client/classes/api/message/error-hints.ts`）と `error-hints.test.ts` が一致を確かめる。

## エラーコード体系（443 コード）

| コード範囲 | カテゴリ |
|-----------|---------|
| `ERR000001` 〜 `ERR000017` | アカウント・認証（ログイン、ログアウト、パスワードリセット、セッション） |
| `ERR000018` | リポジトリを読み込めない |
| `ERR000019` 〜 `ERR000097` | 記録・タグ・テキストの追加と更新（リクエスト / レスポンス不正、無い、既にある） |
| `ERR000098` 〜 `ERR000139` | 記録・タグ・テキスト・名前の一覧の取得 |
| `ERR000140` 〜 `ERR000157` | 設定の取得、ファイルと GPS ログのアップロード |
| `ERR000178` 〜 `ERR000191` | アカウントの管理、利用者のリポジトリの更新、GPS ログの取得 |
| `ERR000194` 〜 `ERR000215` | 共有リスト |
| `ERR000216` 〜 `ERR000222` | TLS ファイルの生成、端末名の取得 |
| `ERR000223` 〜 `ERR000254` | ファイルの記録（IDFKyou）、設定の更新、リポジトリの一覧、無効なアカウント |
| `ERR000255` 〜 `ERR000266` | 共有の更新と共有ページの検索、実行中の打刻 |
| `ERR000267` 〜 `ERR000290` | Web Push の登録、通知の記録 |
| `ERR000291` 〜 `ERR000299` | フォルダ・ファイルを OS で開く、リポジトリの再読み込み |
| `ERR000300` 〜 `ERR000304` | Dnote |
| `ERR000305` 〜 `ERR000317` | KC（数値記録）、更新されたデータの取得 |
| `ERR000318` 〜 `ERR000345` | トランザクション（commit_tx / discard_tx） |
| `ERR000346` 〜 `ERR000376` | TLS ファイルが無い、メモ帳（KFTL）の送信、MCP 向けの取得、キャッシュ更新、更新系の書き込み失敗、セッション切れ、レートリミット、ZIP ブラウズ |
| `ERR000377` 〜 `ERR000386` | プラグイン、相対パスでのファイルの取得 |
| `ERR000390` 〜 `ERR000407` | MiReKyou、ReKyou / MiReKyou の対象ID逆引き |
| `ERR000408` 〜 `ERR000409` | アカウント運用の防護（リセットトークンの期限切れ、自分自身の無効化の拒否） |
| `ERR000410` | 検索そのものの失敗（repのSQLエラーなど、個別のGkillErrorが付かない失敗に使う） |
| `ERR000411`, `ERR000412` | MCP向けrep一覧（get_rep_infos_mcp）のリクエスト/レスポンス不正 |
| `ERR000413` 〜 `ERR000415` | 操作対象アカウント不在（404）、ローカル限定アクセス拒否（403）、panic回収（500） |
| `ERR000416` | メモ帳（KFTL）のテキスト自体が正しくない（400）。行ごとに1件ずつ返す。サーバ側の失敗は `ERR000351`（500）のまま |
| `ERR000417` 〜 `ERR000418` | 認証系ミドルウェアの先読み `readAuthBody` の失敗（ボディ上限超過は 413、読み取り失敗は 500） |
| `ERR000419` 〜 `ERR000421` | commit_tx の ROLLBACK（何も書かれていない）、`parse_kftl_text` のリクエスト不正 / サーバ側失敗 |
| `ERR000422` | 書き込み先 rep 未設定（500 だが kind `config` / reason `write_rep_missing`） |
| `ERR000423` | メモ帳（KFTL）の再送キー `idempotency_key` を別の本文で使い回した（409）。同じ本文なら元の `created[]` を `replayed:true` で返す |
| `ERR000424` 〜 `ERR000444` | スキル（`$GKILL_HOME/skills/<user_id>/<name>/`。ADR-0634）の API。リクエスト不正（400）・スキルやファイルが無い（404）・名前 / パス / SKILL.md / zip の不正（400）・既にある / revision の食い違い（409）・SKILL.md 単独の削除（400）・操作ごとのサーバ側失敗（500） |
| `ERR000445` 〜 `ERR000451` | 記録の連鎖削除（`/api/delete_kyou_cascade`・`/api/get_delete_kyou_cascade_targets`。ADR-0636）。リクエスト不正（400）・応答の JSON 化の失敗（500）・処理の失敗（500）・記録が無い（404）・もう削除済み（409）・削除できない種類（400）・参照のたどりすぎ（500） |
| `ERR000452` 〜 `ERR000456` | 画面の HTML 出力（rykv / mi、`/api/export_kyou_html`）。リクエスト不正（400）・選べない組み合わせ（400）・応答の JSON 化の失敗（500）・出力用のひな形が embed に無い（500）・組み立ての失敗（500） |
| `ERR000457` 〜 `ERR000459` | 「同じ PC ならパスワード不要」のフラグの付け外し（`/api/update_account_passwordless_local_login`。ADR-0715）。リクエスト不正（400）・応答の JSON 化の失敗（500）・account.db へ書けない（500） |
| `ERR000460` 〜 `ERR000462` | 同じ PC の自動ログイン（`/api/local_auto_login`。ADR-0715）。リクエスト不正（400）・応答の JSON 化の失敗（500）・アカウント一覧を読めない（500）。対象がいない・同じ PC でないときはエラーにせず、セッション無しで成功を返す |
| `ERR000463` | ブックマークの URL のスキームが http / https 以外（`javascript:` など。400。追加・更新・メモ帳・ブックマークレットで止める。ADR-0716） |
| `ERR000464` 〜 `ERR000465` | Web Push の送り先が https の公開されたホストでない（400）・1人の送り先が上限 20 に達している（409。同じ送り先の登録し直しは置き換えるので出ない。ADR-0716） |
| `ERR000466` 〜 `ERR000473` | 意味検索用のデータ（ADR-0118）。未作成の文の問い合わせ・ベクトルの登録の、リクエスト不正（466・469。400）・応答の JSON 化の失敗（467・470。500）・処理の失敗（468・471。500）、モデルのバージョンが違う・モデルが無い（472。409）、意味検索の条件を共有しようとした（473。400） |
| `ERR000474` | 並び順・意味検索の絞り方（`sort_type` / `semantic_min_score` / `semantic_top_k` / `semantic_max_per_text`）の値が範囲外（400。ADR-0120・0121） |
| `ERR000475` | 違う条件・違う並び順で作った cursor を渡した（400。ADR-0121） |
| `ERR000476` | 意味検索を使わない設定のサーバに、意味検索用のデータを作る API を呼んだ（409。ADR-0122） |
| `ERR000477` 〜 `ERR000479` | ファイルの中・意味検索の状態・関わりのある記録の API のリクエスト不正（477。400）・応答の JSON 化の失敗（478。500）・処理の失敗（479。500）（ADR-0125・0127） |
| `ERR000480` | 周辺を調べる記録が見つからない（404。ADR-0127） |
| `ERR000481` | 「フォルダを開く」「ファイルを開く」のコマンドを起動できない（500） |
| `ERR000482` | Web Push の登録に付いてきた公開鍵が、サーバの今の公開鍵と違う（409。作り直す前の購読は送信に使われないので登録しない） |
| `ERR000483` 〜 `ERR000484` | 画面から意味検索用のデータを作り始められない（409）。自分の分を作成中（483）・ほかの利用者の分を画面から作成中（484）（ADR-0137） |

`ERR9000xx` 台はフロントエンドだけで番号を振るコードで、Go 側の `error_codes.go` には存在しない（定義元は `src/client/classes/api/message/gkill_error.ts`、現在108定数）。番号が衝突しないよう範囲を分けてあるので、Go 側でこの範囲を使ってはならない。

## メッセージコード体系（99 コード）

| コード範囲 | カテゴリ |
|-----------|---------|
| `MSG000001` 〜 `MSG000004` | 認証（ログイン、ログアウト、パスワードリセット） |
| `MSG000005` 〜 `MSG000024` | CRUD 成功（Add, Update 系） |
| `MSG000025` 〜 `MSG000040` | Get 操作成功 |
| `MSG000041` 〜 `MSG000074` | 設定・アップロード・KC・トランザクション |
| `MSG000075` 〜 `MSG000090` | KFTL、MCP、キャッシュ、通知、ZIP ブラウズ、ReKyou/MiReKyou の対象ID逆引き、プラグイン検索失敗の警告、MCP向けrep一覧、rep読み込み失敗の警告 |
| `MSG000091` 〜 `MSG000093` | スキルのアップロード（置き換え）・ファイルの書き込み・削除の成功（ADR-0634） |
| `MSG000094` | 記録の連鎖削除の成功（ADR-0636） |
| `MSG000095` | 画面を HTML へ出力できた（rykv / mi） |
| `MSG000096` | HTML へ出力できたが一部を含められなかった（合計サイズの上限を超えるメディア・読めなかったファイル・プラグインの本文）。Level は warning で、成功の通知と並べて messages へ載る |
| `MSG000097` | 「同じ PC ならパスワード不要」のフラグを付け外しした（ADR-0715） |
| `MSG000098` 〜 `MSG000099` | 意味検索用のデータの、未作成の文の取得・ベクトルの登録の成功（CLI だけが使う） |
| `MSG000100` | 意味検索のモデルが無い・読めないので探せなかった。Level は warning（ADR-0118） |
| `MSG000101` | 意味検索を使わない設定なので探さなかった。Level は warning（ADR-0122） |
| `MSG000102` | ファイルの中・意味検索の状態・関わりのある記録の API の成功（ADR-0125・0127） |
| `MSG000103` | 似た記録を探す起点の記録が見つからない（無い・消した・ほかの利用者の記録・ID が空。どれかは伝えない）。0 件。Level は warning（ADR-0126） |
| `MSG000104` | 起点の記録の、意味検索用のデータがまだ無い。0 件。Level は warning（ADR-0126） |
| `MSG000105` | 起点の記録に、比べられる文も画像も無い（気分値など）。0 件。Level は warning（ADR-0126） |
| `MSG000106` | ブックマークは保存したが、ページを取得できず、題名や説明を入れられなかった。Level は warning |

`MSG000088`（プラグイン検索失敗）と `MSG000090`（rep 読み込み失敗）、上の表に「Level は warning」と書いたもの（`MSG000096`・`MSG000100`・`MSG000101`・`MSG000103` 〜 `MSG000106`）は `Level: warning` で返す。成功はしたが対処が要る通知で、Web は閉じるまで残す（info は 2.5 秒で消える）。

## HTTP ステータスコードとの関係

**エラーコードごとの対応表が `http_status.go` にある**（`errorCodeHTTPStatus`）。
`HTTPStatusOf(errorCode)` で引ける。`errors` が空なら 200。

| HTTP ステータス | 割り当てているエラーコード | 件数 |
|----------------|--------------------------|------|
| 200 | （`errors` が空のとき） | — |
| 400 | `Invalid*RequestDataError` ほか入力値のバリデーション失敗 | 121 |
| 401 | `AccountSessionNotFoundError` / `AccountSessionExpiredError` / `AccountInvalidPasswordError` / `AccountNotFoundError` | 4 |
| 403 | `AccountNotHasAdminError` / `AccountDisabledError` / `LocalOnlyAccessDeniedError` ほか | 6 |
| 404 | `NotFound*` / `TargetAccountNotFoundError` ほか | 22 |
| 409 | `AlreadyExist*` / `AccountPasswordResetTokenIsNotNilError` / `SubmitKFTLTextIdempotencyKeyConflictError` ほか | 26 |
| 413 | `RequestBodyTooLargeError`（認証前ボディの上限超過。`writeGkillErrorResponse` 経由で JSON 本文つきで返る） | 1 |
| 429 | `LoginRateLimitError` | 1 |
| 500 | `Get*` / `Add*` / `Update*` / `Delete*` / `CommitTx*` / `Invalid*ResponseDataError` / `WriteRepMissingError` ほか | 262 |

**エラーコードを足したら表にも1行足すこと。** `http_status_test.go` が
`error_codes.go` をソーススキャンして未分類のコードがあれば失敗する（kind は `KindOf` がステータスから導くので、
`config` にしたいときだけ `errorCodeKindOverride` へ足す）。
名前の規則からは導けない（`Invalid*` が 400 と 500 に、`NotFound*` が 401 と 404 に分かれる）ので、
推論に置き換えないこと。経緯と却下案は
[ADR-0706](../../../../../documents/adr/0706-http-status-from-error-code.md)。

## 関連ドキュメント

- [gkill_server_api/README.md](../gkill_server_api/README.md) — ハンドラ層（エラー・メッセージを生成）
- [usecase/README.md](../../usecase/README.md) — ユースケース層（GkillError を返却）
- [documents/reverse/error-handling-and-security.md](../../../../../documents/reverse/error-handling-and-security.md) — エラーハンドリング設計
