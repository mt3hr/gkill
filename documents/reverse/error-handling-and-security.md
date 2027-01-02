# エラーハンドリング・セキュリティ設計

## 1. エラーハンドリング方針

### 1.1 レスポンス構造

全APIレスポンスは共通の `messages` と `errors` 配列を持つ。

```go
// src/server/gkill/api/message/gkill_error.go
type GkillError struct {
    ErrorCode    string `json:"error_code"`
    ErrorMessage string `json:"error_message"`
    Cause        error  `json:"-"` // if err != nil の中で組み立てるときは必ず Cause: err（reason とログの源）
}
// ワイヤ（MarshalJSON が付ける）:
// {"error_code":"ERR000023","error_message":"メモ追加に失敗しました","error_kind":"server","reason":"db_busy"}

// src/server/gkill/api/message/gkill_message.go
type GkillMessage struct {
    MessageCode string `json:"message_code"`
    Message     string `json:"message"`
    Level       string `json:"level"` // "info"（デフォルト）/ "warning"（成功したが対処が要る）
}
```

**判定ルール:**
- `errors` が空配列（古い応答では `null`）→ 正常（HTTP 200）
- `errors` に要素あり → 失敗。**HTTP ステータスも `error_code` から決まった値になる**
  （400/401/403/404/409/413/429/500）
- 詳細は下の「1.3 HTTPステータスコードの使い分け」

> **成功時の `errors` / `messages` は `[]` で返る**（[ADR-0710](../adr/0710-error-kind-and-reason-on-the-wire.md)）。レスポンス構造体の型は `message.GkillErrors` / `message.GkillMessages`（名前付きスライス）で、`MarshalJSON` が nil を `[]` にする。クライアントの `res.errors ?? []` / `if (res.errors && res.errors.length !== 0)` のガード（約180箇所）は**残してある** —— SW キャッシュに残った古い応答や古いサーバとの組み合わせでは今も `null` が来うる。

#### `error_kind`（誰の問題か）と `reason`（何が起きたか）

利用者向け文言（`error_message`）は操作単位（「メモ追加に失敗しました」）で、何をすれば直るかは書いていない。代わりに **機械語のトークン**を2つ付け、ヒント文は消費者側（Web: `src/client/classes/api/message/error-hints.ts` + i18n の `ERROR_HINT_*`、MCP: そのままモデルへ）が引く。

- `error_kind`（必ず載る。9種）: `input`(400) / `auth`(401) / `permission`(403) / `not_found`(404) / `conflict`(409) / `too_large`(413) / `rate_limit`(429) / `config`(500 のうち設定で直せる不備: TLS ファイル無し・書き込み rep 未設定) / `server`(500)。定義元は `error_kind.go` の `KindOf`（デフォルトは HTTP ステータス、`errorCodeKindOverride` で上書き）
- `reason`（分類できたときだけ。14種）: `write_rep_missing` / `storage_unavailable` / `storage_corrupted` / `storage_readonly` / `storage_full` / `storage_io_error` / `db_busy` / `timeout` / `canceled` / `plugin_busy` / `plugin_error` / `external_fetch_failed` / `local_only_access` / `tls_files_missing`。定義元は `error_reason.go` の `ReasonOf` —— `GkillError.Cause` を `errors.Is` / `errors.As` で分類する（`message.Reasoner` を実装した dao の判定用のエラー → `context` → `*sqlite.Error` の結果コード → `fs.ErrNotExist` 等 → `net`）。**文字列での一致判定はしない。** Cause から決まらないときは `errorCodeReason`（コード → reason）を代わりに使う

`if err != nil` の中で `GkillError` を組み立てる箇所には `Cause: err` が付いており、`gkill_error_cause_scan_test.go` が付け忘れを検出する。`writeErrorStatus` が出す `request failed` の1行にも `reasons` / `causes` が載る（呼び出し側の中断 `canceled` だけの 5xx は Debug）。

### 1.2 エラーコード体系

エラーコードは `ERR??????`（6桁数字）形式で、`src/server/gkill/api/message/error_codes.go` に定数として定義されている。合計 **443件** のエラーコードが存在する（ERR000001〜ERR000484、欠番41。うち37は存在しないエンドポイントのコードを削除したもの — [ADR-0709](../adr/0709-api-route-table-single-source.md)）。クライアントだけで発生するエラーには別系統の `ERR9xxxxx` を割り当てている（3.6 参照）。

```bash
# 数え直すとき
grep -oE 'ERR[0-9]{6}' src/server/gkill/api/message/error_codes.go | sort -u | wc -l
```

#### 認証系（ERR000001〜ERR000017）

| コード | 名前 | 説明 |
|---|---|---|
| `ERR000001` | AccountInvalidLoginRequestDataError | ログインリクエストのJSONパースエラー |
| `ERR000002` | AccountNotFoundError | アカウントが存在しない |
| `ERR000003` | AccountIsNotEnableError | アカウントが無効化されている |
| `ERR000004` | AccountPasswordResetTokenIsNotNilError | パスワードリセット処理中 |
| `ERR000005` | AccountInvalidPasswordError | パスワード不一致 |
| `ERR000006` | AccountLoginInternalServerError | ログイン内部エラー |
| `ERR000007` | AccountInvalidLoginResponseDataError | レスポンスエンコードエラー |
| `ERR000008` | AccountInvalidLogoutRequestDataError | ログアウトリクエストパースエラー |
| `ERR000009` | AccountInvalidLogoutResponseDataError | ログアウトレスポンスエンコードエラー |
| `ERR000010` | AccountLogoutInternalServerError | ログアウト内部エラー |
| `ERR000013` | AccountSessionNotFoundError | セッションIDが無効 |
| `ERR000014` | AccountNotHasAdminError | 管理者権限なし |

#### その他の主要エラーコード

| コード | 名前 | 説明 |
|---|---|---|
| `ERR000220` | GetDeviceError | デバイス情報取得失敗 |
| `ERR000238` | AccountDisabledError | アカウント無効（セッション検証時） |
| `ERR000271` | GenerateVAPIDKeysError | VAPID鍵生成失敗 |
| `ERR000348` | GetAccountSessionsError | セッション取得失敗 |
| `ERR000350` | InvalidSubmitKFTLTextRequestDataError | KFTLテキスト送信リクエストパースエラー |
| `ERR000351` | SubmitKFTLTextError | KFTLテキスト処理エラー |
| `ERR000375` | InvalidBrowseZipContentsRequestDataError | ZIP内容閲覧リクエストパースエラー |
| `ERR000376` | BrowseZipContentsError | ZIP内容閲覧処理エラー（展開失敗、パストラバーサル検出等） |
| `ERR000377`〜`ERR000384` | Invalid〜/GetPluginListError, GetPluginContentHTMLError, GetPluginConfigHTMLError, PostPluginConfigError | プラグイン系エンドポイント（一覧取得・コンテンツHTML・設定HTML・設定保存）のパース/処理エラー |
| `ERR000385`〜`ERR000386` | InvalidGetIDFKyouByRelativePathRequestDataError / GetIDFKyouByRelativePathError | Markdown相対リンク解決（IDFKyou相対パス解決）のパース/処理エラー |
| `ERR000390`〜`ERR000401` | InvalidAddMiReKyouRequestDataError 〜 CommitTxGetMiReKyouError | MiReKyou（既存記録のタスク化）系の追加・取得・更新・トランザクションのパース/処理エラー（12件） |
| `ERR000402`〜`ERR000407` | InvalidGetReKyousByTargetIDRequestDataError 〜 GetMiReKyousByTargetIDError | 逆引き取得（`get_rekyous_by_target_id` / `get_mirekyous_by_target_id`）のパース/処理エラー（6件）。クライアントの連鎖削除が参照元を探すのに使う |
| `ERR000408` | ExpiredPasswordResetTokenError | パスワードリセットトークンが一致したが期限切れ（72時間）。汎用の失敗と区別して「再発行してもらえばよい」と伝えるためのコード |
| `ERR000409` | CannotDisableOwnAccountError | ログイン中のアカウント自身を無効化しようとした。管理者が自分を締め出す事故を防ぐ |
| `ERR000410` | FindKyousError | Kyou検索が失敗したのに GkillError が1つも積まれていないとき（repのSQLエラー等）に `message.EnsureNotEmpty` で詰める汎用コード。そのまま返すと `errors: null` + 0件で「成功・該当0件」と区別が付かなくなる |
| `ERR000411`〜`ERR000412` | InvalidGetRepInfosMCPRequestDataError / InvalidGetRepInfosMCPResponseDataError | MCP向けrep構造化一覧（`get_rep_infos_mcp`）のパース/エンコードエラー |
| `ERR000413` | TargetAccountNotFoundError | 操作対象のアカウントが存在しない（404）。「自分のセッションに紐づくアカウントが消えている」を表す ERR000002 と分けてあり、管理者操作の対象不在でログイン画面へ飛ばされないようにする |
| `ERR000414` | LocalOnlyAccessDeniedError | ローカル限定サーバ（`IsLocalOnlyAccess`）へローカル以外から来たリクエストの拒否（`filterLocalOnly`、403） |
| `ERR000415` | InternalServerPanicError | `recoverMiddleware` が panic を回収したときの内部エラー（500）。リクエストを読み直せないため、これだけは i18n を通さず固定文言で返す |
| `ERR000416` | SubmitKFTLTextInvalidInputError | KFTLテキスト自体の書き間違い（気分値が範囲外、終了する打刻が無い等。行ごとに1件）。サーバ側失敗の ERR000351 が 500 なのに対し、こちらは利用者の誤りなので 400 |
| `ERR000417` | RequestBodyTooLargeError | 認証系ミドルウェアの先読み（`readAuthBody`）でリクエストボディが上限 32MB を超過（413）。アップロード3本（`/api/upload_files` / `/api/upload_gpslog_files` / `/api/upload_skill`）は 1GB 枠（`maxUploadBodyBytes`）で、32MB を超える分はログインを確かめてから読む（`readUploadBody`。ADR-0722）。超過時のコードは同じ |
| `ERR000418` | ReadRequestBodyError | 認証系ミドルウェアの先読みでのリクエストボディ読み取り失敗（上限超過以外、500） |
| `ERR000419` | CommitTxRolledBackError | `/api/commit_tx` の確定（temp rep → 実 rep の1つの SQLite トランザクション）が失敗して ROLLBACK した（500）。**実 rep には何も書かれておらず**、temp rep の行は残るので再 commit / discard できる（[ADR-0219](../adr/0219-commit-tx-is-one-sqlite-transaction.md)） |
| `ERR000420`〜`ERR000421` | InvalidParseKFTLTextRequestDataError / ParseKFTLTextError | `/api/parse_kftl_text` のリクエスト JSON が読めない（400）/ 解析がサーバ側の理由で失敗した（500）。利用者の書き間違いはエラーではなく応答の `invalid_lines` に載る |
| `ERR000422` | WriteRepMissingError | その種別の書き込み先 rep が未設定のまま追加・更新した。500 だが `error_kind` は `config`、`reason` は `write_rep_missing`（設定→保存先で直せる） |
| `ERR000423` | SubmitKFTLTextIdempotencyKeyConflictError | `/api/submit_kftl_text` の再送キー（`idempotency_key`）を別の本文で使い回した（409）。同じキー・同じ本文なら元の `created[]` を `replayed:true` で返し、本文のハッシュ値が違えば何も書かずにこのコードで返す |
| `ERR000424`〜`ERR000429` | InvalidGetSkillListRequestDataError 〜 InvalidDeleteSkillRequestDataError | スキル API 6本（`get_skill_list` / `get_skill` / `download_skill` / `upload_skill` / `write_skill_file` / `delete_skill`）のリクエスト JSON が読めない（400）。`upload_skill` は `zip_base64` がデコードできない場合もこれ |
| `ERR000430`〜`ERR000431` | SkillNotFoundError / SkillFileNotFoundError | 指定の名前のスキルが無い / スキルの中に指定のファイルが無い（404）。保存層は `fs.ErrNotExist` を包まず判定用のエラー（`skills.ErrSkillNotFound` / `skills.ErrFileNotFound`）で返す —— 包むと `reason` が `storage_unavailable` になり、404 に誤った理由が付く |
| `ERR000432`〜`ERR000435` | InvalidSkillNameError / InvalidSkillFilePathError / InvalidSkillManifestError / InvalidSkillZipError | スキル名が規則（英小文字・数字・ハイフン、1〜64文字）に合わない / スキル内のパスが規則に合わない・既存のファイルと大文字小文字だけ違う / `SKILL.md` の frontmatter（`name`・`description`）が読めない・不正 / アップロードされたものがスキルとして取り込めない（zip でもテキストでもない、`SKILL.md` が無い・候補が2つ以上ある、`..`・絶対パス・シンボリックリンクがある等）。いずれも 400 で、文言に保存層の補足（どのパスが悪いか）を括弧で添える |
| `ERR000436`〜`ERR000437` | SkillFileAlreadyExistsError / SkillRevisionConflictError | `revision` を渡さず（新規作成のつもりで）既にあるファイルへ書いた / 渡した `revision` が今の中身と食い違う（読んだ後に他で書き換えられた）。どちらも 409（楽観ロック）。後者は文言に今の revision と「読み直してから書く」旨を添える |
| `ERR000438` | SkillManifestDeleteError | `SKILL.md` だけを消そうとした（400）。消すならスキルごと消す |
| `ERR000439`〜`ERR000444` | GetSkillListError / GetSkillError / DownloadSkillError / UploadSkillError / WriteSkillFileError / DeleteSkillError | スキル API がサーバ側の理由（ディスクの失敗、利用者IDがパス要素に使えない等）で失敗した（500）。補足は添えない。`UploadSkillError` でも既存のスキルは元のまま残る（一時ディレクトリへ展開してから入れ替えるため） |
| `ERR000445`〜`ERR000451` | InvalidDeleteKyouCascadeRequestData 〜 DeleteKyouCascadeDepthExceeded | 連鎖削除（`/api/delete_kyou_cascade`）の失敗。リクエスト不正（400）・起点不在（404）・削除済み（409）・起点不可種別（400）・深さ上限32超過（400）・探索/積み込み/確定失敗（500） |
| `ERR000452`〜`ERR000456` | InvalidExportKyouHTMLRequestData / InvalidExportKyouHTMLResponseData / InvalidExportKyouHTMLOption / ExportKyouHTMLTemplateNotFound / ExportKyouHTMLRender | HTML 出力の失敗。`InvalidExportKyouHTMLOption` は収集を始める前に拒否する（列が0本、列に null、メディアを埋め込まないのに同名フォルダ、未対応の `screen` / `media_mode` / `output_format`）。`ExportKyouHTMLTemplateNotFound` は出力テンプレートが埋め込まれていないビルドでだけ出る（500） |
| `ERR000457`〜`ERR000459` | InvalidUpdateAccountPasswordlessLocalLoginRequestDataError / 〜ResponseDataError / UpdateAccountPasswordlessLocalLoginError | 「同じ PC ならパスワード不要」の付け外し（`/api/update_account_passwordless_local_login`）のリクエスト不正（400）・応答のエンコード失敗（500）・`account.db` へ書けなかった（500）。管理者でなければ `ERR000014`（403）、対象のアカウントが無ければ `ERR000413`（404） |
| `ERR000460`〜`ERR000462` | InvalidLocalAutoLoginRequestDataError / InvalidLocalAutoLoginResponseDataError / LocalAutoLoginError | 同じ PC の自動ログイン（`/api/local_auto_login`）のリクエスト不正（400）・応答のエンコード失敗（500）・アカウント一覧を読めなかった（500）。対象の利用者がいないこと・同じ PC でないことはエラーにせず、`session_id` を空のまま返す |
| `ERR000463` | URLogURLSchemeNotAllowedError | ブックマークの URL が http / https 以外（`javascript:` など。400）。画面がリンクにして開くので保存させない（`reps.IsAllowedURLogURL`・[ADR-0716](../adr/0716-close-local-trust-gaps-and-user-controlled-destinations.md)） |
| `ERR000464` | GkillNotificationEndpointNotAllowedError | Web Push の送り先が https の公開されたホストでない（400。`gkill_notification.ValidateEndpoint`） |
| `ERR000465` | TooManyGkillNotificationTargetsError | 1人の利用者の Web Push の送り先が上限（`gkill_notification.MaxTargetsPerUser`）に達している（409）。同じ送り先の登録し直しは置き換えるので出ない |
| `ERR000466`〜`ERR000471` | InvalidGetSemanticPendingTextsRequestDataError 〜 AddSemanticVectorsError | 意味検索用のデータを作る API（`get_semantic_pending_texts` / `add_semantic_vectors`）のリクエスト不正（400）・応答のエンコード失敗（500）・処理の失敗（500）。それぞれ3件ずつ |
| `ERR000472` | SemanticModelMismatchError | 計算に使ったモデルが、サーバに置いてあるモデルと違う・サーバに置いていない（409）。違うモデルのベクトルは比べられないので受け取らない |
| `ERR000473` | ShareSemanticQueryNotSupportedError | 意味検索の入った検索条件を共有しようとした（400）。何が出るかが記録の増減で変わるので断る（[ADR-0118](../adr/0118-semantic-search-runs-in-process.md)） |
| `ERR000474`〜`ERR000475` | InvalidKyouResultOptionsError / KyousCursorMismatchError | 並び順（`sort_type`）・意味検索の絞り方・条件の組み合わせ（`combination`。条件の数と入れ子の深さに上限がある）に使えない値が入っている / MCP の `cursor` が、今の検索と違う条件で作られたものだった（どちらも 400） |
| `ERR000476` | SemanticSearchDisabledError | 意味検索を使わない設定のサーバに、意味検索用のデータを作る API を呼んだ（409。[ADR-0122](../adr/0122-semantic-search-can-be-turned-off.md)） |
| `ERR000477`〜`ERR000479` | InvalidSemanticRequestDataError / InvalidSemanticResponseDataError / SemanticOperationError | 意味検索の様子・関連する記録・ファイルの中身の API のリクエスト不正（400）・応答のエンコード失敗（500）・処理の失敗（500） |
| `ERR000480` | RelatedKyouTargetNotFoundError | 関連する記録を探す元の記録が見つからない（404） |
| `ERR000481` | OpenCommandFailedError | 「フォルダを開く」「ファイルを開く」のコマンドを起動できなかった（500）。サーバ設定のコマンドを直せば直る |
| `ERR000482` | GkillNotificationPublicKeyMismatchError | Web Push の登録に付いてきた公開鍵が、サーバの今の公開鍵と違う（409。公開鍵を作り直す前にブラウザが登録したもの。[ADR-0723](../adr/0723-password-length-cert-names-and-push-key.md)） |
| `ERR000483` | SemanticCacheAlreadyRunningError | 自分の分の意味検索用のデータを作成中なのに、画面からもう一度始めようとした（409。[ADR-0137](../adr/0137-start-and-stop-semantic-cache-from-screen.md)） |
| `ERR000484` | SemanticCacheBusyError | ほかの利用者の分を画面から作成中（409。画面から始めるものは、サーバ全体で同時に1つ。[ADR-0137](../adr/0137-start-and-stop-semantic-cache-from-screen.md)） |

スキル系（`ERR000430`〜`ERR000438`）への対応付けは `gkill_server_api/skill_errors.go` の `skillStoreGkillError` 1つで、`dao/skills/errors.go` の判定用のエラーを `errors.Is` で見分ける（`DetailError` が判定用のエラーに「どこが悪いか」を添え、4xx のときだけ文言に含める）。判定用のエラーに一致しない失敗は操作ごとの 500（`ERR000439`〜`ERR000444`）になる。

### 1.3 HTTPステータスコードの使い分け

| ステータス | 使用場面 |
|---|---|
| 200 | 正常レスポンス（`errors` は `[]`） |
| 400 | リクエストJSONのパース失敗・入力値のバリデーション失敗 |
| 401 | セッションが無い・不正・期限切れ、ログイン失敗 |
| 403 | 管理者権限が無い・アカウントが無効・ローカル限定アクセス違反 |
| 404 | 指定されたIDやrep名が存在しない。スキル／スキル内のファイルが無い（`ERR000430` / `ERR000431`） |
| 409 | 同じIDが既にある（重複追加）。メモ帳の再送キーを別の本文で使い回した（`ERR000423`）。スキル内のファイルを新規作成のつもりで書いたが既にある（`ERR000436`）、渡した `revision` が今の中身と食い違う（`ERR000437`）。通知の登録で、サーバの今の公開鍵と違う鍵で作った送り先を送った（`ERR000482`。ADR-0723）。意味検索用のデータを、すでに作成中なのに画面から始めようとした（`ERR000483`・`ERR000484`。ADR-0137） |
| 413 | 認証前のリクエストボディが 32MB を超えた（`ERR000417`。他と同じく JSON の `errors` 本文つきで返る）。アップロード3本は 1GB 枠 |
| 429 | ログインのレート制限（IP毎15分10回。成功した分は数えない） |
| 500 | サーバ内部の失敗（取得・追加・更新・削除の失敗、panic）。書き込み rep 未設定（`ERR000422`）も 500 だが `error_kind` は `config` |

**ステータスはエラーコードから決まる。** 対応表の定義元は
`src/server/gkill/api/message/http_status.go` の `errorCodeHTTPStatus`。
`documents/adr/0706-http-status-from-error-code.md` に経緯と却下案がある。

**判定は今までどおり `errors` 配列で行ってよい。** クライアント（`gkill-api.ts`）はステータスを見ておらず、
`gkill_fetch` が Content-Type を見て JSON 以外の応答だけを `bad_response`（`ERR900100`）の合成応答にする。
ただし**本文を読む前にステータスで打ち切ってはいけない** —— `error_code` は
本文にしか入っていないので、打ち切ると「HTTP 401」しか分からなくなる。

### 1.4 ハンドラ内のエラー処理パターン

各ハンドラは以下の共通パターンに従う：

```
1. defer r.Body.Close()
2. JSONリクエストパース → 失敗時: エラーコード + return
3. セッション検証 → 失敗時: エラーコード + return
   （`wrapAuth` / `wrapAuthRepos` のミドルウェアが済ませており、ハンドラは `AuthFromContext(r.Context())`
    を読むだけ。ハンドラ内で `getAccountFromSessionID` を直接呼ぶのは `wrapNoAuth` 系だけ）
4. 業務処理 → 失敗時: エラーコード + return
5. defer json.NewEncoder(w).Encode(response) でレスポンス返却
```

### 1.5 ログ出力

**ログライブラリ:** Go 標準 `slog`（構造化ログ）

**ログレベル:** `trace_sql` > `trace` > `debug` > `access` > `info` > `warn` > `error` > `none`

**ログファイル:**（`$HOME/gkill/logs/` 配下）

| ファイル | 内容 |
|---|---|
| `gkill_error.log` | ERRORレベル |
| `gkill_warn.log` | WARNレベル |
| `gkill_info.log` | INFOレベル |
| `gkill_access.log` | ACCESSレベル（HTTPアクセスログ: リモートIP、メソッド、パス、ステータス、所要時間、ユーザID） |
| `gkill_debug.log` | DEBUGレベル |
| `gkill_trace.log` | TRACEレベル |
| `gkill_trace_sql.log` | SQL文トレース |
| `gkill.log` | 全レベル統合 |
| `gkill_mcp_read.log` | Read MCPサーバの統合ログ（レベル別の `gkill_mcp_read_<level>.log` も同じプレフィックス。`MCP_LOG` / 設定 / `--log` で制御） |
| `gkill_mcp_write.log` | Write MCPサーバ（同上） |
| `gkill_mcp_readwrite.log` | Read/Write統合MCPサーバ（同上） |

**ログフォーマット:** JSON形式、ソース位置追跡有効、静的フィールド `{"app": "gkill"}`

統合ログとレベル別ログは同時に書かれる。各ファイルはデフォルトで 32 MiB を超える直前にローテーションし、
`.1` から `.5` までを保持する。`--log_rotate_max_bytes` で上限を、`--log_rotate_keep` で世代数を変更できる。
前者を0以下にするとローテーションを無効化し、後者を0以下にすると旧ファイルを保持せず破棄する。

**記録保管場所の構築失敗:** 書き込み先でない場所は1本だけ切り離して処理を継続するが、
検索結果が欠ける重大な状態なので、切り離した場所ごとの行と構築完了時の集約行をどちらも Error レベルで残す。
正常時には集約行を出さない。書き込み先の失敗など処理を続けられない場合は、認証ミドルウェアから
`ERR000018` と HTTP 500 を返し、同じ原因を Error レベルで記録する。

**タイムゾーンの不一致:** 起動時に SQLite の `'localtime'` と Go の `time.Local` を同じ瞬間で比較し、
食い違っていれば `gkill_error.log` へ両方の壁時計の値と直し方（`hint`）を1行だけ残す（起動は止めない）。
食い違う環境では時間帯フィルタだけがエラーも警告も出さずに常に0件になるので、このログが唯一の手がかり
（[運用ガイド 7.7](operations-guide.md#77-時間帯で絞ると常に0件になるandroid--termux)、ADR-0220）。

**プラグインのログ:** プラグインは SDK 経由で `logs/gkill_plugin_<プラグイン名>*.log`（統合 + レベル別）へ書く。
レベルと回転は本体の `--log` / `--log_rotate_*` を環境変数（`GKILL_LOG_LEVEL` ほか）で継ぐ。
stderr の `WARN:` / `ERROR:` 行は本体の `last_error`（設定画面の「状態」）向けにそのまま残る（ADR-0313）。

**機密値のマスク:** TraceSQL ログ（`gkill_trace_sql.log`）に出力される SQL バインド値のうち、機密値（Google Map 等の APIキー、TLS 秘密鍵、パスワードハッシュ、パスワードリセットトークン、セッションID）はマスクされて記録される（`account_dao_sqlite3_impl.go`・`server_config_dao_sqlite3_impl.go`・`sqlite3impl_util.go`）。

---

## 2. 認証・セキュリティ設計

### 2.1 ログインフロー

```mermaid
sequenceDiagram
    participant C as クライアント
    participant S as gkill_server
    participant DB as SQLite3

    C->>C: SHA256(パスワード) を計算
    C->>S: POST /api/login<br/>{user_id, password_sha256, locale_name}
    S->>S: 回数制限の確認（接続元ごとに15分10回）
    alt 超過
        S-->>C: ERR000374 (LoginRateLimitError)
    end
    S->>DB: アカウント検索 (user_id)
    alt アカウント未存在
        S->>S: ダミーの Argon2id 検証（応答時間を揃える）
        S-->>C: ERR000005 (AccountInvalidPasswordError)
    end
    S->>S: アカウント有効チェック
    alt 無効
        S-->>C: ERR000003 (AccountIsNotEnableError)
    end
    S->>S: パスワードリセット中チェック
    alt リセット中
        S-->>C: ERR000004
    end
    alt password_sha256 が空 かつ 許可のある利用者 かつ 同じ PC からの要求
        S->>S: パスワードの確認を省く（2.1.1）
    else それ以外
        S->>S: パスワード検証<br/>(account.PasswordHash に対して Argon2id で検証)
        alt 不一致 / パスワード未設定
            S-->>C: ERR000005 (AccountInvalidPasswordError)
        end
    end
    S->>S: UUID生成 (セッションID)
    S->>DB: LoginSession INSERT
    S-->>C: {session_id, messages, errors}
```

存在しない利用者とパスワードの間違いは、同じ `ERR000005` と同じ文言で返す（利用者 ID が実在するかを外から調べられないようにするため）。

#### 2.1.1 同じ PC からのパスワードなしログイン

アカウントごとに「同じ PC ならパスワード不要」（`ACCOUNT` の `AllowPasswordlessLocalLogin`）を付けられる。デフォルトは付いていない。
付け外しは管理者だけができる（`/api/update_account_passwordless_local_login`。アカウント管理の画面・初回登録の画面・Windows インストーラーが使う）。
決めた理由と却下案は [ADR-0715](../adr/0715-passwordless-login-from-the-same-pc.md)。

パスワードの確認を省くのは、次のすべてを満たすときだけ（`same_pc_request.go` の `isSamePCRequest`）。

| 条件 | 何を防ぐか |
|---|---|
| 接続元がループバック | LAN の他の端末からの要求 |
| 転送ヘッダが1つも無い（`forwardingHeaders` の15種） | 同じ PC の上のリバースプロキシやトンネルが、外からの要求を 127.0.0.1 から中継したもの |
| `Host` がループバックの名前（`localhost` / `127.0.0.1` / `[::1]`） | DNS リバインディングで、外のページが自分のドメイン名のまま届いたもの |
| `Sec-Fetch-Site: same-origin` | ブラウザの gkill の画面以外から送られたもの（HTTP の MCP が中継するログインなど） |
| `Origin` があれば `Host` と一致 | 別のサイトから送られたもの |

使う場所は2つ。

- **`/api/login`**: フラグのある利用者が、パスワード欄を空にして送ったとき。無効なアカウント・リセット待ちのアカウントの拒否は、これより先に行う。
  条件が1つでも欠ければ通常どおりパスワードを確認するので、空のパスワードは `ERR000005` になる
- **`/api/local_auto_login`**: ログイン画面を開いたときに画面が問い合わせる。フラグのある・有効な・リセット待ちでない・**管理者でない**利用者がちょうど1人のときだけ、
  その利用者のセッションを発行する。0人・2人以上なら何も発行せず、ログイン画面を出したままにする

利用者が明示的にログアウトしたブラウザでは、画面が `/api/local_auto_login` を呼ばない（`explicit-logout-mark.ts`。localStorage に記録し、手動のログインに成功したら消す）。

**フラグのあるアカウントには、同じ PC を使える人なら誰でも入れる。** Android は同じ端末の別のアプリもループバックに届くので、フラグを付けない前提で使う。

HTTP の MCP（OAuth）は、フラグがあってもパスワードが要る。stdio の MCP は `/api/login` を通らず、手元の `configs/account_state.db` に
フラグのある利用者の短い有効期間（1時間）のセッションを自分で書いて使う（[ADR-0638](../adr/0638-stdio-mcp-self-issues-a-session-for-passwordless-accounts.md)）。

### 2.2 パスワード管理

| 項目 | 実装 |
|---|---|
| ワイヤ形式 | クライアントが `SHA256(パスワード)` を64桁小文字hexにして送る（`password_sha256` / `new_password_sha256`） |
| サーバ側のハッシュ | Argon2id（`m=65536 KiB, t=3, p=4`、ソルト16バイト、鍵長32バイト） |
| ソルト | アカウントごとに `crypto/rand` で生成 |
| 保存形式 | PHC文字列 `$argon2id$v=19$m=65536,t=3,p=4$<ソルト>$<ハッシュ>`（nullable） |
| 保存先カラム | `ACCOUNT.PASSWORD_HASH` |
| 初期状態 | `PasswordHash = nil` かつ `PasswordResetToken` 設定済み（→ パスワードリセット登録が必要。パスワードなしではログイン不可） |
| 比較方式 | Argon2idで再計算し `crypto/subtle.ConstantTimeCompare` |
| 未設定時の挙動 | 常に不一致として扱う（fail-closed） |
| 新パスワードの検証 | 64桁小文字hexでなければ拒否 |

実装は `src/server/gkill/dao/account/password_hash.go`。パラメータはPHC文字列自身に埋め込むので、
後からコストを変えても既存の保存値はそのまま検証できる。

> **クライアント側SHA256の位置づけ:** サーバは受け取った64桁hexを「資格情報」として扱い、
> その上にArgon2idをかける。先に計算するSHA256はArgon2idの強度を下げない（攻撃者はオフライン総当たりでも
> 候補ごとに SHA256（安価）→ Argon2id（高価）を計算する必要があり、コストはArgon2idが支配する）。
> 副次的に、Argon2idへの入力が64桁hex固定になるため長大入力によるDoSも塞がる。
> またサーバが平文パスワードを一切見ないので、他サービスとのパスワード使い回しがgkillに露出しない。

> **残る留意点:** ワイヤを流れる64桁hexは、それ自体がリプレイ可能な資格情報である。
> 外部公開する場合はTLSが前提になる。MCPサーバ・Wear OSコンパニオン・gkill_autolog は
> この値を長期資格情報として保存しているため、失効させたい場合はパスワードの再設定が必要になる。

**パスワードリセットトークン:**

| 項目 | 実装 |
|---|---|
| 生成 | UUIDv4（`crypto/rand` 由来、122ビット） |
| 有効期限 | 発行から72時間（`account.PasswordResetTokenTTL`）。`ACCOUNT.PASSWORD_RESET_TOKEN_EXPIRATION` に保存 |
| 比較方式 | `crypto/subtle.ConstantTimeCompare`（`Account.IsPasswordResetTokenValid`） |
| 使用回数 | 1回（`/api/set_new_password` 成功時に期限ごとNULLにする） |
| 発行経路 | 初回起動時のadmin自動作成、`/api/add_user`、`/api/reset_password`、CLIの `reset_password` |
| 失効の副作用 | パスワード設定に成功すると、その利用者の `LOGIN_SESSION` を全削除する |

管理者が全員ぶんのトークンを失った場合や期限が切れた場合は、サーバと同じマシンで
`gkill_server reset_password <user_id...>` を実行するとトークンを再発行してURLを表示する。
Argon2id化によりDBを読んでもログインはできないため、これが唯一の復帰経路になる。

**スキーマ1.0.0からの移行:**

1.0.0の `ACCOUNT.PASSWORD_SHA256` は無塩SHA-256そのもので、DBの値がそのままログインに使える。
1.1.0への移行（`account_dao_sqlite3_impl.go` の `migrateAccountSchemaFrom100`）は単一トランザクションで

1. `PASSWORD_SHA256` を `PASSWORD_HASH` にリネーム
2. `PASSWORD_RESET_TOKEN_EXPIRATION` を追加
3. 全アカウントのパスワードを無効化し、リセットトークンを発行しなおす
4. スキーマのバージョンを更新

を行い、発行したリセットURLを標準出力に表示する。既存ハッシュをArgon2idで包み直すのではなく
全員に再設定してもらうのは、包み直しても「DBを読めた者がログインできる」状態が続くため。
移行後のDBを1.0.0のバイナリで開くと `invalid db schema version` で起動を拒否する。

### 2.3 セッション管理

**セッション作成時の情報:**

| フィールド | 内容 |
|---|---|
| `SessionID` | UUID（google/uuid で生成） |
| `UserID` | ログインユーザーID |
| `Device` | デバイス名 |
| `ApplicationName` | `"gkill"` または `"urlog_bookmarklet"` |
| `ClientIPAddress` | `r.RemoteAddr` から抽出 |
| `IsLocalAppUser` | この PC から直接のログイン（接続元がループバックで、転送ヘッダが無い。`isTrustedLocalRequest`）なら true。`/api/open_file`・`/api/open_directory` を許すかに使う |
| `ExpirationTime` | ログインから30日後 |
| `LoginTime` | ログイン時刻 |

**セッション検証フロー** (`getAccountFromSessionID`):

1. `SessionID` で `LoginSession` を検索
2. 見つからない → `ERR000013` (AccountSessionNotFoundError)
3. `ExpirationTime` が現在時刻を超過していないか検証 → 期限切れなら `ERR000373` (AccountSessionExpiredError)
4. `ApplicationName` が `"gkill"` であることを確認
5. `UserID` でアカウント検索
6. アカウント有効チェック → 無効なら `ERR000238` (AccountDisabledError)

**ストレージ:** SQLite3（セッションは `account_state.db`、アカウントは `account.db`）。1〜6 の手順のうち 1 と 5 の引き当ては、このプロセスの書き込みの世代と2つの DB ファイルの更新時刻・サイズが変わっていなければ、覚えた結果を使う（最長 30 秒。`auth_session_cache.go`）。3・4・6 の判定は覚えた結果にも毎回かける。理由は [ADR-0718](../adr/0718-remember-session-lookups-until-auth-dbs-change.md)

### 2.4 アクセス制御

#### ローカルアクセス制限 (filterLocalOnly)

`ServerConfig.IsLocalOnlyAccess` が有効な場合、この PC から直接来たリクエストだけを許可する（`isTrustedLocalRequest`）。次の両方を満たすもの：
- 接続元がループバック（`127.0.0.0/8`・`::1`）
- 転送ヘッダ（`X-Forwarded-For`・`Forwarded`・`CF-Connecting-IP`・`Via` など15種。一覧は `gkill_server_api_rate_limit.go` の `forwardingHeaders`）が1つも無い

それ以外のリクエストには HTTP 403 Forbidden（`ERR000414`）を返す。同じ PC で動くトンネルやリバースプロキシ越しのアクセスも
拒むので、画面をトンネル越しに使うときは設定を外す。例外は `POST /api/login` だけで、接続元がループバックなら転送ヘッダが
あっても通す（HTTP の MCP が OAuth のログインを中継するため。`isRelayedLoginRequest`）。

**見分けられないもの:** 転送ヘッダを付けない TCP のトンネル（`ssh -R` など）は、この PC のプログラムと区別がつかない
（[ADR-0717](../adr/0717-local-only-rejects-relayed-requests-except-login.md)）。

**デフォルトで有効。** 初回起動で作られるサーバ設定は `IsLocalOnlyAccess = true`、待受アドレスも
`127.0.0.1:9999`（ループバック限定）で、bind とアプリ層の2か所で制限している。デフォルト値の定義元は
`src/server/gkill/dao/server_config/server_config.go` の `DefaultListenAddress` / `DefaultIsLocalOnlyAccess`。
LAN の他端末から使うのはサーバ設定画面で両方を開く明示操作（手順は `operations-guide.md` 4.3）。
2026-09-14 より前に作られた既存の設定は移行されない（[ADR-0708](../adr/0708-local-only-listen-by-default.md)）。

**設定の値は覚えて使い回す。** 要求のたびに `server_config.db` を読まず、このプロセスの書き込みの世代と DB ファイルの更新時刻・サイズが
変わっていなければ、覚えた真偽値を最長 30 秒使う（`local_only_access_cache.go`）。設定を変えると、次の要求から新しい値で判定する
（別のプロセスが変えて、更新時刻もサイズも変わらなかったときだけ、最長 30 秒遅れる）。
読めなかったときは覚えず、要求を断る（[ADR-0726](../adr/0726-remember-local-only-setting-until-server-config-changes.md)）。

**実装箇所:** `src/server/gkill/api/gkill_server_api/filter_local_only.go` (`filterLocalOnly` メソッド)

#### エンドポイント別アクセス制御

| エンドポイント群 | 認証 | ローカル制限 |
|---|---|---|
| `/api/login` | 不要。IP単位のレート制限あり | ServerConfig依存（同じ PC からの中継は `/api/login` だけ通す） |
| `/api/local_auto_login` | 不要。同じ PC からの要求でなければ何も発行しない（2.1.1）。IP単位のレート制限あり（ログインとは別の枠） | ServerConfig依存 |
| `/api/get_shared_kyous` | 不要（共有リンク） | ServerConfig依存 |
| `/api/urlog_bookmarklet` | 独自セッション | ServerConfig依存 |
| `/api/logout` | ルーティング上は不要だがハンドラ内でセッションを解決し、解決できなければ何も削除しない | ServerConfig依存 |
| `/api/upload_files`, `/api/upload_gpslog_files`, `/api/upload_skill` | ルーティング上は `wrapNoAuth`（`Body: bodyUpload`。本文の上限を認証付き経路の 32MB ではなくアップロード用の 1GB 枠に載せるため）だが、ハンドラ内で `getAccountFromSessionID` によりセッションを解決し、解決できなければ何も書かない（2.14） | ServerConfig依存 |
| `/api/set_new_password` | 不要（リセットトークンで認可）。IP単位のレート制限あり | ServerConfig依存 |
| `/api/add_user`, `/api/reset_password`, `/api/update_account_status`, `/api/update_account_passwordless_local_login` | `session_id` 必須 + **管理者権限（`IsAdmin`）必須** | ServerConfig依存 |
| `/api/get_plugin_config_html`, `/api/post_plugin_config` | `session_id` 必須 + **管理者権限（`IsAdmin`）必須**（非管理者は 403。`target_user_id` で対象アカウントを指定可能。ADR-0714） | ServerConfig依存 |
| その他全エンドポイント | `session_id` 必須（`/api/get_plugin_list` の `target_user_id` 指定時も管理者権限必須） | ServerConfig依存 |
| `/api/open_directory`, `/api/open_file` | `session_id` 必須。加えて、セッションがこの PC から直接のログインで作られ（`IsLocalAppUser`）、そのリクエスト自身もこの PC から直接のとき（`isLocalAppRequest`）でなければ拒否 | ServerConfig依存 |

「ServerConfig依存」は `IsLocalOnlyAccess` が有効なときだけ `filterLocalOnly` が働くという意味で、`wrapNoAuth` / `wrapNoAuthCapped` / `wrapAuth` / `wrapAuthRepos` の全ラッパと `/files/` 等の静的配信が同じ検査を通る（`auth_middleware.go` / `serve.go`）。認証の有無とは独立。

#### 派生キャッシュの配信

| パス | 認証 | 利用者の分離 |
|---|---|---|
| `/files/` | Cookie `gkill_session_id`（共有ページは `gkill_shared_id`） | セッションの利用者のリポジトリを読み込み、URL中のrep名がその利用者のIDF repに無ければ404（`handle_file_serve.go`） |
| `/zip_cache/` | Cookie `gkill_session_id` | 配信の起点をセッションから引いた利用者のディレクトリ（`caches/zip_cache/{userID}/`）に固定する。利用者IDはURLに現れないので他人のディレクトリを指名できない（`handle_browse_zip_contents.go`） |
| サムネイル / 互換動画 | `/files/` と同じ（**専用ルートは無い**） | `/files/{rep_name}/...?thumb=` 経由でのみ到達する。上記の rep 名の確認に加えて、`idf_thumb_file_server.go` が**自分の contentDir に同じ相対パスの実ファイルが存在すること**を要求する。保存先も `caches/{thumb,video}_cache/{userID}/{rep_name}/` と利用者ごとに分けている |

**rep名は利用者間で一意ではない。** `REPOSITORY` に UNIQUE 制約は無く、rep名は
`filepath.Base(contentDir)` で決まるため、別のディレクトリを指す同名 rep が複数の利用者に存在しうる。
そのため `/zip_cache/` は rep名の確認ではなくディレクトリの分離で防いでいる。
rep名だけを確認すると、同名repを持つ利用者が他人のファイルのハッシュを含むURLを要求したときに通ってしまう。

サムネイル・互換動画も同じ理由で `caches/{thumb,video}_cache/{userID}/` と利用者ごとに分けている。
キャッシュ名は `{sha1(相対パス)}_{ファイルサイズ}_{W}x{H}.jpg`（動画は `_compat_720p.mp4`）で、
rep名だけで分けると「同名rep × 同一相対パス × 同一ファイルサイズ」で他人のキャッシュと衝突する。
`Clear{Thumb,Video,Zip}Cache(userID)` の3種とも同じ構成をたどって削除する。

#### 初回セットアップ時のリセットトークン

アカウントが `admin` 1件だけでパスワード未設定という初期状態のとき、`/` へのHTMLナビゲーションは
`/register_first_account?reset_token=<UUID>` へ307リダイレクトされる。このトークンはadminを丸ごと取れる秘密なので、
**接続元がループバックで、かつ転送ヘッダ（`forwardingHeaders` の15種）が1つも付いていない場合に限って**渡す
（`utils.go` の `ifRedirectResetAdminAccountIsNotFound`。判定は `isTrustedLocalRequest`）。
トークンが期限切れなら、この判定を通った要求に限り、出し直してから渡す（[ADR-0725](../adr/0725-renew-expired-first-registration-token-on-open.md)）。
それ以外は通常のログイン画面を返す。ループバック以外から初回セットアップする場合は、
起動時に標準出力へ出るURL（`close.go` の `printInitialSetupURLs`）を使う。

### 2.5 TLS設定

| 項目 | 内容 |
|---|---|
| デフォルト | 無効（HTTP） |
| 有効化 | `ServerConfig.EnableTLS = true` |
| 証明書パス | `$HOME/gkill/tls/cert.cer` |
| 秘密鍵パス | `$HOME/gkill/tls/key.pem` |
| 自動生成 | `/api/generate_tls_file` で自己署名証明書生成可能 |
| CLI無効化 | `--disable_tls` フラグ |
| 非TLSで外部bind | 起動時に標準出力へ警告を出す（起動は妨げない）。`close.go` の `printInsecureBindWarning` |

Android 版は `$GKILL_HOME` が共有ストレージの `/sdcard/gkill` なので、証明書と秘密鍵も他のアプリや USB 接続から読める場所に置かれる（2.15）。

### 2.6 Web Push通知 (VAPID)

| 項目 | 内容 |
|---|---|
| ライブラリ | `github.com/SherClockHolmes/webpush-go` |
| 鍵生成タイミング | 初回サーバー起動時に自動生成 |
| 鍵保存先 | `server_config.db` (ServerConfig テーブル) |
| 公開鍵取得 | `/api/get_gkill_notification_public_key` |
| 通知登録 | `/api/register_gkill_notification` |

### 2.7 CORS

**明示的なCORSヘッダーは設定されていない。** 全レスポンスに `Content-Type: application/json` のみ設定。

- 同一オリジン（`http://localhost:9999`）からのアクセスは問題なし
- クロスオリジンアクセスはブラウザにブロックされる
- MCP HTTPサーバー（`src/server/gkill/mcp/server_read.go`）は別プロセスで動作するため、gkill_server APIへのアクセスはサーバー間通信（fetch）であり、ブラウザのCORS制約は適用されない。ただし、MCP HTTPサーバー自体がOAuth 2.1の認可エンドポイントを提供する際、Claude.ai/ChatGPT等のクライアントからのリダイレクトはブラウザ経由で行われるため、CORS設定は不要（リダイレクトベースのフローのため）

### 2.7.1 CSRF と2系統の認証

**CSRF トークンは実装していない**（コードベースに `csrf` の語は1つも無い）。
gkill には認証経路が2系統あり、CSRF に対する強さが異なる。

| 経路 | 認証情報の送り方 | CSRF 耐性 |
|---|---|---|
| JSON API（`/api/*`） | `session_id` を**リクエストボディ**に入れる（`auth_middleware.go`） | 高い。別のサイトのページは cookie の値を読めないので、本文に正しい `session_id` を入れられない |
| ファイル配信（`/files/*`, `/zip_cache/*`） | **cookie**（`gkill_session_id`） | cookie 依存のため相対的に弱い |

JSON API 側がボディで `session_id` を送る設計になっているため、CSRF トークンが無くても
主要な書き込み操作は保護される。一方 cookie 側には以下の性質がある
（`gkill-api.ts` の `set_session_id()` が `document.cookie` で設定している）。

- `SameSite=Lax` を付ける。`Secure` は https で開いているときだけ付ける（平文 HTTP で付けると cookie が保存されず、ログインできなくなる）
- `max-age` が **400日**。サーバ側のセッション有効期限（30日）より長い
- JavaScript から設定しているため `HttpOnly` は原理的に付けられない

この cookie で守られているのはファイル配信（GET）のみで、データ変更操作は行えない。

### 2.8 ZIPファイル展開のセキュリティ

`/api/browse_zip_contents` エンドポイントは、IDFKyouのZIPファイルを展開してブラウジングする機能を提供する。以下のセキュリティ対策が実装されている。

| 脅威 | 対策 |
|------|------|
| **パストラバーサル** | 一時展開ディレクトリ配下に収まることを `reps.SecureJoin` で検証し、`../` 等を含むエントリは拒否しスキップする。成功時のみ `caches/zip_cache/{user_id}/{rep_name}/{sha1}_{サイズ}_{更新時刻}/` にリネームする |
| **シンボリックリンク** | シンボリックリンクエントリはスキップする |
| **zip 爆弾・ディスク枯渇** | エントリ数（65536 件）・展開後の総量（10GB）・1エントリの圧縮比（200 倍）に上限を置き、どれかを超えたら ZIP ごと拒否して一時ディレクトリを消す（`handle_browse_zip_contents.go` の定数 `maxZip*`）。宣言サイズは詐称されうるので、書き込みも宣言サイズで打ち切る。展開したキャッシュは、元の ZIP が無くなるか差し替わって30日たつと自動で消える（ADR-0232）。すぐに消すときは `clear_cache zip` か画面の再読込ボタンの長押し |
| **Shift_JISファイル名** | ZIP内のファイル名がShift_JISでエンコードされている場合にUTF-8にデコードして正しく表示する |
| **アトミック展開** | 一時ディレクトリに展開後、成功時のみ最終パスにリネームする。展開途中で失敗した場合は中間ファイルが残らない |
| **認証** | `/zip_cache/` ファイルサーバーはルータ上は `wrapNoAuth` で登録され、認証は**ハンドラ内部で cookie**（`gkill_session_id`）を読んで行う。`/files/` も同様 |
| **キャッシュパス** | リポジトリ名と、**ZIPファイルの絶対パス**のSHA1・サイズ・更新時刻をキーとして `$HOME/gkill/caches/zip_cache/{user_id}/{rep_name}/{sha1}_{サイズ}_{更新時刻}/` に展開（`reps.ZipCacheFolderName`）。同じパスのまま差し替えると別のキーになり、新しい内容が展開される。隣に置く管理ファイル `.gkill_unused_cache` は配信しない。利用者IDをパスの先頭に置くのは、rep名が利用者間で一意でないため（2.4節参照） |

### 2.9 初期セットアップのセキュリティ

初回起動時：
1. `admin` アカウントが自動作成される（`PasswordHash = nil`、かつ `PasswordResetToken` が設定される）
2. **`PasswordResetToken` が非nilのため、パスワードなしではログインできない**。ログイン処理はパスワード検証の前に `ERR000004`（`AccountPasswordResetTokenIsNotNilError`）で拒否する（`handle_login.go`）
3. VAPID鍵ペアが自動生成される
4. デフォルトデバイス `"gkill"` が作成される

→ 初回アクセス時は初回アカウント登録画面（`/register_first_account`）で `admin` のパスワードを設定して登録を完了する必要がある。

### 2.10 外部URL取得のSSRF対策

外部URLの取得は `api/safefetch` パッケージ（`GetCapped` / `CheckImageDimensions`）が共通の実装で、URLog の本体取得（`ur_log.go` の getBody / getFavicon / getImageOG / getAmazonImage）はすべてここを通る（ADR-0704。テスト: `safefetch_test.go`）。ブックマークレット専用の `httpGetBase64Data`（`gkill_server_api/utils.go`）はその薄いラッパ（テスト: `utils_ssrf_test.go`）:

| 対策 | 内容 |
|------|------|
| **スキーム制限** | `http` / `https` のみ許可 |
| **内部アドレス拒否** | `Dialer.Control` で接続先IPを検査し、ループバック・プライベート・リンクローカル等の内部アドレスへの接続を拒否（DNSリバインディング対策を含む） |
| **サイズ上限** | レスポンスボディの読み取りサイズに上限を設定 |
| **タイムアウト** | リクエスト全体にタイムアウトを設定 |

外向き取得そのものの抑止は経路ごとに異なる: `/api/add_urlog` は `skip_fetch_metadata` / `skip_fetch_favicon` で項目別に抑止できる（デフォルトは取得する。MCP の `gkill_add_urlog` の `fetch_metadata:false` / `fetch_favicon:false` がこの2項目に変換される）。`/api/update_urlog` はリクエストで `re_get_urlog_content:true` を明示したときだけ再取得し（MCP は送らない。取れなかった説明・サムネイル・favicon にはリクエストの値を残す）、`/api/urlog_bookmarklet` は常に取得する（URLしか送られてこないため）。KFTL 経由の URL 記録は元から一切取得しない。どの経路でも、LAN の中を指す URL（プライベート IP・ドットの無い名前・`.local` など・引いた結果がプライベート IP の名前・引けない名前）の favicon は取りに行かない（取得先が外部のサービスなので、社内の機器の名前が外へ出る。`reps.isInternalHostname`）。

### 2.11 パストラバーサル対策の集約（SecureJoin）と、スキル保存層の独自防御

ユーザ入力由来のパス結合は `reps.SecureJoin` に統一されている。結合結果がベースディレクトリ配下に収まることを検証し、`../` 等による脱出を拒否する。ZIP展開（`handle_browse_zip_contents.go`）、サムネイル/動画キャッシュ配信（`idf_thumb_file_server.go`・`idf_video_file_server.go`）、`--cache_reps_local` のローカルコピー（`local_rep_cache_path.go`）等で使用される。また `plugin_manager.go` は userID をパス要素として使用する前に検証する。

ファイルの記録の絶対パス（`IDFKyou.ContentPath`）は、`SecureJoin` を通す `idfContentPath` だけで組み立てる。名前（`file_name`）が rep のフォルダの外を指すなら空になり、ZIP の中身・本文の検索・意味検索・MCP・「ファイルを開く」はそのファイルを読まない。`/api/update_idf_kyou` は、外を指す名前への変更を `ERR000252`（400）で断る（[ADR-0728](../adr/0728-never-read-files-outside-the-rep-folder.md)）。

**例外はスキルの保存層 `dao/skills`**（`$GKILL_HOME/skills/<user_id>/<name>/`。[ADR-0634](../adr/0634-per-user-skills-for-mcp.md)）で、`SecureJoin` を使わず独自の防御を持つ。パスが利用者だけでなく AI（MCP）と zip からも来るので、「脱出しない」だけでなく「どの OS でも同じファイルを指す」まで規則で縛る。

| 層 | 検査 | 実装 |
|---|---|---|
| スキル名 | 英小文字・数字・ハイフン、1〜64文字、先頭と末尾は英数字。先頭が英数字なので、予約名（`_global`、作業用の `_tmp-*` / `_old-*`）やドットで始まるディレクトリ（利用者が置く `.git` 等）と構造的に衝突しない | `path.go` の `ValidateSkillName` |
| スキル内のパス | 区切りは `/` だけ（`\` を含めば拒否）。各要素は英数字で始まり英数字と `._-` だけ（ASCII 限定。先頭が英数字なので `..`・ドットファイル・空要素は構造的に作れない）。要素の末尾の `.` は拒否。Windows の予約名（`CON` / `PRN` / `AUX` / `NUL` / `COM1`〜`COM9` / `LPT1`〜`LPT9`。拡張子の有無を問わない）は拒否。ルートの `SKILL.md` は大文字小文字まで綴りを固定する（小文字の綴りを許すと Windows で同じファイルになる） | `path.go` の `NormalizeFilePath` |
| 実パスへの結合 | 先に `filepath.IsLocal`（CodeQL の path-injection / zipslip が認識するバリア）、次に `filepath.Join` の結果を `filepath.Rel` で root 配下か確かめる。`..` を `ReplaceAll` で除く形（`local_rep_cache_path.go` のやり方）は使わない —— `a..b.txt` は正しいファイル名で、エラーを出さずに別名に書かれる | `path.go` の `joinWithin` |
| 利用者ID | 空・`.`・`..`、`/` `\` `:` NUL を含むもの、`filepath.Clean` で変わるものを拒否。利用者IDはアカウント作成時にしか形式を検査していないので、パス要素にする前に毎回ここを通す。Windows では大文字小文字だけ違うIDが同じディレクトリを指すので、親を列挙して完全一致で確認し、大小だけ違う既存ディレクトリがあれば拒否する（`os.Stat` は Windows で大小違いでも通ってしまう）。検証の直後に `..` を `ReplaceAll` で除く行が残っているが、これは CodeQL が値サニタイザとして認識する形を残すためで、実行時は常に no-op | `path.go` の `isSingleSafePathElement`、`store.go` の `resolveUserDir` / `exactChildDir` |
| アップロードされた zip | `..`・絶対パス（`/` 始まり）・ドライブ文字（2文字目が `:`）・シンボリックリンクの項目が1つでもあれば zip ごと拒否（`ERR000435`）。ドットで始まる要素・`__MACOSX`・`Thumbs.db`・`desktop.ini` は取り込まず「無視」として応答に載せる。同じスキルの中で大文字小文字だけ違う重複（`findCaseConflict`）と、ファイル／フォルダの衝突（`findFileDirConflict`。`a` がファイルなのに `a/b` もある）は拒否。フォルダ1つの中に全部入っていればそのフォルダを取り除く（ルートに `SKILL.md` があれば取り除かない）。どの md を `SKILL.md` とみなすか決めたあとも、同じパスの検査を全部通す。展開後のサイズに上限は設けない。md 単体は frontmatter だけを検査し、ファイル名は使わない | `zip.go` の `parseUpload` / `parseUploadedZip` |
| 書き込み | ファイルは同じディレクトリの一時ファイル（`.tmp-*`。ドット始まりなのでスキャンに出ない）へ書いてから rename。zip での置き換えは利用者ごとの RWMutex の下で `_tmp-*` へ展開してから既存を `_old-*` へ退避して入れ替え、失敗したら戻す（既存のスキルは元のまま残る）。前回の中断で残った `_tmp-*` / `_old-*` は次の置き換えの冒頭で掃除する。スキャン（一覧・zip 作成）はドット始まりとシンボリックリンクを飛ばすので、書き込み途中の一時ファイルや利用者が置いた `.git` は外へ出ない | `store.go` の `writeFileAtomic` / `Replace` / `cleanupLeftovers` / `walkSkill` |

### 2.12 Wear OS 通信の証明書検証

Wear OS companion アプリの gkill サーバー接続は、デフォルトで標準の証明書検証を行う。自己署名証明書の信頼は opt-in 設定でのみ有効化できる。

### 2.13 HTML 出力に含めないもの

出力したファイルは**そのまま他人へ渡るもの**なので、画面に出ていない情報まで一緒に渡らないようにする。
いずれも漏れても画面は普通に出るので、気づけるのはテストだけになる。

| 含めないもの | 理由 |
|---|---|
| Google Maps の API キー | 埋め込む `ApplicationConfig` の中で空文字にする。渡した相手が自分のキーを入れる導線を別に持たせてある |
| チェックしていないタグ名・記録保管場所名（Mi の出力では出力対象外のボード名も） | 設定ツリーは利用者が並べたもので、出力に含めなかった名前まで入っている。**表示を止めるだけでは足りない**（ファイルの中に残っていれば読まれる）ので、埋め込む前にツリーから取り除く（`mi_board_struct` も出力対象ボードだけ残す）。子が全部外れた親も消す |
| 使っていない検索語 | 「ワード」「状況」のチェックを外しても、画面は文字を持ち続ける。列の条件を埋め込む前に空にする（[ADR-0422](../adr/0422-exported-html-keeps-only-what-was-chosen.md)）。保存した検索条件やメモ帳のテンプレートの中の語は、そのまま入る |
| 元のファイル名 | 同名フォルダの中のファイル名は内容ハッシュにする（[ADR-0713](../adr/0713-sidecar-file-names-are-content-hashes.md)） |
| セッション・認証情報 | 出力用の API は通信そのものを `gkill_fetch` の1点で塞いでいる（[ADR-0415](../adr/0415-exported-view-is-a-separate-flag.md)） |

### 2.14 スキル（SKILL.md）の表示とアップロード経路

スキルは利用者だけでなく AI（MCP の `gkill_add_skill` / `gkill_update_skill`）も書くので、中身は信用できない入力として扱う（脅威モデルは [ADR-0634](../adr/0634-per-user-skills-for-mcp.md)）。

- **画面の表示は加工しないテキスト。** 設定画面のスキル閲覧（`browse-skill-files-dialog.vue` / `use-browse-skill-files-dialog.ts`）はテキストを `<pre>` に `{{ text }}` で出し、Markdown や HTML として描画しない（`v-html` を使わない）。描画すると AI が書いた HTML の中のスクリプトが、ログイン中のセッションで gkill のオリジンで動く（保存型 XSS）。スクリプトはサーバでも実行せず、本文を返すだけ。
- **`/api/upload_skill` はルーティング上 `wrapNoAuth` + `bodyUpload`。** 保存量に上限を設けない方針なので、認証付き経路の 32MB 枠（`maxAuthBodyBytes`）ではなく `/api/upload_files` と同じ 1GB 枠（`maxUploadBodyBytes`、読み取り期限 30 分）に載せている（32MB を超える分は、ヘッダ `X-Gkill-Session-ID` か本文の先頭の `session_id` でログインを確かめてから読む。ADR-0722）。認証ミドルウェアを通らないぶん、ハンドラ（`handle_upload_skill.go`）が `getAccountFromSessionID` で `session_id` からアカウントを解決し、解決できなければそのエラー（`ERR000013` 等）で返して何も書かない。利用者IDはリクエストではなくセッションから決まるので、他人のスキルは指名できない。無認証で POST を受ける経路に `bodyAuth` / `bodyUpload` の上限が付いていることは `validateAPIRoutes` が起動時に検査する。
- **AI にスキルの削除を公開しない。** スキルは履歴を持たないので、AI が消したファイルは戻せない —— AI の誤操作だけでなく、読み込んだ記録や Web ページに紛れ込んだ指示（プロンプトインジェクション）に従った削除を、利用者が後から戻す手段が無い。`/api/delete_skill` は `path` を省くとスキル丸ごと（画面だけが使う）、指定するとそのファイルだけを消す（`SKILL.md` 単独は `ERR000438`）。MCP 側の `gkill_delete_skill`（`skill_delete_tool.go`。`path` と `revision` を必須にして丸ごと削除を送れない形）は実装だけで、ツール一覧にも `dispatchWriteToolCall` にも載せていない（`readwrite_server_test.go` が「公開ツールに無い」ことを固定）。公開するなら履歴か削除前の利用者確認とセットにし、ADR-0634 を見直す。

### 2.15 Android 版のデータの保存先（共有ストレージ）

Android APK 同梱の gkill_server はデータの保存先（`--gkill_home_dir`）を共有ストレージの `/sdcard/gkill` に置く（`MainActivity.kt` の `GKILL_HOME`。アプリ専用領域に置かない理由は [ADR-1105](../adr/1105-android-home-back-to-sdcard-and-gate-on-storage-access.md)）。ここには全記録のデータベースに加えて、パスワードハッシュとリセットトークンを持つアカウント DB、ログ、TLS の証明書と秘密鍵（`/sdcard/gkill/tls/`）が入る。**共有ストレージなので、全ファイルアクセス権を持つ他のアプリ・USB/MTP 接続・ファイラーアプリのいずれからも中身が読める。** マニフェスト（`AndroidManifest.xml`）の `allowBackup="false"` はこの保存先には働かない。

承知のうえで戻しており、そのときに受け入れた条件は次のとおり（却下案と経緯は [ADR-1105](../adr/1105-android-home-back-to-sdcard-and-gate-on-storage-access.md)）。

- Go サーバは SAF の `content://` を扱えず、実パスでしか読み書きできない。写真などを取り込むファイルリポジトリが共有ストレージ上のフォルダを参照するのにも同じ権限（Android 11+ は `MANAGE_EXTERNAL_STORAGE`＝全ファイルアクセス、10 以下は `WRITE_EXTERNAL_STORAGE`）が要る。Android 10 は Scoped Storage のため、マニフェストの `requestLegacyExternalStorage="true"` が無いと許可されても `/sdcard/gkill` へ実パスで書けない（11+ では無視される）
- **権限が許可されるまでサーバを起動しない**（起動ゲート）。権限なしで起動すると gkill_server がデータの保存先を作れずに異常終了する。権限の要求画面を自動で出すのは Activity ごとに1回だけで、以後は起動画面の「許可する」ボタンから出す（毎回出すと、許可せずに戻るたびに設定画面へ送り返されて抜けられない）
- 専用領域にデータを置いていたバージョンからの更新では、`/sdcard/gkill` が無いか空のときだけ専用領域の中身をコピーする（中身があれば `/sdcard/gkill` を優先し、専用領域はどの場合も消さない）。一時ディレクトリへコピーしてからリネームし、**コピーに失敗したらサーバを起動しない** —— 起動すると空の保存先が作られ、次回から「中身あり」と見なされて専用領域のデータへ二度と戻れない

利用者向けの説明は [user-guide.md](user-guide.md) の Android 節、Kotlin 側で必ず守る条件は `.claude/skills/gkill-mobile/SKILL.md` にある。

---

## 3. フロントエンドのエラーハンドリング

### 3.1 GkillAPI クラスのパターン

`src/client/classes/api/gkill-api.ts` のシングルトン `GkillAPI` は以下のパターンでエラーを処理：

1. `fetch()` でPOSTリクエスト送信（`gkill_fetch`。ネットワーク失敗と JSON 以外の応答はここで `GkillError` の合成応答にする）
2. レスポンスJSON をパース
3. `response.errors` 配列を確認
4. エラーあり → `received_errors` でページまで上げ、ページが `useGkillMessageFeed().push_errors` へ渡す
5. 正常 → データをコンポーネントに返却

#### 3.1.1 エラー / メッセージの表示（フィード）

表示は `src/client/classes/use-gkill-message-feed.ts`（モジュール単位のシングルトン）と `src/client/pages/views/gkill-message-feed-view.vue` の1組（[ADR-0411](../adr/0411-error-feed-stays-until-closed.md)）。

- **エラーと `level: warning` のメッセージは閉じるまで残る。自動で消えるのは info（2.5秒）だけ**
- 同じ code + 本文の連続は1枚にまとめて `×N`
- 1枚に本文・ヒント（`reason` → クライアント生成コード → `error_kind` の順で `error-hints.ts` が i18n キーを選ぶ）・`コード · reason` のフッター・「詳細をコピー」（コード・reason・kind・本文・ヒント・時刻・パス）
- 中断（`reason: canceled`）は出さない
- どこでも処理されなかった例外（`main.ts` の `unhandledrejection`・`window.onerror`・`app.config.errorHandler`。登録処理は `classes/global-exception-feed.ts`）も `push_client_exception` で同じフィードへ出る（`ERR900101`）。中断（`is_abort_error`）は3つの入口すべてで出さない（2026-09-16。async な watcher の reject は `unhandledrejection` ではなく Vue の `errorHandler` へ届くので、片方だけで除外すると一覧の速いスクロールで積み上がる）
- E2E は `.v-alert[role="alert"]` でエラーを取得する（エラーだけ `role="alert"`）

### 3.2 ネットワークエラーハンドリング

`GkillAPI` クラスに `gkill_fetch()` ヘルパーを導入し、全API呼び出しのネットワークエラーを統一的に処理：
- `navigator.onLine` が false、または `TypeError`（fetch失敗）を検出
- エラーコード `ERR900088`（`network_error`）の `GkillError` を含むモックレスポンスを返却。メッセージは i18n キー `NETWORK_ERROR_MESSAGE`
- 呼び出し元の既存エラーハンドリングパスでユーザーに通知

`App.vue` にオフラインバナーを追加（`navigator.onLine` + `online`/`offline` イベント監視）。

### 3.3 Share Target エラーハンドリング

`serviceWorker.ts` の share-target POST ハンドラを try-catch で囲み、例外発生時は `is_saved=false` でリダイレクト。
保存 API の応答も `is_successful_gkill_response`（HTTP ok かつ `errors` 空）で検査し、失敗した共有は
重複確認用の記録へ載せない（載せると保存できていないのに次の共有が24時間拒否される）。最果ては `is_saved=false` を
`ERR900099 failed_save_shared_data` として `show_keep` 付きで表示し、画面を閉じない（エラーを出さずに閉じると
共有が失われたことに気づけないため）。

### 3.4 Service Worker のキャッシュエラー処理

`src/client/serviceWorker.ts` では：
- キャッシュヒット時: `_histories` フィールドの存在と `errors` 配列の空チェックでキャッシュの有効性を検証
- `force_reget` パラメータでキャッシュバイパス可能
- キャッシュ名: `gkill-post-kyou-cache`（データ系）、`gkill-post-config-cache`（設定系）

### 3.5 セッション有効期限・レート制限

- **セッション有効期限**: API呼び出し時にセッションの `ExpirationTime` を検証。期限切れの場合は `ERR000373`（`AccountSessionExpiredError`）を返し、クライアント側でログイン画面にリダイレクトする（`gkill-api.ts` の `check_auth`）。
  **ただしログイン画面にいるときは飛ばさない**（`is_on_login_page(window.location.pathname)`）。
  ログイン画面で受けた応答に `check_auth` が見るコード（`ERR000002` / `ERR000013` / `ERR000238` / `ERR000373`）が入っていたとき、そのまま移動すると `location.replace("/")` でページごと作り直され、
  ログイン画面がいま出したばかりのエラー表示が消えてしまう。利用者からは「画面が一瞬光って、理由も出ないまま元のまま」に見える。
  行き先は同じ `/` なので、飛ばさないことで失うものは無い（セッションIDのクリアだけは行う）
- **ログインレート制限**: IP単位で15分間に10回までのログイン試行を許可。超過時は `ERR000374`（`LoginRateLimitError`）を返却。`loginRateLimiter` 構造体でスライディングウィンドウ方式を実装。ログインに成功したら、使った1回だけを取り消す（`refund`。それまでの失敗の回数は消さない）。転送ヘッダの付いたログイン（HTTP の MCP のログイン画面・リバースプロキシ）は、直接のログインと別の枠で数える（`loginRateLimitKey`。ヘッダの値は枠の名前に使わない）。インメモリのみで保存されないため、サーバー再起動でリセットされる。`/api/set_new_password`（15分10回）と `/api/local_auto_login`（15分120回。ログイン画面を開くたびに呼ばれるため）は、それぞれ別の枠で数える

### 3.6 クライアント側エラーコード（ERR9xxxxx）

サーバの `ERR0xxxxx` とは別系統で、クライアントだけで発生するエラーに `ERR9xxxxx` を割り当てている。定義は `src/client/classes/api/message/gkill_error.ts` の `GkillErrorCodes` enum（`ERR900001`〜`ERR900108` の108件）。サーバには存在しないコードで、`received_errors` イベントに乗ってそのまま画面に出る。

| コード | 名前 | 説明 |
|---|---|---|
| `ERR900088` | network_error | `gkill_fetch()` がオフライン/fetch 失敗を検出したときに合成する |
| `ERR900100` | bad_response | `gkill_fetch()` が JSON 以外の応答（プロキシの HTML エラーページ等）を受けたときに合成する。本文に HTTP ステータスを含む |
| `ERR900101` | unexpected_client_error | どこでも処理されなかった例外（`unhandledrejection` / `window.onerror` / `app.config.errorHandler`）をフィードへ出すときのコード |
| `ERR900102` | nlog_amount_is_not_integer | 支出の追加・編集画面で金額が整数でない（`1.5` など）。送らずに止める。サーバも小数を `ERR000035` / `ERR000074`（400）で返す |
| `ERR900103` | semantic_min_score_is_invalid | 設定画面の「意味検索で表示する近さの下限」が数でないか、-1〜1 の範囲に無い。保存せずに止める |
| `ERR900104` | application_config_child_dialog_is_open | 設定画面の中で開いた編集画面を閉じないまま、設定の「適用」「再読込」「ログアウト」や表示の切り替えを押した。進むと編集中の内容が消えるので止める |
| `ERR900105` | application_config_is_unsaved | 設定画面に保存していない変更が残ったまま「再読込」「ログアウト」を押した |
| `ERR900106` | mi_board_struct_name_is_blank | ボード構造の「ボード名追加」で、名前が空のまま追加しようとした |
| `ERR900107` | mi_board_struct_already_exists | ボード構造の「ボード名追加」で、もうあるボードと同じ名前を追加しようとした |
| `ERR900108` | password_is_too_short | パスワードの再設定画面で、新しいパスワードが `MIN_PASSWORD_LENGTH`（8 文字）より短い。サーバは SHA-256 しか受け取らないので画面で止める |
| `ERR900093` | （欠番） | 連鎖削除の深さ超過。連鎖削除をサーバへ移した（ADR-0636）ので、今はサーバの `ERR000451` が返る |
| `ERR900094` | cascade_delete_failed | 連鎖削除が想定外の例外で失敗した |
| `ERR900095` | failed_delete_tag | タグ削除の確認ダイアログが例外で失敗した |
| `ERR900096` | failed_delete_text | テキスト削除の確認ダイアログが例外で失敗した |
| `ERR900097` | failed_delete_notification | 通知削除の確認ダイアログが例外で失敗した |
| `ERR900098` | failed_add_rekyou | リポスト追加の確認ダイアログが例外で失敗した |

`ERR900095`〜`ERR900098` は確認ダイアログの `catch` 専用で、表示文言は既存の `FAILED_UPDATE_*_MESSAGE` を流用する（論理削除は実際には update なので実際と食い違わない）。
